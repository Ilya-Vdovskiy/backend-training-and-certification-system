<script setup lang="ts">
import { computed, onMounted, reactive, ref } from "vue";
import { RouterLink, useRoute, useRouter } from "vue-router";
import { canEditResource, request, allRows, type Row } from "../api";
import { validateForm } from "../forms";
import { useEditorDraft } from "../editorDraft";
import { vModalFocus } from "../modalFocus";
import ScopeField from "../components/ScopeField.vue";
import MarkdownEditor from "../components/MarkdownEditor.vue";
import LearningPreview from "../components/LearningPreview.vue";
import ContentBlocks from "../components/ContentBlocks.vue";
import MediaPreview from "../components/MediaPreview.vue";
import { contentBlockPayload, legacyMaterialAttachments, materialBlocks, materialContentKeys, missingMedia, newContentBlock, type ContentBlock } from "../content";
import { richTextSummary } from "../richText";
const route = useRoute(),
  router = useRouter(),
  id = typeof route.params.id === "string" ? route.params.id : "";
const loading = ref(true),
  saving = ref(false),
  uploads = ref(0),
  error = ref(""),
  success = ref(""),
  items = ref<Row[]>([]),
  active = ref(true),
  originalScope = ref<string[]>([]),
  previewOpen = ref(false),
  itemOpen = ref(false),
  previewingItem = ref(false);
const loaded = ref(!id);
const editable = computed(() => loaded.value && (!id || canEditResource(originalScope.value)));
const readonly = computed(() => !editable.value || !active.value);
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
  blocks: [] as ContentBlock[],
  details: {} as Row,
  audio: [] as Row[],
  showInstructions: false,
  position: 1,
});
const itemForm = reactive(itemDefaults());
const itemBaseline = ref("");
const itemDirty = computed(
  () => itemOpen.value && JSON.stringify(itemForm) !== itemBaseline.value,
);
const editor = useEditorDraft(
  () => ({
    collection: { ...form },
    item: itemDirty.value ? { fields: { ...itemForm }, baseline: itemBaseline.value } : null,
  }),
  (value) => {
    Object.assign(form, value.collection);
    if (value.item) {
      Object.assign(itemForm, value.item.fields);
      itemBaseline.value = value.item.baseline;
      itemOpen.value = true;
    }
  },
);
const draftContent = computed(() => ({
  ...itemForm.details,
  ...(itemForm.audio.length ? { attachments: itemForm.audio } : {}),
  ...(itemForm.blocks.length ? { blocks: itemForm.blocks.map((block, index) => contentBlockPayload(block, index)) } : {}),
}));
const draftItem = computed(() => ({
  id: itemForm.id,
  name: itemForm.name,
  description: itemForm.description,
  instructions: itemForm.instructions,
  content: {
    ...draftContent.value,
    blocks: draftContent.value.blocks?.map((block, index) => ({
      ...block, media_url: itemForm.blocks[index]?.media_url,
    })),
  },
  position: itemForm.position,
}));
const previewValue = computed(() => previewingItem.value ? draftItem.value : { ...form, items: items.value });
function preview(material = false) {
  previewingItem.value = material;
  previewOpen.value = true;
}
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
    }
    loaded.value = true;
    editor.loadDraft(editable.value && active.value);
  } catch (cause) {
    error.value = (cause as Error).message;
  } finally {
    loading.value = false;
  }
}
onMounted(load);
async function save() {
  if (!editable.value || !active.value || saving.value || loading.value || uploads.value ||
      !validateForm("#collection-form"))
    return false;
  const saved = { collection: { ...form }, item: null };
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
    editor.markSaved(saved);
    originalScope.value = [...(result.subdivision_ids || [])];
    if (!id) await router.replace(`/knowledge/${result.id}`);
    else success.value = "Коллекция сохранена.";
    return true;
  } catch (cause) {
    error.value = (cause as Error).message;
    return false;
  } finally {
    saving.value = false;
  }
}
function newItem() {
  if (!closeItem()) return;
  Object.assign(itemForm, itemDefaults(), {
    position: Math.max(0, ...items.value.map((item) => Number(item.position))) + 1,
    blocks: [newContentBlock()],
  });
  itemBaseline.value = JSON.stringify(itemForm);
  itemOpen.value = true;
  error.value = "";
}
function editItem(item: Row) {
  if (!closeItem()) return;
  const content = item.content && typeof item.content === "object" ? item.content : {};
  const details = Array.isArray(content) ? { ingredients: content } : { ...content };
  for (const key of materialContentKeys) delete details[key];
  Object.assign(itemForm, itemDefaults(), {
    id: item.id,
    type: item.type || "information",
    name: item.name,
    description: item.description || "",
    instructions: item.instructions || "",
    blocks: materialBlocks(content, false),
    details,
    audio: legacyMaterialAttachments(content).filter((attachment) => attachment.kind === "audio"),
    showInstructions: Boolean(item.instructions),
    position: item.position,
  });
  itemBaseline.value = JSON.stringify(itemForm);
  itemOpen.value = true;
  error.value = "";
}
function closeItem() {
  if (saving.value || uploads.value) return false;
  if (itemDirty.value && !confirm("Закрыть материал и потерять несохранённые изменения?"))
    return false;
  itemOpen.value = false;
  return true;
}
async function saveItem() {
  if (
    readonly.value ||
    saving.value ||
    uploads.value ||
    !validateForm("#knowledge-item-form")
  )
    return;
  if (!itemForm.blocks.length && !itemForm.audio.length && !Object.keys(itemForm.details).length) {
    error.value = "Добавьте хотя бы один блок.";
    return;
  }
  if (missingMedia(itemForm.blocks)) {
    error.value = "Загрузите файл в каждом медиаблоке.";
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
    items.value = await allRows(`/admin/collections/${id}/items`);
  } catch (cause) {
    error.value = (cause as Error).message;
  } finally {
    saving.value = false;
  }
}
async function deleteItem(item: Row) {
  if (readonly.value || saving.value || !confirm(`Удалить «${item.name}»?`)) return;
  try {
    await request(`/admin/collections/${id}/items/${item.id}`, {
      method: "DELETE",
    });
    items.value = await allRows(`/admin/collections/${id}/items`);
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
      <div class="editor-title">
        <h1>{{ id ? form.title || "Коллекция материалов" : "Новая коллекция" }}</h1>
        <span v-if="id && !loading" class="badge" :class="active ? 'positive' : 'negative'">
          {{ active ? "Действует" : "Архив" }}
        </span>
      </div>
    </div>
    <div v-if="loaded" class="page-actions">
      <button class="button" type="button" :disabled="loading || !!uploads" @click="preview()">
        Предпросмотр
      </button>
      <button
        v-if="!readonly"
        class="button primary"
        type="button"
        :disabled="saving || loading || !active"
        @click="save"
      >
        {{ saving ? "Сохраняем…" : "Сохранить" }}
      </button>
    </div>
  </div>
  <div v-if="error && !itemOpen" class="error-box" role="alert">{{ error }}</div>
  <div v-if="editor.restored.value" class="notice-box" role="status">
    Несохранённые изменения восстановлены после повторного входа.
  </div>
  <div v-if="success" class="notice-box success-box" role="status">
    {{ success }}
  </div>
  <div v-if="loading" class="loading">Загружаем коллекцию…</div>
  <form v-else-if="loaded" id="collection-form" @submit.prevent="save">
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
            :disabled="!editable || !active || saving"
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
            :disabled="!editable || !active || saving"
            class="input"
            maxlength="50"
          />
        </div>
        <div class="field span-2">
          <ScopeField
            v-model="form.subdivision_ids"
            :readonly="!editable || !active || saving"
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
                <div v-if="item.description" class="row-subtitle">{{ richTextSummary(item.description) }}</div>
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
    @click.self="closeItem"
  >
    <section
      v-modal-focus="closeItem"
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
        </div>
        <div class="page-actions">
          <button class="button small" type="button" :disabled="!!uploads" @click="preview(true)">
            Предпросмотр
          </button>
          <button
            class="icon-button"
            type="button"
            :disabled="!!uploads || saving"
            aria-label="Закрыть"
            @click="closeItem"
          >
            ×
          </button>
        </div>
      </div>
      <div v-if="error" class="error-box" role="alert">{{ error }}</div>
      <form id="knowledge-item-form" novalidate @submit.prevent="saveItem">
        <fieldset class="editor-fieldset" :disabled="saving">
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
            <div v-if="itemForm.showInstructions" class="field span-2">
              <MarkdownEditor
                id="material-instructions" v-model="itemForm.instructions"
                label="Дополнительные указания" :readonly="readonly" :rows="3" compact
              />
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
          <ContentBlocks
            id="material-block" :blocks="itemForm.blocks" :readonly="readonly" :busy="!!uploads"
            :subdivision-ids="form.subdivision_ids" @busy="uploads += $event ? 1 : -1"
          />
          <section v-if="itemForm.audio.length" class="material-attachments">
            <h3>Аудиофайлы</h3>
            <div v-for="(audio, index) in itemForm.audio" :key="index" class="material-attachment">
              <div class="material-attachment-head">
                <strong>{{ audio.title || "Аудиофайл" }}</strong>
                <button
                  v-if="!readonly" type="button" class="text-button danger-text"
                  @click="itemForm.audio.splice(index, 1)"
                >Удалить</button>
              </div>
              <MediaPreview
                kind="audio" :asset-id="audio.media_asset_id || audio.id"
                :url="audio.url" :title="audio.title" :caption="audio.caption"
              />
            </div>
          </section>
          <div class="form-actions">
            <button
              v-if="editable && active"
              class="button primary"
              :disabled="saving || !!uploads"
            >
              {{ saving ? "Сохраняем…" : "Сохранить материал" }}</button
            ><button
              type="button"
              class="button"
              :disabled="!!uploads || saving"
              @click="closeItem"
            >
              {{ editable && active ? "Отмена" : "Закрыть" }}
            </button>
          </div>
        </fieldset>
      </form>
    </section>
  </div>
  <LearningPreview
    v-if="previewOpen"
    :kind="previewingItem ? 'material' : 'collection'"
    :value="previewValue"
    :unsaved="editor.dirty.value"
    @close="previewOpen = false"
  />
</template>
