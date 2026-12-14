<script setup lang="ts">
import { computed, onMounted, reactive, ref } from "vue";
import { RouterLink, useRoute, useRouter } from "vue-router";
import { ApiError, canEditResource, request, allRows, type Row } from "../api";
import ScopeField from "../components/ScopeField.vue";
import MarkdownEditor from "../components/MarkdownEditor.vue";
import LearningPreview from "../components/LearningPreview.vue";
import ActionMenu from "../components/ActionMenu.vue";
import { validateForm } from "../forms";
import { useEditorDraft } from "../editorDraft";
import { newContentKey } from "../content";
const route = useRoute(),
  router = useRouter(),
  id = typeof route.params.id === "string" ? route.params.id : "";
const loading = ref(true),
  saving = ref(false),
  statusSaving = ref(false),
  error = ref(""),
  success = ref(""),
  courses = ref<Row[]>([]),
  active = ref(false);
const previewOpen = ref(false);
const originalScope = ref<string[]>([]);
const linkedCourse = ref<Row | null>(null);
const loaded = ref(!id);
const editing = ref(!id);
const editable = computed(() => loaded.value && (!id || canEditResource(originalScope.value)));
const readOnly = computed(() => !editing.value || !editable.value);
const pending = computed(() => loading.value || saving.value || statusSaving.value);
type Option = { id?: string; key: string; option_text: string; is_correct: boolean };
type Question = {
  id?: string;
  key: string;
  type: string;
  question_text: string;
  explanation: string;
  points: number;
  options: Option[];
};
const form = reactive<{
  course_id: string;
  title: string;
  description: string;
  passing_score_percent: number;
  max_attempts: number | null;
  time_limit_minutes: number | null;
  shuffle_questions: boolean;
  shuffle_options: boolean;
  subdivision_ids: string[];
  questions: Question[];
}>({
  course_id: "",
  title: "",
  description: "",
  passing_score_percent: 80,
  max_attempts: 3,
  time_limit_minutes: 20,
  shuffle_questions: true,
  shuffle_options: false,
  subdivision_ids: [],
  questions: [],
});
const editor = useEditorDraft(
  () => ({ ...form }),
  (value) => Object.assign(form, value),
);
function newOption(isCorrect = false): Option {
  return { key: newContentKey(), option_text: "", is_correct: isCorrect };
}
function addQuestion() {
  form.questions.push({
    key: newContentKey(),
    type: "single_choice",
    question_text: "",
    explanation: "",
    points: 1,
    options: [newOption(true), newOption()],
  });
}
function changeType(question: Question) {
  if (question.type === "free_text") question.options = [];
  else if (question.options.length < 2)
    question.options = [newOption(true), newOption()];
}
async function load() {
  loading.value = true;
  error.value = "";
  try {
    const exam = id ? await request<Row>(`/admin/exams/${id}`) : null;
    if (exam) {
      form.course_id = exam.course_id || "";
      form.subdivision_ids = exam.subdivision_ids || [];
      originalScope.value = [...form.subdivision_ids];
      form.title = exam.title;
      form.description = exam.description || "";
      form.passing_score_percent = exam.passing_score_percent;
      form.max_attempts = exam.max_attempts;
      form.time_limit_minutes = exam.time_limit_minutes;
      form.shuffle_questions = exam.shuffle_questions;
      form.shuffle_options = exam.shuffle_options;
      form.questions = (exam.questions || []).map((q: Row) => ({
        id: q.id,
        key: q.id,
        type: q.type,
        question_text: q.question_text,
        explanation: q.explanation || "",
        points: q.points,
        options: (q.options || []).map((o: Row) => ({
          id: o.id,
          key: o.id,
          option_text: o.option_text,
          is_correct: o.is_correct,
        })),
      }));
      active.value = exam.is_active;
      if (exam.course_id) {
        try {
          linkedCourse.value = await request<Row>(`/admin/courses/${exam.course_id}`);
        } catch (cause) {
          if (!(cause instanceof ApiError) || ![403, 404].includes(cause.status))
            throw cause;
        }
      }
    } else {
      courses.value = (await allRows("/admin/courses?status=all")).filter(
        (course) => course.status !== "archived" && canEditResource(course.subdivision_ids),
      );
      if (typeof route.query.course_id === "string" && courses.value.some(
        (course) => course.id === route.query.course_id,
      ))
        form.course_id = route.query.course_id;
    }
    loaded.value = true;
    editor.loadDraft(editable.value);
    if (editor.restored.value) editing.value = true;
  } catch (cause) {
    error.value = (cause as Error).message;
  } finally {
    loading.value = false;
  }
}
onMounted(load);
async function save() {
  if (readOnly.value || pending.value) return;
  error.value = "";
  success.value = "";
  if (!validateForm("#exam-form")) return;
  if (!form.questions.length) {
    error.value = "Добавьте хотя бы один вопрос.";
    return;
  }
  for (const [index, q] of form.questions.entries()) {
    const correct = q.options.filter((o) => o.is_correct).length;
    if (q.type === "single_choice" && correct !== 1) {
      error.value = `В вопросе ${index + 1} должен быть ровно один правильный ответ.`;
      return;
    }
    if (q.type === "multiple_choice" && correct < 1) {
      error.value = `В вопросе ${index + 1} укажите правильный ответ.`;
      return;
    }
    if (q.type !== "free_text" && q.options.length < 2) {
      error.value = `В вопросе ${index + 1} нужны два варианта ответа.`;
      return;
    }
  }
  const questions = form.questions.map((q, index) => ({
    ...(q.id ? { id: q.id } : {}),
    type: q.type,
    question_text: q.question_text.trim(),
    explanation: q.explanation.trim() || null,
    position: index + 1,
    points: Number(q.points),
    options:
      q.type === "free_text"
        ? []
        : q.options.map((o, i) => ({
            ...(o.id ? { id: o.id } : {}),
            option_text: o.option_text.trim(),
            position: i + 1,
            is_correct: o.is_correct,
          })),
  }));
  saving.value = true;
  try {
    const result = await request<Row>(`/admin/exams${id ? `/${id}` : ""}`, {
      method: id ? "PUT" : "POST",
      body: {
        course_id: form.course_id || null,
        ...(form.course_id ? {} : { subdivision_ids: form.subdivision_ids }),
        title: form.title.trim(),
        description: form.description.trim() || null,
        passing_score_percent: Number(form.passing_score_percent),
        max_attempts: form.max_attempts ? Number(form.max_attempts) : null,
        time_limit_minutes: form.time_limit_minutes
          ? Number(form.time_limit_minutes)
          : null,
        shuffle_questions: form.shuffle_questions,
        shuffle_options: form.shuffle_options,
        questions,
      },
    });
    editor.markSaved();
    if (!id) await router.replace(`/exams/${result.id}`);
    else {
      editing.value = false;
      await load();
      success.value = "Тест сохранён.";
    }
  } catch (cause) {
    error.value = (cause as Error).message;
  } finally {
    saving.value = false;
  }
}
async function toggleActive() {
  if (!editable.value || loading.value || saving.value || statusSaving.value)
    return;
  const nextActive = !active.value;
  statusSaving.value = true;
  error.value = "";
  try {
    await request(`/admin/exams/${id}/${nextActive ? "activate" : "archive"}`, {
      method: "POST",
    });
    active.value = nextActive;
    success.value = active.value ? "Тест включён." : "Тест выключен.";
  } catch (cause) {
    error.value = (cause as Error).message;
  } finally {
    statusSaving.value = false;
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
      <RouterLink to="/exams" class="link small">← К списку тестов</RouterLink>
      <div class="editor-title">
        <h1>{{ id ? form.title || "Тест" : "Новый тест" }}</h1>
        <span v-if="id && loaded" class="badge" :class="active ? 'positive' : 'warning'">
          {{ active ? "Активен" : "Выключен" }}
        </span>
      </div>
    </div>
    <div v-if="loaded" class="page-actions">
      <button class="button" type="button" :disabled="pending" @click="previewOpen = true">
        Предпросмотр
      </button>
      <template v-if="editable">
        <ActionMenu v-if="id && !editing" label="Действия теста" :disabled="pending">
          <button type="button" @click="toggleActive">{{ active ? "Выключить" : "Включить" }}</button>
        </ActionMenu>
        <button v-if="!editing" class="button primary" type="button" :disabled="pending" @click="editing = true">
          Редактировать
        </button>
        <template v-else>
          <button v-if="id" class="button" type="button" :disabled="pending" @click="cancelEdit">Отмена</button>
          <button class="button primary" type="submit" form="exam-form" :disabled="pending">
            {{ saving ? "Сохраняем…" : "Сохранить" }}
          </button>
        </template>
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
  <div v-if="loading" class="loading">Загружаем тест…</div>
  <form v-else-if="loaded" id="exam-form" novalidate @submit.prevent="save">
    <div v-if="!editable" class="notice-box" role="status">
      Общий материал · только просмотр. Изменения доступны руководителю.
    </div>
    <fieldset class="editor-fieldset" :disabled="readOnly || saving">
      <section class="panel">
        <h2>Параметры теста</h2>
        <div class="field-grid">
          <div class="field">
            <label for="exam-title">Название</label
            ><input
              id="exam-title"
              v-model="form.title"
              class="input"
              maxlength="50"
              required
            />
          </div>
          <div class="field">
            <label for="exam-course">Курс</label
            ><select v-if="!id" id="exam-course" v-model="form.course_id">
              <option value="">Отдельный тест, без курса</option>
              <option
                v-for="course in courses"
                :key="course.id"
                :value="course.id"
              >
                {{ course.title }}
              </option>
            </select>
            <RouterLink v-else-if="linkedCourse" id="exam-course" class="link" :to="`/courses/${form.course_id}`">
              {{ linkedCourse.title }}
            </RouterLink>
            <p v-else id="exam-course">{{ form.course_id ? "Связанный курс" : "Отдельный тест, без курса" }}</p>
          </div>
          <div class="field span-2">
            <MarkdownEditor
              id="exam-description"
              v-model="form.description"
              label="Описание"
              :readonly="readOnly"
              :rows="4"
            />
          </div>
          <div class="field">
            <label for="passing-score">Проходной балл, %</label
            ><input
              id="passing-score"
              v-model.number="form.passing_score_percent"
              class="input"
              type="number"
              min="1"
              max="100"
              required
            />
          </div>
          <div class="field">
            <label for="max-attempts">Максимум попыток</label
            ><input
              id="max-attempts"
              v-model.number="form.max_attempts"
              class="input"
              type="number"
              min="1"
              placeholder="Без ограничения"
            />
          </div>
          <div class="field">
            <label for="time-limit">Время, мин</label
            ><input
              id="time-limit"
              v-model.number="form.time_limit_minutes"
              class="input"
              type="number"
              min="1"
              placeholder="Без ограничения"
            />
          </div>
          <div class="field" style="justify-content: center">
            <label class="inline-check"
              ><input
                v-model="form.shuffle_questions"
                type="checkbox"
              />Перемешивать вопросы</label
            >
          </div>
          <div v-if="!form.course_id" class="field span-2">
            <ScopeField
              v-model="form.subdivision_ids"
              label="Доступ к тесту"
            />
          </div>
        </div>
      </section>
      <div class="section-heading" style="margin-top: 27px">
        <h2>
          Вопросы <span class="muted numeric">{{ form.questions.length }}</span>
        </h2>
        <button
          type="button"
          v-if="!readOnly"
          class="button"
          @click="addQuestion"
        >
          Добавить вопрос
        </button>
      </div>
      <div v-if="!form.questions.length" class="empty">
        Добавьте первый вопрос, чтобы сохранить тест.
      </div>
      <section
        v-for="(q, qi) in form.questions"
        :key="q.key"
        class="editor-section"
      >
        <div class="editor-section-head">
          <h2>Вопрос {{ qi + 1 }}</h2>
          <button
            type="button"
            class="text-button"
            style="color: var(--negative)"
            v-if="!readOnly"
            @click="form.questions.splice(qi, 1)"
          >
            Удалить
          </button>
        </div>
        <div class="field-grid">
          <div class="field">
            <label :for="`question-${qi}-type`">Тип ответа</label
            ><select
              :id="`question-${qi}-type`"
              v-model="q.type"
              required
              @change="changeType(q)"
            >
              <option value="single_choice">Один вариант</option>
              <option value="multiple_choice">Несколько вариантов</option>
              <option value="free_text">Свободный ответ</option>
            </select>
          </div>
          <div class="field">
            <label :for="`question-${qi}-points`">Баллы</label
            ><input
              :id="`question-${qi}-points`"
              v-model.number="q.points"
              required
              class="input"
              type="number"
              min="1"
            />
          </div>
          <div class="field span-2">
            <MarkdownEditor
              :id="`question-${qi}-text`"
              v-model="q.question_text"
              label="Текст вопроса"
              :readonly="readOnly"
              :rows="5"
              required
            />
          </div>
          <div class="field span-2">
            <MarkdownEditor
              :id="`question-${qi}-explanation`"
              v-model="q.explanation"
              label="Пояснение после ответа"
              :readonly="readOnly"
              :rows="3"
              compact
            />
          </div>
        </div>
        <div v-if="q.type !== 'free_text'" style="margin-top: 18px">
          <div class="section-heading">
            <h3>Варианты ответа <span class="required-mark">*</span></h3>
            <button
              type="button"
              class="button small"
              v-if="!readOnly"
              @click="q.options.push(newOption())"
            >
              Добавить вариант
            </button>
          </div>
          <div v-for="(option, oi) in q.options" :key="option.key" class="item-row">
            <label
              class="inline-check"
              :title="
                q.type === 'single_choice'
                  ? 'Правильный ответ'
                  : 'Верный вариант'
              "
              ><input
                :type="q.type === 'single_choice' ? 'radio' : 'checkbox'"
                :name="`correct-${qi}`"
                :aria-label="`Вариант ${oi + 1} — верный ответ`"
                :checked="option.is_correct"
                @change="
                  q.type === 'single_choice'
                    ? q.options.forEach(
                        (o, index) => (o.is_correct = index === oi),
                      )
                    : (option.is_correct = !option.is_correct)
                "
            /></label>
            <div class="exam-option-editor">
              <MarkdownEditor
                :id="`question-${qi}-option-${oi}`"
                v-model="option.option_text"
                :label="`Вариант ${oi + 1}`"
                :readonly="readOnly"
                :rows="2"
                required
                compact
              />
            </div>
            <button
              type="button"
              class="text-button"
              style="color: var(--negative)"
              :aria-label="`Удалить вариант ${oi + 1}`"
              v-if="!readOnly"
              @click="q.options.splice(oi, 1)"
            >
              Удалить
            </button>
          </div>
        </div>
      </section>
    </fieldset>
  </form>
  <LearningPreview
    v-if="previewOpen"
    kind="exam"
    :value="form"
    :unsaved="editor.dirty.value"
    @close="previewOpen = false"
  />
</template>
