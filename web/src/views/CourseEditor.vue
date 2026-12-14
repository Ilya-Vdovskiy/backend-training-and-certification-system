<script setup lang="ts">
import { computed, onMounted, reactive, ref } from "vue";
import { RouterLink, useRoute, useRouter } from "vue-router";
import { ApiError, allRows, canEditResource, request, session, type Row } from "../api";
import { validateForm } from "../forms";
import { useEditorDraft } from "../editorDraft";
import { newContentBlock, contentBlockPayload, missingMedia, newContentKey, type ContentBlock } from "../content";
import ContentBlocks from "../components/ContentBlocks.vue";
import MarkdownEditor from "../components/MarkdownEditor.vue";
import LearningPreview from "../components/LearningPreview.vue";
import ActionMenu from "../components/ActionMenu.vue";
const route = useRoute(),
  router = useRouter(),
  id = typeof route.params.id === "string" ? route.params.id : "";
const loading = ref(true),
  saving = ref(false),
  uploads = ref(0),
  error = ref(""),
  success = ref(""),
  status = ref("draft");
const previewOpen = ref(false);
const originalScope = ref<string[]>([]);
const linkedTests = ref<Row[]>([]);
const editing = ref(!id);
const loaded = ref(!id);
const editable = computed(() => loaded.value && (!id || canEditResource(originalScope.value)));
const closed = computed(() => status.value === "archived");
const readOnly = computed(() => !editing.value || !editable.value || closed.value);
const pending = computed(() => saving.value || loading.value || !!uploads.value);
type Module = { id?: string; key: string; title: string; description: string; blocks: ContentBlock[] };
const form = reactive<{
  title: string;
  description: string;
  category: string;
  duration: number | null;
  subdivision_ids: string[];
  modules: Module[];
}>({
  title: "",
  description: "",
  category: "mandatory",
  duration: null,
  subdivision_ids:
    session.user?.role === "admin"
      ? [...(session.user.subdivision_ids || [])]
      : [],
  modules: [],
});
const editor = useEditorDraft(
  () => ({ ...form }),
  (value) => Object.assign(form, value),
);
function addModule() {
  form.modules.push({
    key: newContentKey(),
    title: "",
    description: "",
    blocks: [newContentBlock()],
  });
}
function removeModule(index: number) {
  if (confirm("Удалить модуль из курса?")) form.modules.splice(index, 1);
}
async function load() {
  loading.value = true;
  error.value = "";
  try {
    if (id) {
      const [course, exams] = await Promise.all([
        request<Row>(`/admin/courses/${id}`),
        allRows(`/admin/exams?course_id=${id}&status=all`),
      ]);
      linkedTests.value = exams;
      form.title = course.title;
      form.description = course.description || "";
      form.category = course.category;
      form.duration = course.duration ?? null;
      form.subdivision_ids = course.subdivision_ids || [];
      originalScope.value = [...form.subdivision_ids];
      form.modules = (course.modules || []).map((module: Row) => ({
        id: module.id,
        key: module.id,
        title: module.title,
        description: module.description || "",
        blocks: (module.blocks || []).map(newContentBlock),
      }));
      status.value = course.status;
    }
    loaded.value = true;
    editor.loadDraft(editable.value && !closed.value);
    if (editor.restored.value) editing.value = true;
  } catch (cause) {
    error.value = (cause as Error).message;
  } finally {
    loading.value = false;
  }
}
onMounted(load);
async function save() {
  if (readOnly.value || saving.value || loading.value || uploads.value)
    return false;
  error.value = "";
  success.value = "";
  if (!validateForm("#course-form")) return false;
  if (form.modules.some((module) => missingMedia(module.blocks))) {
    error.value = "Загрузите файл в каждом медиаблоке.";
    return false;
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
        ...(id ? { subdivision_ids: form.subdivision_ids } : {}),
        modules: form.modules.map((module, index) => ({
          ...(module.id ? { id: module.id } : {}),
          title: module.title.trim(),
          description: module.description.trim() || null,
          position: index + 1,
          blocks: module.blocks.map((block, index) => contentBlockPayload(block, index)),
        })),
      },
    });
    editor.markSaved();
    if (!id) await router.replace(`/courses/${result.id}`);
    else {
      editing.value = false;
      await load();
      success.value = "Курс сохранён.";
    }
    return true;
  } catch (cause) {
    error.value = (cause as Error).message;
    return false;
  } finally {
    saving.value = false;
  }
}
async function changeState(verb: "archive" | "restore" | "delete") {
  if (!id || !editable.value || saving.value) return;
  if (
    verb !== "restore" &&
    !confirm(
      verb === "delete"
        ? `Удалить курс «${form.title}» без возможности восстановления?`
        : `Архивировать курс «${form.title}»?`,
    )
  )
    return;
  saving.value = true;
  error.value = "";
  try {
    await request(
      `/admin/courses/${id}${verb === "delete" ? "" : `/${verb}`}`,
      { method: verb === "delete" ? "DELETE" : "POST" },
    );
    if (verb === "delete") {
      editor.markSaved();
      await router.replace("/courses");
    } else {
      editing.value = false;
      await load();
      success.value =
        verb === "archive" ? "Курс перемещён в архив." : "Курс восстановлен.";
    }
  } catch (cause) {
    error.value =
      cause instanceof ApiError && cause.status === 409 && verb !== "restore"
        ? verb === "delete"
          ? "Курс связан с назначениями или историей обучения. Удаление заблокировано, чтобы сохранить результаты сотрудников."
          : "Курс используется в активном обучении. Сначала завершите или отмените назначения и незавершённые попытки тестов."
        : (cause as Error).message;
  } finally {
    saving.value = false;
  }
}
async function publish() {
  if (!id || pending.value || !editable.value || status.value !== "draft") return;
  error.value = "";
  saving.value = true;
  try {
    await request(`/admin/courses/${id}/publish`, {
      method: "POST",
    });
    await load();
    success.value = "Курс опубликован.";
  } catch (cause) {
    error.value = (cause as Error).message;
  } finally {
    saving.value = false;
  }
}
async function cancelEdit() {
  if (pending.value) return;
  if (editor.dirty.value && !confirm("Отменить несохранённые изменения?")) return;
  editing.value = false;
  await load();
}
</script>
<template>
  <div class="page-head">
    <div>
      <RouterLink to="/courses" class="link small"
        >← К списку курсов</RouterLink
      >
      <div class="editor-title">
        <h1>{{ id ? form.title || "Курс" : "Новый курс" }}</h1>
        <span v-if="id && loaded" class="badge" :class="{ positive: status === 'published' }">
          {{ status === "published" ? "Опубликован" : closed ? "Архив" : "Черновик" }}
        </span>
      </div>
    </div>
    <div v-if="loaded" class="page-actions">
      <button class="button" type="button" :disabled="pending" @click="previewOpen = true">
        Предпросмотр
      </button>
      <template v-if="editable">
        <button v-if="id && editing" class="button" type="button" :disabled="pending" @click="cancelEdit">
          Отмена
        </button>
        <ActionMenu v-if="id && !editing" label="Действия курса" :disabled="pending">
          <RouterLink
            v-if="status === 'published'"
            :to="`/assignments?new=1&course_id=${id}&content_type=course`"
          >Назначить курс</RouterLink>
          <button v-if="!closed" type="button" @click="changeState('archive')">Архивировать</button>
          <button v-else type="button" @click="changeState('restore')">Восстановить</button>
          <button class="danger-text" type="button" @click="changeState('delete')">Удалить</button>
        </ActionMenu>
        <button
          v-if="!editing && !closed" class="button" :class="{ primary: status !== 'draft' }"
          type="button" :disabled="pending" @click="editing = true"
        >Редактировать</button>
        <button
          v-if="!editing && status === 'draft'" class="button primary"
          type="button" :disabled="pending" @click="publish"
        >Опубликовать</button>
        <button v-if="!readOnly" class="button primary" :disabled="pending" type="submit" form="course-form">
          {{ saving ? "Сохраняем…" : id ? "Сохранить" : "Сохранить черновик" }}
        </button>
      </template>
    </div>
  </div>
  <div v-if="error" class="error-box" role="alert">{{ error }}</div>
  <div v-if="editor.restored.value" class="notice-box" role="status">
    Несохранённые изменения восстановлены после повторного входа.
  </div>
  <div v-if="success" class="notice-box success-box" role="status">
    {{ success }}
  </div>
  <div v-if="loading" class="loading">Загружаем курс…</div>
  <form v-else-if="loaded" id="course-form" novalidate @submit.prevent="save">
    <div v-if="!editable" class="notice-box" role="status">
      Общий материал · только просмотр. Изменения доступны руководителю.
    </div>
    <fieldset class="editor-fieldset" :disabled="saving">
      <section class="panel">
        <h2>Основное</h2>
        <div class="field-grid">
          <div class="field span-2">
            <label for="course-title">Название</label
            ><input
              id="course-title"
              v-model="form.title"
              :disabled="readOnly"
              class="input"
              required
              maxlength="100"
            />
          </div>
          <div class="field span-2">
            <MarkdownEditor
              id="course-description"
              v-model="form.description"
              label="Описание"
              :readonly="readOnly"
              :rows="4"
            />
          </div>
          <div class="field">
            <label for="course-category">Категория</label
            ><select
              id="course-category"
              v-model="form.category"
              :disabled="readOnly"
              required
            >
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
              :disabled="readOnly"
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
      </div>
      <div v-if="!form.modules.length" class="empty">
        Добавьте модуль и хотя бы один блок, чтобы курс можно было опубликовать.
      </div>
      <section
        v-for="(module, mi) in form.modules"
        :key="module.key"
        class="editor-section"
      >
        <div class="editor-section-head">
          <h2>Модуль {{ mi + 1 }}</h2>
          <button
            class="text-button danger-text"
            type="button"
            v-if="!readOnly"
            :disabled="!!uploads"
            @click="removeModule(mi)"
          >
            Удалить модуль
          </button>
        </div>
        <div class="field-grid">
          <div class="field span-2">
            <label :for="`module-${mi}-title`">Название модуля</label
            ><input
              :id="`module-${mi}-title`"
              v-model="module.title"
              :disabled="readOnly"
              class="input"
              required
              maxlength="50"
            />
          </div>
          <div class="field span-2">
            <MarkdownEditor
              :id="`module-${mi}-description`"
              v-model="module.description"
              label="Описание"
              :readonly="readOnly"
              :rows="2"
              compact
            />
          </div>
        </div>
        <ContentBlocks
          :id="`module-${mi}-block`" :blocks="module.blocks" :readonly="readOnly"
          :busy="!!uploads" :subdivision-ids="form.subdivision_ids"
          @busy="uploads += $event ? 1 : -1"
        />
      </section>
      <div class="editor-tail-action">
        <button
          v-if="!readOnly"
          class="button"
          type="button"
          @click="addModule"
        >
          Добавить модуль
        </button>
      </div>
    </fieldset>
  </form>
  <section v-if="id && loaded && !loading && !editing" class="panel course-linked-tests">
    <div class="section-heading">
      <h2>Связанные тесты</h2>
      <RouterLink
        v-if="editable && !closed" class="button small"
        :to="{ path: '/exams/new', query: { course_id: id } }"
      >Добавить тест</RouterLink>
    </div>
    <p v-if="!linkedTests.length" class="muted">У курса пока нет связанных тестов.</p>
    <ul v-else>
      <li v-for="test in linkedTests" :key="test.id">
        <RouterLink class="link" :to="`/exams/${test.id}`">{{ test.title }}</RouterLink>
        <span v-if="!test.is_active" class="muted small"> · Выключен</span>
      </li>
    </ul>
  </section>
  <LearningPreview
    v-if="previewOpen"
    kind="course"
    :value="form"
    :unsaved="editor.dirty.value"
    @close="previewOpen = false"
  />
</template>
