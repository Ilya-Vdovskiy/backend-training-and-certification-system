<script setup lang="ts">
import { onMounted, reactive, ref } from "vue";
import { RouterLink, useRoute, useRouter } from "vue-router";
import { request, allRows, rows, type Row, type List } from "../api";
const route = useRoute(),
  router = useRouter();
const id = typeof route.params.id === "string" ? route.params.id : "";
const loading = ref(!!id),
  saving = ref(false),
  error = ref(""),
  success = ref(""),
  status = ref("draft"),
  media = ref<Row[]>([]);
type Block = { type: string; contentText: string; media_asset_id: string };
type Module = { title: string; description: string; blocks: Block[] };
const form = reactive<{
  title: string;
  description: string;
  category: string;
  duration: number | null;
  modules: Module[];
}>({
  title: "",
  description: "",
  category: "mandatory",
  duration: null,
  modules: [],
});
const types = [
  ["text", "Текст"],
  ["list", "Список"],
  ["checklist", "Чеклист"],
  ["quote", "Цитата"],
  ["warning", "Важно"],
  ["recipe", "Инструкция / рецепт"],
  ["video", "Видео"],
  ["image", "Изображение"],
  ["file", "Файл"],
];
function newBlock(): Block {
  return {
    type: "text",
    contentText: '{\n  "text": ""\n}',
    media_asset_id: "",
  };
}
function addModule() {
  form.modules.push({ title: "", description: "", blocks: [newBlock()] });
}
function removeModule(index: number) {
  if (confirm("Удалить модуль из курса?")) form.modules.splice(index, 1);
}
async function load() {
  loading.value = true;
  error.value = "";
  try {
    const [course, mediaData] = await Promise.all([
      id ? request<Row>(`/admin/courses/${id}`) : Promise.resolve(null),
      allRows("/admin/media"),
    ]);
    media.value = rows(mediaData);
    if (course) {
      form.title = course.title;
      form.description = course.description || "";
      form.category = course.category;
      form.duration = course.duration ?? null;
      form.modules = (course.modules || []).map((m: Row) => ({
        title: m.title,
        description: m.description || "",
        blocks: (m.blocks || []).map((b: Row) => ({
          type: b.type,
          contentText: JSON.stringify(b.content, null, 2),
          media_asset_id: b.media_asset_id || "",
        })),
      }));
      status.value = course.status;
    }
  } catch (cause) {
    error.value = (cause as Error).message;
  } finally {
    loading.value = false;
  }
}
onMounted(load);
async function save() {
  error.value = "";
  success.value = "";
  let modules: Row[];
  try {
    modules = form.modules.map((module, i) => ({
      title: module.title.trim(),
      description: module.description.trim() || null,
      position: i + 1,
      blocks: module.blocks.map((block, j) => {
        const content = JSON.parse(block.contentText);
        if (
          !content ||
          Array.isArray(content) ||
          typeof content !== "object" ||
          !Object.keys(content).length
        )
          throw new Error(
            `Блок ${j + 1} в модуле ${i + 1}: содержимое должно быть непустым JSON-объектом.`,
          );
        return {
          type: block.type,
          position: j + 1,
          content,
          ...(block.media_asset_id
            ? { media_asset_id: block.media_asset_id }
            : {}),
        };
      }),
    }));
  } catch (cause) {
    error.value =
      cause instanceof SyntaxError
        ? "Проверьте JSON в блоках: есть ошибка синтаксиса."
        : (cause as Error).message;
    return;
  }
  saving.value = true;
  try {
    const result = await request<Row>(`/admin/courses${id ? `/${id}` : ""}`, {
      method: id ? "PUT" : "POST",
      body: {
        title: form.title.trim(),
        description: form.description.trim() || null,
        category: form.category,
        duration: form.duration ? Number(form.duration) : null,
        modules,
      },
    });
    if (!id) await router.replace(`/courses/${result.id}`);
    else {
      success.value = "Курс сохранён.";
      await load();
    }
  } catch (cause) {
    error.value = (cause as Error).message;
  } finally {
    saving.value = false;
  }
}
async function publish() {
  if (!id) return;
  try {
    await request(`/admin/courses/${id}/publish`, { method: "POST" });
    status.value = "published";
    success.value = "Курс опубликован.";
  } catch (cause) {
    error.value = (cause as Error).message;
  }
}
</script>
<template>
  <div class="page-head">
    <div>
      <RouterLink to="/courses" class="link small"
        >← К списку курсов</RouterLink
      >
      <h1 style="margin-top: 12px">
        {{ id ? "Редактор курса" : "Новый курс" }}
      </h1>
      <p>
        {{
          id
            ? "Модули и содержание курса"
            : "Сначала сохраните черновик, затем опубликуйте его"
        }}
      </p>
    </div>
    <div class="page-actions">
      <span
        v-if="id"
        class="badge"
        :class="status === 'published' ? 'positive' : ''"
        >{{
          status === "published"
            ? "Опубликован"
            : status === "archived"
              ? "Архив"
              : "Черновик"
        }}</span
      ><button v-if="id && status === 'draft'" class="button" @click="publish">
        Опубликовать</button
      ><button
        class="button primary"
        :disabled="saving || loading || status === 'archived'"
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
  <div v-if="loading" class="loading">Загружаем курс…</div>
  <template v-else
    ><section class="panel">
      <h2>Основное</h2>
      <div class="field-grid">
        <div class="field span-2">
          <label for="course-title">Название</label
          ><input
            id="course-title"
            v-model="form.title"
            class="input"
            maxlength="100"
            required
          />
        </div>
        <div class="field span-2">
          <label for="course-description">Описание</label
          ><textarea
            id="course-description"
            v-model="form.description"
          ></textarea>
        </div>
        <div class="field">
          <label for="course-category">Категория</label
          ><select id="course-category" v-model="form.category">
            <option value="mandatory">Обязательный</option>
            <option value="urgent">Срочный</option>
            <option value="additional">Дополнительный</option>
          </select>
        </div>
        <div class="field">
          <label for="course-duration">Длительность, мин</label
          ><input
            id="course-duration"
            v-model.number="form.duration"
            class="input"
            type="number"
            min="1"
            placeholder="Не указана"
          />
        </div>
      </div>
    </section>
    <div class="section-heading" style="margin-top: 27px">
      <h2>
        Модули <span class="muted numeric">{{ form.modules.length }}</span>
      </h2>
      <button class="button" @click="addModule">Добавить модуль</button>
    </div>
    <div v-if="!form.modules.length" class="empty">
      Добавьте модуль и хотя бы один блок, чтобы курс можно было опубликовать.
    </div>
    <section
      v-for="(module, mi) in form.modules"
      :key="mi"
      class="editor-section"
    >
      <div class="editor-section-head">
        <h2>Модуль {{ mi + 1 }}</h2>
        <button
          class="text-button"
          style="color: var(--negative)"
          @click="removeModule(mi)"
        >
          Удалить модуль
        </button>
      </div>
      <div class="field-grid">
        <div class="field">
          <label :for="`module-${mi}-title`">Название</label
          ><input
            :id="`module-${mi}-title`"
            v-model="module.title"
            class="input"
            maxlength="50"
          />
        </div>
        <div class="field">
          <label :for="`module-${mi}-desc`">Описание</label
          ><input
            :id="`module-${mi}-desc`"
            v-model="module.description"
            class="input"
          />
        </div>
      </div>
      <div class="section-heading" style="margin-top: 20px">
        <h3>Блоки</h3>
        <button class="button small" @click="module.blocks.push(newBlock())">
          Добавить блок
        </button>
      </div>
      <div v-for="(block, bi) in module.blocks" :key="bi" class="nested-card">
        <div class="editor-section-head">
          <strong>Блок {{ bi + 1 }}</strong
          ><button
            class="text-button"
            style="color: var(--negative)"
            @click="module.blocks.splice(bi, 1)"
          >
            Удалить
          </button>
        </div>
        <div class="field-grid">
          <div class="field">
            <label :for="`block-${mi}-${bi}-type`">Тип</label
            ><select :id="`block-${mi}-${bi}-type`" v-model="block.type">
              <option v-for="type in types" :key="type[0]" :value="type[0]">
                {{ type[1] }}
              </option>
            </select>
          </div>
          <div
            v-if="['video', 'image', 'file'].includes(block.type)"
            class="field"
          >
            <label :for="`block-${mi}-${bi}-media`">Медиафайл</label
            ><select
              :id="`block-${mi}-${bi}-media`"
              v-model="block.media_asset_id"
            >
              <option value="">Выберите файл</option>
              <option v-for="asset in media" :key="asset.id" :value="asset.id">
                {{ asset.title }}
              </option>
            </select>
          </div>
          <div class="field span-2">
            <label :for="`block-${mi}-${bi}-content`">Содержимое (JSON)</label
            ><textarea
              :id="`block-${mi}-${bi}-content`"
              v-model="block.contentText"
              class="mono"
              rows="5"
              spellcheck="false"
            ></textarea
            ><span class="muted small"
              >Например: {"text":"Правила работы"}. Поля отображаются как текст
              в панели сотрудника.</span
            >
          </div>
        </div>
      </div>
    </section></template
  >
</template>
