<script setup lang="ts">
import { computed, onMounted, reactive, ref } from "vue";
import { RouterLink, useRoute, useRouter } from "vue-router";
import { canEditResource, request, allRows, rows, type Row } from "../api";
import ScopeField from "../components/ScopeField.vue";
import MarkdownEditor from "../components/MarkdownEditor.vue";
import LearningPreview from "../components/LearningPreview.vue";
import ActionMenu from "../components/ActionMenu.vue";
import { validateForm } from "../forms";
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
const editable = computed(() => !id || canEditResource(originalScope.value));
type Option = { option_text: string; is_correct: boolean };
type Question = {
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
  subdivision_ids: [],
  questions: [],
});
function addQuestion() {
  form.questions.push({
    type: "single_choice",
    question_text: "",
    explanation: "",
    points: 1,
    options: [
      { option_text: "", is_correct: true },
      { option_text: "", is_correct: false },
    ],
  });
}
function changeType(question: Question) {
  if (question.type === "free_text") question.options = [];
  else if (question.options.length < 2)
    question.options = [
      { option_text: "", is_correct: true },
      { option_text: "", is_correct: false },
    ];
}
async function load() {
  loading.value = true;
  error.value = "";
  try {
    const [courseData, exam] = await Promise.all([
      allRows("/admin/courses"),
      id ? request<Row>(`/admin/exams/${id}`) : Promise.resolve(null),
    ]);
    courses.value = rows(courseData);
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
      form.questions = (exam.questions || []).map((q: Row) => ({
        type: q.type,
        question_text: q.question_text,
        explanation: q.explanation || "",
        points: q.points,
        options: (q.options || []).map((o: Row) => ({
          option_text: o.option_text,
          is_correct: o.is_correct,
        })),
      }));
      active.value = exam.is_active;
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
    type: q.type,
    question_text: q.question_text.trim(),
    explanation: q.explanation.trim() || null,
    position: index + 1,
    points: Number(q.points),
    options:
      q.type === "free_text"
        ? []
        : q.options.map((o, i) => ({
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
        subdivision_ids: form.subdivision_ids,
        title: form.title.trim(),
        description: form.description.trim() || null,
        passing_score_percent: Number(form.passing_score_percent),
        max_attempts: form.max_attempts ? Number(form.max_attempts) : null,
        time_limit_minutes: form.time_limit_minutes
          ? Number(form.time_limit_minutes)
          : null,
        shuffle_questions: form.shuffle_questions,
        shuffle_options: false,
        questions,
      },
    });
    if (!id) await router.replace(`/exams/${result.id}`);
    else {
      success.value = "Тест сохранён.";
      await load();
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
</script>
<template>
  <div class="page-head">
    <div>
      <RouterLink to="/exams" class="link small">← К списку тестов</RouterLink>
      <h1 style="margin-top: 12px">
        {{ id ? "Редактор теста" : "Новый тест" }}
      </h1>
      <p>Вопросы и правила аттестации</p>
    </div>
    <div class="page-actions">
      <button
        class="button"
        type="button"
        :disabled="loading"
        @click="previewOpen = true"
      >
        Предпросмотр</button
      ><ActionMenu v-if="id && editable" label="Действия теста"
        ><button
          type="button"
          :disabled="loading || saving || statusSaving"
          @click="toggleActive"
        >
          {{ active ? "Выключить" : "Включить" }}
        </button></ActionMenu
      >
      <button
        type="button"
        v-if="editable"
        class="button primary"
        :disabled="saving || loading || statusSaving"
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
  <div v-if="loading" class="loading">Загружаем тест…</div>
  <form v-else id="exam-form" @submit.prevent="save">
    <div v-if="!editable" class="notice-box" role="status">
      Общий материал · только просмотр. Изменения доступны руководителю.
    </div>
    <fieldset class="editor-fieldset" :disabled="!editable">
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
            ><select id="exam-course" v-model="form.course_id">
              <option value="">Отдельный тест, без курса</option>
              <option
                v-for="course in courses"
                :key="course.id"
                :value="course.id"
              >
                {{ course.title }}
              </option>
            </select>
          </div>
          <div class="field span-2">
            <MarkdownEditor
              id="exam-description"
              v-model="form.description"
              label="Описание"
              :readonly="!editable"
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
          <div class="field span-2">
            <ScopeField
              v-model="form.subdivision_ids"
              label="Доступ к тесту"
            /><small class="muted"
              >Тест, привязанный к курсу, назначается вместе с ним.</small
            >
          </div>
        </div>
      </section>
      <div class="section-heading" style="margin-top: 27px">
        <h2>
          Вопросы <span class="muted numeric">{{ form.questions.length }}</span>
        </h2>
        <button
          type="button"
          v-if="editable"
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
        :key="qi"
        class="editor-section"
      >
        <div class="editor-section-head">
          <h2>Вопрос {{ qi + 1 }}</h2>
          <button
            type="button"
            class="text-button"
            style="color: var(--negative)"
            v-if="editable"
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
              :readonly="!editable"
              :rows="5"
              required
            />
          </div>
          <div class="field span-2">
            <MarkdownEditor
              :id="`question-${qi}-explanation`"
              v-model="q.explanation"
              label="Пояснение после ответа"
              :readonly="!editable"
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
              v-if="editable"
              @click="q.options.push({ option_text: '', is_correct: false })"
            >
              Добавить вариант
            </button>
          </div>
          <div v-for="(option, oi) in q.options" :key="oi" class="item-row">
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
                :readonly="!editable"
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
              v-if="editable"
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
    @close="previewOpen = false"
  />
</template>
