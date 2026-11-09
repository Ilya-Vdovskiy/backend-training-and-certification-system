<script setup lang="ts">
import { computed, onMounted, reactive, ref } from "vue";
import { RouterLink, useRoute, useRouter } from "vue-router";
import { canEditResource, request, rows, allRows, type Row } from "../api";
import { validateForm } from "../forms";
import ScopeField from "../components/ScopeField.vue";
const route = useRoute(),
  router = useRouter(),
  id = typeof route.params.id === "string" ? route.params.id : "";
const loading = ref(true),
  saving = ref(false),
  error = ref(""),
  success = ref(""),
  subdivisions = ref<Row[]>([]),
  items = ref<Row[]>([]),
  active = ref(true);
const originalScope = ref<string[]>([]);
const editable = computed(() => !id || canEditResource(originalScope.value));
const form = reactive<{
  title: string;
  subtitle: string;
  subdivision_ids: string[];
}>({ title: "", subtitle: "", subdivision_ids: [] });
const itemForm = reactive<{
  id: string;
  type: string;
  name: string;
  description: string;
  instructions: string;
  text: string;
  steps: string[];
  original: Row;
  position: number;
}>({
  id: "",
  type: "service",
  name: "",
  description: "",
  instructions: "",
  text: "",
  steps: [""],
  original: {},
  position: 1,
});
const itemOpen = ref(false);
async function load() {
  loading.value = true;
  error.value = "";
  try {
    const [subs, collection, itemData] = await Promise.all([
      allRows("/admin/subdivisions"),
      id ? request<Row>(`/admin/collections/${id}`) : Promise.resolve(null),
      id ? allRows(`/admin/collections/${id}/items`) : Promise.resolve([]),
    ]);
    subdivisions.value = rows(subs);
    items.value = rows(itemData);
    if (collection) {
      form.title = collection.title;
      form.subtitle = collection.subtitle || "";
      form.subdivision_ids = collection.subdivision_ids || [];
      originalScope.value = [...form.subdivision_ids];
      active.value = collection.is_active;
    }
  } catch (cause) {
    error.value = (cause as Error).message;
  } finally {
    loading.value = false;
  }
}
onMounted(load);
async function save() {
  if (!editable.value) return;
  if (!validateForm("#collection-form")) return;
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
    else success.value = "Коллекция сохранена.";
  } catch (cause) {
    error.value = (cause as Error).message;
  } finally {
    saving.value = false;
  }
}
function newItem() {
  Object.assign(itemForm, {
    id: "",
    type: "service",
    name: "",
    description: "",
    instructions: "",
    text: "",
    steps: [""],
    original: {},
    position: items.value.length + 1,
  });
  itemOpen.value = true;
}
function editItem(item: Row) {
  Object.assign(itemForm, {
    id: item.id,
    type: item.type,
    name: item.name,
    description: item.description || "",
    instructions: item.instructions || "",
    text: item.content?.text || "",
    steps: Array.isArray(item.content?.steps)
      ? item.content.steps.map((step: any) =>
          typeof step === "string" ? step : step.text || "",
        )
      : [""],
    original:
      item.content && typeof item.content === "object"
        ? { ...item.content }
        : {},
    position: item.position,
  });
  itemOpen.value = true;
}
async function saveItem() {
  if (!editable.value) return;
  if (!validateForm("#knowledge-item-form")) return;
  const content = {
    ...itemForm.original,
    text: itemForm.text.trim(),
    steps: itemForm.steps.map((step) => step.trim()).filter(Boolean),
  };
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
          content,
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
  if (!editable.value) return;
  if (!confirm(`Удалить «${item.name}»?`)) return;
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
      <p>Доступные команде инструкции и стандарты</p>
    </div>
    <button
      v-if="editable"
      class="button primary"
      :disabled="saving || loading || !active"
      @click="save"
      type="button"
    >
      {{ saving ? "Сохраняем…" : "Сохранить" }}
    </button>
  </div>
  <div v-if="error" class="error-box" role="alert">{{ error }}</div>
  <div v-if="success" class="notice-box success-box" role="status">
    {{ success }}
  </div>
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
            :disabled="!editable"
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
            :disabled="!editable"
            class="input"
            maxlength="50"
          />
        </div>
        <div class="field span-2">
          <ScopeField
            v-model="form.subdivision_ids"
            :readonly="!editable"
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
              <th>Тип</th>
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
              <td>
                {{
                  item.type === "service"
                    ? "Сервис"
                    : item.type === "recipe"
                      ? "Инструкция"
                      : "Информация"
                }}
              </td>
              <td>{{ item.position }}</td>
              <td class="align-right">
                <div class="page-actions" style="justify-content: flex-end">
                  <button
                    type="button"
                    class="link small"
                    @click="editItem(item)"
                  >
                    {{ editable ? "Изменить" : "Открыть" }}</button
                  ><button
                    class="link small"
                    style="color: var(--negative)"
                    type="button"
                    v-if="editable"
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
  </form>
  <div v-if="itemOpen" class="side-panel" @click.self="itemOpen = false">
    <section
      class="side-panel-content"
      role="dialog"
      aria-modal="true"
      aria-label="Материал справочника"
    >
      <div class="side-panel-head">
        <div>
          <h1>
            {{
              !editable
                ? "Материал справочника"
                : itemForm.id
                  ? "Изменить материал"
                  : "Новый материал"
            }}
          </h1>
          <p class="muted">Инструкция для команды</p>
        </div>
        <button
          class="icon-button"
          aria-label="Закрыть"
          @click="itemOpen = false"
        >
          ×
        </button>
      </div>
      <div v-if="error" class="error-box" role="alert">{{ error }}</div>
      <form id="knowledge-item-form" @submit.prevent="saveItem">
        <fieldset class="editor-fieldset" :disabled="!editable">
          <div class="field-grid">
            <div class="field">
              <label
                >Название<input v-model="itemForm.name" class="input" required
              /></label>
            </div>
            <div class="field">
              <label
                >Тип<select v-model="itemForm.type">
                  <option value="service">Сервис</option>
                  <option v-if="itemForm.type === 'recipe'" value="recipe">
                    Инструкция
                  </option>
                  <option value="information">Информация</option>
                </select></label
              >
            </div>
            <div class="field span-2">
              <label
                >Описание<input v-model="itemForm.description" class="input"
              /></label>
            </div>
            <div class="field span-2">
              <label
                >Указания<textarea v-model="itemForm.instructions"></textarea>
              </label>
            </div>
            <div class="field span-2">
              <label for="material-text">Текст материала</label
              ><textarea
                id="material-text"
                v-model="itemForm.text"
                class="content-text"
                rows="8"
                required
                placeholder="Текст с абзацами и переносами строк"
              ></textarea>
            </div>
            <div class="field span-2">
              <span>Шаги / пункты</span>
              <div
                v-for="(_, index) in itemForm.steps"
                :key="index"
                class="content-list-row"
              >
                <span class="muted">{{ index + 1 }}.</span
                ><input
                  v-model="itemForm.steps[index]"
                  class="input"
                  :aria-label="`Шаг ${index + 1}`"
                /><button
                  class="icon-button"
                  type="button"
                  aria-label="Удалить шаг"
                  v-if="editable"
                  @click="itemForm.steps.splice(index, 1)"
                >
                  ×
                </button>
              </div>
              <button
                class="button small"
                type="button"
                style="align-self: flex-start"
                v-if="editable"
                @click="itemForm.steps.push('')"
              >
                Добавить шаг
              </button>
            </div>
            <div class="field">
              <label
                >Позиция<input
                  v-model.number="itemForm.position"
                  class="input"
                  type="number"
                  min="1"
                  required
              /></label>
            </div>
          </div>
        </fieldset>
        <div class="form-actions">
          <button v-if="editable" class="button primary" :disabled="saving">
            Сохранить материал</button
          ><button type="button" class="button" @click="itemOpen = false">
            Отмена
          </button>
        </div>
      </form>
    </section>
  </div>
</template>
