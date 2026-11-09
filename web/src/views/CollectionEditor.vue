<script setup lang="ts">
import { onMounted, reactive, ref } from "vue";
import { RouterLink, useRoute, useRouter } from "vue-router";
import { request, rows, allRows, type Row, type List } from "../api";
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
  contentText: string;
  position: number;
}>({
  id: "",
  type: "service",
  name: "",
  description: "",
  instructions: "",
  contentText: '{\n  "text": ""\n}',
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
    contentText: '{\n  "text": ""\n}',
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
    contentText: JSON.stringify(item.content, null, 2),
    position: item.position,
  });
  itemOpen.value = true;
}
async function saveItem() {
  let content: unknown;
  try {
    content = JSON.parse(itemForm.contentText);
    if (!content || typeof content !== "object" || !Object.keys(content).length)
      throw new Error(
        "Содержимое должно быть непустым JSON-объектом или массивом.",
      );
  } catch (cause) {
    error.value =
      cause instanceof SyntaxError
        ? "Ошибка синтаксиса JSON в содержимом."
        : (cause as Error).message;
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
      class="button primary"
      :disabled="saving || loading || !active"
      @click="save"
    >
      {{ saving ? "Сохраняем…" : "Сохранить" }}
    </button>
  </div>
  <div v-if="error" class="error-box" role="alert">{{ error }}</div>
  <div v-if="success" class="notice-box success-box" role="status">
    {{ success }}
  </div>
  <div v-if="loading" class="loading">Загружаем коллекцию…</div>
  <template v-else
    ><section class="panel">
      <h2>Коллекция</h2>
      <div class="field-grid">
        <div class="field">
          <label for="collection-title">Название</label
          ><input
            id="collection-title"
            v-model="form.title"
            class="input"
            maxlength="50"
          />
        </div>
        <div class="field">
          <label for="collection-subtitle">Подзаголовок</label
          ><input
            id="collection-subtitle"
            v-model="form.subtitle"
            class="input"
            maxlength="50"
          />
        </div>
        <div class="field span-2">
          <span>Подразделения</span>
          <div class="checkbox-list">
            <label
              v-for="sub in subdivisions"
              :key="sub.id"
              class="inline-check"
              ><input
                v-model="form.subdivision_ids"
                type="checkbox"
                :value="sub.id"
              />{{ sub.name }}</label
            ><span v-if="!subdivisions.length" class="muted"
              >Подразделений пока нет.</span
            >
          </div>
          <small class="muted"
            >Выберите подразделения, которым назначена коллекция.</small
          >
        </div>
      </div>
    </section>
    <template v-if="id"
      ><div class="section-heading" style="margin-top: 27px">
        <h2>
          Материалы <span class="muted numeric">{{ items.length }}</span>
        </h2>
        <button v-if="active" class="button" @click="newItem">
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
                      ? "Инструкция / рецепт"
                      : "Информация"
                }}
              </td>
              <td>{{ item.position }}</td>
              <td class="align-right">
                <div class="page-actions" style="justify-content: flex-end">
                  <button class="link small" @click="editItem(item)">
                    Изменить</button
                  ><button
                    class="link small"
                    style="color: var(--negative)"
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
    ></template
  >
  <div v-if="itemOpen" class="side-panel" @click.self="itemOpen = false">
    <section
      class="side-panel-content"
      role="dialog"
      aria-modal="true"
      aria-label="Материал справочника"
    >
      <div class="side-panel-head">
        <div>
          <h1>{{ itemForm.id ? "Изменить материал" : "Новый материал" }}</h1>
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
      <form @submit.prevent="saveItem">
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
                <option value="recipe">Инструкция / рецепт</option>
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
            <label
              >Содержимое (JSON)<textarea
                v-model="itemForm.contentText"
                class="mono"
                rows="7"
                spellcheck="false"
              ></textarea></label
            ><small class="muted"
              >Например: {"steps":["Открыть площадку","Проверить
              оборудование"]}</small
            >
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
        <div class="form-actions">
          <button class="button primary" :disabled="saving">
            Сохранить материал</button
          ><button type="button" class="button" @click="itemOpen = false">
            Отмена
          </button>
        </div>
      </form>
    </section>
  </div>
</template>
