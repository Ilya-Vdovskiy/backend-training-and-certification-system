<script setup lang="ts">
import { computed, onMounted, reactive, ref } from "vue";
import { RouterLink, useRoute, useRouter } from "vue-router";
import { canEditResource, request, allRows, type Row } from "../api";
import { validateForm } from "../forms";
import ScopeField from "../components/ScopeField.vue";
import MarkdownEditor from "../components/MarkdownEditor.vue";
import LearningPreview from "../components/LearningPreview.vue";
import MediaPreview from "../components/MediaPreview.vue";
import UploadField from "../components/UploadField.vue";
const route = useRoute(),
  router = useRouter(),
  id = typeof route.params.id === "string" ? route.params.id : "";
const loading = ref(true),
  saving = ref(false),
  uploading = ref(false),
  error = ref(""),
  success = ref(""),
  items = ref<Row[]>([]),
  active = ref(true),
  originalScope = ref<string[]>([]),
  previewOpen = ref(false),
  itemOpen = ref(false),
  uploadKey = ref(0),
  pendingUpload = ref("");
const publishedVersion = ref(0),
  versions = ref<Row[]>([]),
  publicationNotes = ref(""),
  acknowledgmentReport = ref<Row | null>(null),
  snapshotPreview = ref<Row | null>(null);
async function publishCollection() {
  if (!editable.value || saving.value) return;
  await save();
  if (error.value) return;
  saving.value = true;
  try {
    await request(`/admin/collections/${id}/publish`, {
      method: "POST",
      body: {
        expected_version: publishedVersion.value,
        notes: publicationNotes.value,
      },
    });
    success.value =
      "Новая версия опубликована. Сотрудникам нужно подтвердить ознакомление.";
    publicationNotes.value = "";
    acknowledgmentReport.value = null;
    await load();
  } catch (cause) {
    error.value = (cause as Error).message;
  } finally {
    saving.value = false;
  }
}
async function loadAcknowledgments(version: number) {
  try {
    acknowledgmentReport.value = await request<Row>(
      `/admin/collections/${id}/acknowledgments?version=${version}`,
    );
  } catch (cause) {
    error.value = (cause as Error).message;
  }
}
const editable = computed(() => !id || canEditResource(originalScope.value));
const form = reactive<{
  title: string;
  subtitle: string;
  subdivision_ids: string[];
}>({ title: "", subtitle: "", subdivision_ids: [] });
const itemDefaults = () => ({
  id: "",
  type: "information",
  name: "",
  description: "",
  instructions: "",
  text: "",
  steps: [] as string[],
  attachments: [] as Row[],
  original: {} as Row,
  position: 1,
});
const itemForm = reactive(itemDefaults());
const draftContent = computed(() => ({
  ...itemForm.original,
  text: itemForm.text.trim(),
  steps: itemForm.steps.map((step) => step.trim()).filter(Boolean),
  attachments: itemForm.attachments.map((attachment) => ({ ...attachment })),
}));
const draftItem = computed(() => ({
  id: itemForm.id,
  name: itemForm.name,
  description: itemForm.description,
  instructions: itemForm.instructions,
  content: draftContent.value,
  position: itemForm.position,
}));
const previewValue = computed(() => {
  const result = items.value.map((item) =>
    itemOpen.value && item.id === itemForm.id ? draftItem.value : item,
  );
  if (itemOpen.value && !itemForm.id) result.push(draftItem.value);
  return { ...form, items: result };
});
const needsText = computed(
  () =>
    !itemForm.attachments.length && !itemForm.steps.some((step) => step.trim()),
);
async function load() {
  loading.value = true;
  error.value = "";
  try {
    const [collection, itemData] = await Promise.all([
      id ? request<Row>(`/admin/collections/${id}`) : Promise.resolve(null),
      id ? allRows(`/admin/collections/${id}/items`) : Promise.resolve([]),
    ]);
    items.value = itemData;
    if (collection) {
      form.title = collection.title;
      form.subtitle = collection.subtitle || "";
      form.subdivision_ids = collection.subdivision_ids || [];
      originalScope.value = [...form.subdivision_ids];
      active.value = collection.is_active;
      publishedVersion.value = collection.published_version || 0;
      versions.value = (
        await request<{ items: Row[] }>(`/admin/collections/${id}/versions`)
      ).items;
    }
  } catch (cause) {
    error.value = (cause as Error).message;
  } finally {
    loading.value = false;
  }
}
onMounted(load);
async function save() {
  if (!editable.value || saving.value || !validateForm("#collection-form"))
    return;
  saving.value = true;
  error.value = "";
  try {
    const result = await request<Row>(
      `/admin/collections${id ? `/${id}` : ""}`,
      {
        method: id ? "PUT" : "POST",
        body: {
          title: form.title.trim(),
          subtitle: form.subtitle.trim() || null,
          subdivision_ids: form.subdivision_ids,
        },
      },
    );
    if (!id) await router.replace(`/knowledge/${result.id}`);
    else
      success.value =
        "Черновик сохранён. Опубликуйте его, чтобы изменения увидели сотрудники.";
  } catch (cause) {
    error.value = (cause as Error).message;
  } finally {
    saving.value = false;
  }
}
function newItem() {
  Object.assign(itemForm, itemDefaults(), { position: items.value.length + 1 });
  pendingUpload.value = "";
  uploadKey.value++;
  itemOpen.value = true;
  error.value = "";
}
function editItem(item: Row) {
  const content =
    item.content && typeof item.content === "object" ? item.content : {};
  Object.assign(itemForm, itemDefaults(), {
    id: item.id,
    type: item.type || "information",
    name: item.name,
    description: item.description || "",
    instructions: item.instructions || "",
    text: content.text || content.body || content.description || "",
    steps: Array.isArray(content.steps)
      ? content.steps.map((step: unknown) =>
          typeof step === "string" ? step : (step as Row)?.text || "",
        )
      : [],
    attachments: Array.isArray(content.attachments)
      ? content.attachments.map((attachment: Row) => ({ ...attachment }))
      : content.media_asset_id
        ? [
            {
              media_asset_id: content.media_asset_id,
              url: content.url || "",
              kind: content.kind || "file",
              title: content.title || "Файл",
            },
          ]
        : [],
    original: { ...content },
    position: item.position,
  });
  pendingUpload.value = "";
  uploadKey.value++;
  itemOpen.value = true;
  error.value = "";
}
function attach(asset: Row) {
  itemForm.attachments.push({
    media_asset_id: asset.id,
    url: asset.url,
    kind: asset.kind,
    title: asset.title || "Файл",
  });
  pendingUpload.value = "";
  uploadKey.value++;
}
async function saveItem() {
  if (
    !editable.value ||
    saving.value ||
    uploading.value ||
    !validateForm("#knowledge-item-form")
  )
    return;
  if (
    !itemForm.text.trim() &&
    !itemForm.steps.some((step) => step.trim()) &&
    !itemForm.attachments.length
  ) {
    error.value = "Добавьте текст, пункт списка или файл.";
    return;
  }
  saving.value = true;
  error.value = "";
  try {
    await request(
      `/admin/collections/${id}/items${itemForm.id ? `/${itemForm.id}` : ""}`,
      {
        method: itemForm.id ? "PUT" : "POST",
        body: {
          type: itemForm.type,
          name: itemForm.name.trim(),
          description: itemForm.description.trim() || null,
          instructions: itemForm.instructions.trim() || null,
          content: draftContent.value,
          position: Number(itemForm.position),
        },
      },
    );
    itemOpen.value = false;
    success.value = "Материал сохранён.";
    await load();
  } catch (cause) {
    error.value = (cause as Error).message;
  } finally {
    saving.value = false;
  }
}
async function deleteItem(item: Row) {
  if (!editable.value || !confirm(`Удалить «${item.name}»?`)) return;
  try {
    await request(`/admin/collections/${id}/items/${item.id}`, {
      method: "DELETE",
    });
    await load();
  } catch (cause) {
    error.value = (cause as Error).message;
  }
}
</script>
<template>
  <div class="page-head">
    <div>
      <RouterLink to="/knowledge" class="link small"
        >← К справочнику</RouterLink
      >
      <h1 style="margin-top: 12px">
        {{ id ? "Коллекция материалов" : "Новая коллекция" }}
      </h1>
      <p>Инструкции и стандарты для команды</p>
    </div>
    <div class="page-actions">
      <button
        class="button"
        type="button"
        :disabled="loading || uploading"
        @click="
          snapshotPreview = null;
          previewOpen = true;
        "
      >
        Предпросмотр черновика</button
      ><button
        v-if="id && editable && active"
        class="button"
        type="button"
        :disabled="saving || loading || uploading"
        @click="publishCollection"
      >
        Опубликовать версию {{ publishedVersion + 1 }}</button
      ><button
        v-if="editable"
        class="button primary"
        type="button"
        :disabled="saving || loading || !active"
        @click="save"
      >
        {{ saving ? "Сохраняем…" : "Сохранить" }}
      </button>
    </div>
  </div>
  <div v-if="error" class="error-box" role="alert">{{ error }}</div>
  <div v-if="success" class="notice-box success-box" role="status">
    {{ success }}
  </div>
  <section v-if="id && !loading" class="panel" style="margin-bottom: 20px">
    <h2>
      {{
        publishedVersion
          ? `Опубликована версия ${publishedVersion}`
          : "Коллекция ещё не опубликована"
      }}
    </h2>
    <p class="muted">
      Редактирование сохраняется в черновике. Каждая публикация требует нового
      подтверждения ознакомления.
    </p>
    <div v-if="editable && active" class="field">
      <label for="collection-version-notes">Что изменилось</label
      ><textarea
        id="collection-version-notes"
        v-model="publicationNotes"
        class="input"
        rows="2"
        maxlength="4000"
      />
    </div>
    <details>
      <summary>История публикаций · {{ versions.length }}</summary>
      <div v-for="version in versions" :key="version.id" class="toolbar">
        <strong>Версия {{ version.version }}</strong
        ><span class="muted small">{{
          new Date(version.published_at).toLocaleString("ru-RU")
        }}</span
        ><span>{{ version.notes }}</span
        ><span v-if="version.published_by_name" class="muted small"
          >Автор: {{ version.published_by_name }}</span
        ><button
          type="button"
          class="button small"
          @click="
            snapshotPreview = version.snapshot;
            previewOpen = true;
          "
        >
          Просмотреть</button
        ><button
          type="button"
          class="button small"
          @click="loadAcknowledgments(version.version)"
        >
          Ознакомление
        </button>
      </div>
    </details>
    <section v-if="acknowledgmentReport" style="margin-top: 16px">
      <h3>Ознакомление · версия {{ acknowledgmentReport.version }}</h3>
      <p>
        {{ acknowledgmentReport.acknowledged }} из
        {{ acknowledgmentReport.total }} сотрудников в вашем доступе
      </p>
      <div class="table-wrap">
        <table class="data-table">
          <thead>
            <tr>
              <th>Сотрудник</th>
              <th>Подтверждение</th>
            </tr>
          </thead>
          <tbody>
            <tr
              v-for="person in acknowledgmentReport.items"
              :key="person.user_id"
            >
              <td>{{ person.last_name }} {{ person.first_name }}</td>
              <td>
                {{
                  person.acknowledged_at
                    ? new Date(person.acknowledged_at).toLocaleString("ru-RU")
                    : "Не ознакомлен"
                }}
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </section>
  </section>
  <div v-if="loading" class="loading">Загружаем коллекцию…</div>
  <form v-else id="collection-form" @submit.prevent="save">
    <div v-if="!editable" class="notice-box" role="status">
      Общий материал · только просмотр. Изменения доступны руководителю.
    </div>
    <section class="panel">
      <h2>Коллекция</h2>
      <div class="field-grid">
        <div class="field">
          <label for="collection-title">Название</label
          ><input
            id="collection-title"
            v-model="form.title"
            :disabled="!editable || !active"
            required
            class="input"
            maxlength="50"
          />
        </div>
        <div class="field">
          <label for="collection-subtitle">Подзаголовок</label
          ><input
            id="collection-subtitle"
            v-model="form.subtitle"
            :disabled="!editable || !active"
            class="input"
            maxlength="50"
          />
        </div>
        <div class="field span-2">
          <ScopeField
            v-model="form.subdivision_ids"
            :readonly="!editable || !active"
            label="Доступ к коллекции"
          />
        </div>
      </div>
    </section>
    <template v-if="id"
      ><div class="section-heading" style="margin-top: 27px">
        <h2>
          Материалы <span class="muted numeric">{{ items.length }}</span>
        </h2>
        <button
          v-if="active && editable"
          type="button"
          class="button"
          @click="newItem"
        >
          Добавить материал
        </button>
      </div>
      <div v-if="!items.length" class="empty">
        Добавьте первый материал в коллекцию.
      </div>
      <div v-else class="table-wrap">
        <table class="data-table">
          <thead>
            <tr>
              <th>Название</th>
              <th>Порядок</th>
              <th class="align-right">Действия</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="item in items" :key="item.id">
              <td class="row-title">
                {{ item.name }}
                <div class="row-subtitle">{{ item.description || "—" }}</div>
              </td>
              <td>{{ item.position }}</td>
              <td class="align-right">
                <div class="page-actions" style="justify-content: flex-end">
                  <button
                    type="button"
                    class="link small"
                    @click="editItem(item)"
                  >
                    {{ editable && active ? "Изменить" : "Открыть" }}</button
                  ><button
                    v-if="editable && active"
                    class="link small danger-text"
                    type="button"
                    @click="deleteItem(item)"
                  >
                    Удалить
                  </button>
                </div>
              </td>
            </tr>
          </tbody>
        </table>
      </div></template
    >
    <div v-else class="notice-box" style="margin-top: 20px">
      Сохраните коллекцию, чтобы добавить материалы.
    </div>
  </form>
  <div
    v-if="itemOpen"
    class="side-panel"
    @click.self="!uploading && (itemOpen = false)"
  >
    <section
      class="side-panel-content wide-panel"
      role="dialog"
      aria-modal="true"
      aria-label="Материал справочника"
    >
      <div class="side-panel-head">
        <div>
          <h1>
            {{
              !editable || !active
                ? "Материал справочника"
                : itemForm.id
                  ? "Изменить материал"
                  : "Новый материал"
            }}
          </h1>
          <p class="muted">Содержание и файлы для команды</p>
        </div>
        <div class="page-actions">
          <button
            class="button small"
            type="button"
            :disabled="uploading"
            @click="
              snapshotPreview = null;
              previewOpen = true;
            "
          >
            Предпросмотр черновика</button
          ><button
            class="icon-button"
            type="button"
            :disabled="uploading"
            aria-label="Закрыть"
            @click="itemOpen = false"
          >
            ×
          </button>
        </div>
      </div>
      <div v-if="error" class="error-box" role="alert">{{ error }}</div>
      <form id="knowledge-item-form" @submit.prevent="saveItem">
        <div class="field-grid">
          <div class="field span-2">
            <label for="material-name">Название</label
            ><input
              id="material-name"
              v-model="itemForm.name"
              :disabled="!editable || !active"
              class="input"
              required
              maxlength="100"
            />
          </div>
          <div class="field span-2">
            <MarkdownEditor
              id="material-description"
              v-model="itemForm.description"
              label="Описание"
              :readonly="!editable || !active"
              :rows="2"
              compact
            />
          </div>
          <div class="field span-2">
            <MarkdownEditor
              id="material-text"
              v-model="itemForm.text"
              label="Содержание"
              :readonly="!editable || !active"
              :rows="8"
              :required="needsText"
            />
          </div>
          <div class="field span-2">
            <MarkdownEditor
              id="material-instructions"
              v-model="itemForm.instructions"
              label="Дополнительные указания"
              :readonly="!editable || !active"
              :rows="3"
              compact
            />
          </div>
          <div class="field span-2">
            <span>Пункты / шаги</span>
            <div
              v-for="(_, index) in itemForm.steps"
              :key="index"
              class="content-list-row markdown-list-row"
            >
              <span class="muted">{{ index + 1 }}.</span
              ><MarkdownEditor
                :id="`material-step-${index}`"
                v-model="itemForm.steps[index]"
                :label="`Шаг ${index + 1}`"
                :readonly="!editable || !active"
                :rows="2"
                compact
              /><button
                v-if="editable && active"
                class="icon-button"
                type="button"
                :aria-label="`Удалить шаг ${index + 1}`"
                @click="itemForm.steps.splice(index, 1)"
              >
                ×
              </button>
            </div>
            <button
              v-if="editable && active"
              class="button small"
              type="button"
              style="align-self: flex-start"
              @click="itemForm.steps.push('')"
            >
              Добавить шаг
            </button>
          </div>
          <div class="field span-2">
            <span>Файлы</span>
            <div class="material-attachments">
              <div
                v-for="(attachment, index) in itemForm.attachments"
                :key="attachment.media_asset_id || index"
                class="material-attachment"
              >
                <div class="material-attachment-head">
                  <strong>{{ attachment.title || "Файл" }}</strong
                  ><button
                    v-if="editable && active"
                    class="text-button danger-text"
                    type="button"
                    @click="itemForm.attachments.splice(index, 1)"
                  >
                    Убрать из материала
                  </button>
                </div>
                <MediaPreview
                  :asset-id="attachment.media_asset_id || attachment.id"
                  :url="attachment.url"
                  :kind="attachment.kind || 'file'"
                  :title="attachment.title"
                />
              </div>
            </div>
            <UploadField
              v-if="editable && active"
              :key="uploadKey"
              v-model="pendingUpload"
              kind="auto"
              label="Добавить файл"
              :subdivision-ids="form.subdivision_ids"
              @uploaded="attach"
              @busy="uploading = $event"
            /><span v-else-if="!itemForm.attachments.length" class="muted small"
              >Файлов нет.</span
            >
          </div>
          <div class="field">
            <label for="material-position">Позиция</label
            ><input
              id="material-position"
              v-model.number="itemForm.position"
              :disabled="!editable || !active"
              class="input"
              type="number"
              min="1"
              required
            />
          </div>
        </div>
        <div class="form-actions">
          <button
            v-if="editable && active"
            class="button primary"
            :disabled="saving || uploading"
          >
            {{ saving ? "Сохраняем…" : "Сохранить материал" }}</button
          ><button
            type="button"
            class="button"
            :disabled="uploading"
            @click="itemOpen = false"
          >
            {{ editable && active ? "Отмена" : "Закрыть" }}
          </button>
        </div>
      </form>
    </section>
  </div>
  <LearningPreview
    v-if="previewOpen"
    kind="collection"
    :value="snapshotPreview || previewValue"
    @close="previewOpen = false"
  />
</template>
