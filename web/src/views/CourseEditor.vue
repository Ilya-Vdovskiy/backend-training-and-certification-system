<script setup lang="ts">
import { computed, onMounted, reactive, ref } from "vue";
import { RouterLink, useRoute, useRouter } from "vue-router";
import { ApiError, canEditResource, request, session, type Row } from "../api";
import { validateForm } from "../forms";
import { newContentBlock, blockContent, type ContentBlock } from "../content";
import ContentEditor from "../components/ContentEditor.vue";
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
const editable = computed(() => !id || canEditResource(originalScope.value));
const readOnly = computed(() => !editable.value || status.value !== "draft");
const courseVersion = ref<Row>({}),
  versions = ref<Row[]>([]),
  versionNotes = ref("");
async function cloneCourse(independent: boolean) {
  if (saving.value) return;
  saving.value = true;
  error.value = "";
  try {
    const result = await request<Row>(
      `/admin/courses/${id}/${independent ? "copy" : "revision"}`,
      { method: "POST", body: { notes: versionNotes.value } },
    );
    await router.push(`/courses/${result.id}`);
  } catch (cause) {
    error.value = (cause as Error).message;
  } finally {
    saving.value = false;
  }
}
type Module = { title: string; description: string; blocks: ContentBlock[] };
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
function addModule() {
  form.modules.push({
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
      const course = await request<Row>(`/admin/courses/${id}`);
      form.title = course.title;
      form.description = course.description || "";
      form.category = course.category;
      form.duration = course.duration ?? null;
      form.subdivision_ids = course.subdivision_ids || [];
      originalScope.value = [...form.subdivision_ids];
      form.modules = (course.modules || []).map((module: Row) => ({
        title: module.title,
        description: module.description || "",
        blocks: (module.blocks || []).map(newContentBlock),
      }));
      status.value = course.status;
      courseVersion.value = course;
      versionNotes.value = course.version_notes || "";
      versions.value = (
        await request<{ items: Row[] }>(`/admin/courses/${id}/versions`)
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
  if (readOnly.value || saving.value || loading.value || uploads.value)
    return false;
  error.value = "";
  success.value = "";
  if (!validateForm("#course-form")) return false;
  for (const module of form.modules)
    for (const block of module.blocks)
      if (
        ["image", "video", "file"].includes(block.type) &&
        !block.media_asset_id
      ) {
        error.value = "Загрузите файл в каждом медиаблоке.";
        return false;
      }
  saving.value = true;
  try {
    const result = await request<Row>(`/admin/courses${id ? `/${id}` : ""}`, {
      method: id ? "PUT" : "POST",
      body: {
        title: form.title.trim(),
        version_notes: versionNotes.value,
        description: form.description.trim() || null,
        category: form.category,
        duration: form.duration ? Number(form.duration) : null,
        ...(id ? { subdivision_ids: form.subdivision_ids } : {}),
        modules: form.modules.map((module, index) => ({
          title: module.title.trim(),
          description: module.description.trim() || null,
          position: index + 1,
          blocks: module.blocks.map((block, bi) => ({
            type: block.type,
            position: bi + 1,
            content: blockContent(block),
            media_asset_id: ["image", "video", "file"].includes(block.type)
              ? block.media_asset_id
              : null,
          })),
        })),
      },
    });
    if (!id) await router.replace(`/courses/${result.id}`);
    else {
      success.value = "Курс сохранён.";
      await load();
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
    if (verb === "delete") await router.replace("/courses");
    else {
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
  if (!id || !(await save())) return;
  error.value = "";
  saving.value = true;
  try {
    await request(`/admin/courses/${id}/publish`, {
      method: "POST",
      body: { notes: versionNotes.value },
    });
    await load();
    status.value = "published";
    success.value = "Курс опубликован.";
  } catch (cause) {
    error.value = (cause as Error).message;
  } finally {
    saving.value = false;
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
            : "Сохраните черновик, затем опубликуйте курс"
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
      ><button
        class="button"
        type="button"
        :disabled="loading || !!uploads"
        @click="previewOpen = true"
      >
        Предпросмотр</button
      ><ActionMenu v-if="editable && id" label="Действия курса"
        ><button
          v-if="status !== 'draft'"
          type="button"
          :disabled="saving"
          @click="cloneCourse(false)"
        >
          Создать новую версию</button
        ><button type="button" :disabled="saving" @click="cloneCourse(true)">
          Копировать как новый курс</button
        ><RouterLink
          v-if="status === 'published'"
          :to="`/assignments?new=1&course_id=${id}&content_type=course`"
          >Назначить эту версию</RouterLink
        ><button
          v-if="status === 'draft'"
          type="button"
          :disabled="saving || loading || !!uploads"
          @click="publish"
        >
          Опубликовать</button
        ><button
          v-if="status !== 'archived'"
          type="button"
          :disabled="saving || loading"
          @click="changeState('archive')"
        >
          Архивировать</button
        ><button
          v-else
          type="button"
          :disabled="saving || loading"
          @click="changeState('restore')"
        >
          Восстановить</button
        ><button
          class="danger-text"
          type="button"
          :disabled="saving || loading"
          @click="changeState('delete')"
        >
          Удалить
        </button></ActionMenu
      >
      <button
        v-if="editable && status === 'draft'"
        class="button primary"
        :disabled="saving || loading || !!uploads"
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
    <h2>Версия {{ courseVersion.version || 1 }}</h2>
    <p class="muted">
      {{
        courseVersion.published_at
          ? `Опубликована ${new Date(courseVersion.published_at).toLocaleString("ru-RU")}`
          : "Черновик новой версии"
      }}. Назначения и результаты других версий сохраняются.
    </p>
    <p v-if="courseVersion.published_by_name" class="small muted">
      Автор публикации: {{ courseVersion.published_by_name }}
    </p>
    <div v-if="!readOnly" class="field">
      <label for="course-version-notes">Что изменилось в версии</label
      ><textarea
        id="course-version-notes"
        v-model="versionNotes"
        class="input"
        maxlength="4000"
        rows="2"
      />
    </div>
    <p v-else-if="courseVersion.version_notes">
      {{ courseVersion.version_notes }}
    </p>
    <details>
      <summary>История версий · {{ versions.length }}</summary>
      <div v-for="version in versions" :key="version.id" class="toolbar">
        <RouterLink :to="`/courses/${version.id}`" class="link"
          >Версия {{ version.version }} · {{ version.title }}</RouterLink
        ><span class="muted small">{{
          version.status === "published"
            ? "Опубликована"
            : version.status === "archived"
              ? "Архив"
              : "Черновик"
        }}</span
        ><span class="muted small">{{ version.version_notes }}</span>
      </div>
    </details>
  </section>
  <div v-if="loading" class="loading">Загружаем курс…</div>
  <form v-else id="course-form" @submit.prevent="save">
    <div v-if="!editable" class="notice-box" role="status">
      Общий материал · только просмотр. Изменения доступны руководителю.
    </div>
    <div class="editor-fieldset">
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
        :key="mi"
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
          <div class="field">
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
          <div class="field">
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
        <div class="section-heading" style="margin-top: 20px">
          <h3>Блоки</h3>
        </div>
        <div v-for="(block, bi) in module.blocks" :key="bi" class="nested-card">
          <div class="editor-section-head">
            <strong>Блок {{ bi + 1 }}</strong
            ><button
              class="text-button danger-text"
              type="button"
              v-if="!readOnly"
              :disabled="!!uploads"
              @click="module.blocks.splice(bi, 1)"
            >
              Удалить
            </button>
          </div>
          <ContentEditor
            :block="block"
            :readonly="readOnly"
            :id="`block-${mi}-${bi}`"
            :subdivision-ids="form.subdivision_ids"
            @busy="uploads += $event ? 1 : -1"
          />
        </div>
        <div class="editor-tail-action">
          <button
            class="button small"
            type="button"
            v-if="!readOnly"
            @click="module.blocks.push(newContentBlock())"
          >
            Добавить блок
          </button>
        </div>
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
    </div>
  </form>
  <LearningPreview
    v-if="previewOpen"
    kind="course"
    :value="form"
    @close="previewOpen = false"
  />
</template>
