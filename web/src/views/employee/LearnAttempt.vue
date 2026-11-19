<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from "vue";
import {
  RouterLink,
  onBeforeRouteLeave,
  useRoute,
  useRouter,
} from "vue-router";
import { ApiError, request, type Row } from "../../api";
import EmployeeState from "../../employee/EmployeeState.vue";
import MarkdownView from "../../components/MarkdownView.vue";
const route = useRoute(),
  router = useRouter(),
  id = String(route.params.id),
  attempt = ref<Row>({}),
  loading = ref(true),
  error = ref(""),
  saveError = ref(""),
  submitError = ref(""),
  saving = ref(false),
  submitting = ref(false),
  checkingExpiry = ref(false),
  questionIndex = ref(0),
  now = ref(Date.now()),
  clockOffset = ref(0),
  revision = ref(0),
  savedRevision = ref(0),
  answers = ref<
    Record<string, { selected_option_ids: string[]; text_answer: string }>
  >({});
let timer: ReturnType<typeof setInterval> | undefined,
  debounce: ReturnType<typeof setTimeout> | undefined,
  inFlight: Promise<boolean> | null = null,
  expiryRequested = false,
  disposed = false;
const questions = computed<Row[]>(() => attempt.value.questions || []),
  question = computed(() => questions.value[questionIndex.value]),
  dirty = computed(() => revision.value !== savedRevision.value),
  deadline = computed(() =>
    attempt.value.deadline_at
      ? new Date(attempt.value.deadline_at).getTime()
      : null,
  ),
  secondsLeft = computed(() =>
    deadline.value == null
      ? null
      : Math.max(
          0,
          Math.ceil((deadline.value - now.value - clockOffset.value) / 1000),
        ),
  ),
  expired = computed(() => secondsLeft.value === 0),
  readonly = computed(
    () =>
      loading.value ||
      attempt.value.status !== "in_progress" ||
      expired.value ||
      submitting.value ||
      checkingExpiry.value,
  ),
  answeredCount = computed(() => questions.value.filter(answered).length);
const timerLabel = computed(() => {
  if (secondsLeft.value == null) return "Без ограничения";
  const seconds = secondsLeft.value,
    hours = Math.floor(seconds / 3600),
    minutes = Math.floor((seconds % 3600) / 60),
    rest = seconds % 60;
  return `${hours ? `${String(hours).padStart(2, "0")}:` : ""}${String(minutes).padStart(2, "0")}:${String(rest).padStart(2, "0")}`;
});
const saveLabel = computed(() =>
  saving.value
    ? "Сохраняем ответы…"
    : dirty.value
      ? "Есть несохранённые ответы"
      : "Все ответы сохранены",
);
function answered(value: Row) {
  const answer = answers.value[value.id];
  return Boolean(
    answer &&
    (value.type === "free_text"
      ? answer.text_answer.trim()
      : answer.selected_option_ids.length),
  );
}
function syncClock(data: Row) {
  const server = Date.parse(data.server_time || "");
  if (Number.isFinite(server)) clockOffset.value = server - Date.now();
  now.value = Date.now();
}
async function accept(data: Row, hydrate = false) {
  attempt.value = data;
  syncClock(data);
  if (data.status !== "in_progress") {
    savedRevision.value = revision.value;
    await router.replace(`/learn/results/${id}`);
    return;
  }
  if (hydrate) {
    const restored: Record<
      string,
      { selected_option_ids: string[]; text_answer: string }
    > = {};
    for (const value of data.answers || [])
      restored[value.question_id] = {
        selected_option_ids: [...(value.selected_option_ids || [])],
        text_answer: value.text_answer || "",
      };
    answers.value = restored;
    revision.value = 0;
    savedRevision.value = 0;
    const first = questions.value.findIndex((value) => !answered(value));
    questionIndex.value = Math.max(0, first);
  }
}
async function load() {
  loading.value = true;
  error.value = "";
  try {
    await accept(await request<Row>(`/employee/attempts/${id}`), true);
  } catch (cause) {
    error.value = (cause as Error).message;
  } finally {
    loading.value = false;
  }
}
function schedule() {
  revision.value++;
  saveError.value = "";
  clearTimeout(debounce);
  debounce = setTimeout(() => {
    void flush();
  }, 600);
}
function selectOption(question: Row, optionId: string, selected: boolean) {
  if (readonly.value) return;
  const current = answers.value[question.id] || {
    selected_option_ids: [],
    text_answer: "",
  };
  answers.value[question.id] = {
    ...current,
    selected_option_ids:
      question.type === "multiple_choice"
        ? selected
          ? [...new Set([...current.selected_option_ids, optionId])]
          : current.selected_option_ids.filter((value) => value !== optionId)
        : [optionId],
  };
  schedule();
}
function textAnswer(question: Row, value: string) {
  if (readonly.value) return;
  answers.value[question.id] = { selected_option_ids: [], text_answer: value };
  schedule();
}
async function saveSnapshot(): Promise<boolean> {
  if (!dirty.value) return true;
  if (attempt.value.status !== "in_progress" || expired.value) return false;
  saving.value = true;
  saveError.value = "";
  const snapshot = revision.value;
  const body = {
    answers: Object.entries(answers.value)
      .filter(
        ([, value]) =>
          value.selected_option_ids.length || value.text_answer.trim(),
      )
      .map(([question_id, value]) => ({
        question_id,
        selected_option_ids: [...value.selected_option_ids],
        text_answer: value.text_answer,
      })),
  };
  try {
    const result = await request<Row>(`/employee/attempts/${id}/answers`, {
      method: "PUT",
      body,
    });
    if (disposed) return true;
    savedRevision.value = snapshot;
    if (result?.status) await accept(result);
    return true;
  } catch (cause) {
    if (cause instanceof ApiError && cause.status === 409) {
      try {
        const current = await request<Row>(`/employee/attempts/${id}`);
        if (current.status !== "in_progress") {
          await accept(current);
          return true;
        }
      } catch {}
    }
    saveError.value = (cause as Error).message;
    return false;
  } finally {
    saving.value = false;
  }
}
async function flush(): Promise<boolean> {
  clearTimeout(debounce);
  if (inFlight) return inFlight;
  const pending = (async () => {
    while (
      dirty.value &&
      !expired.value &&
      !disposed &&
      attempt.value.status === "in_progress"
    ) {
      if (!(await saveSnapshot())) return false;
    }
    return !dirty.value;
  })();
  inFlight = pending;
  const success = await pending;
  if (inFlight === pending) inFlight = null;
  return success;
}

async function resolveExpiry() {
  if (checkingExpiry.value || submitting.value || disposed) return;
  checkingExpiry.value = true;
  submitError.value = "";
  expiryRequested = true;
  clearTimeout(debounce);
  try {
    if (inFlight) await inFlight;
    if (disposed) return;
    await accept(await request<Row>(`/employee/attempts/${id}`));
  } catch (cause) {
    submitError.value = `Не удалось проверить итог после окончания времени. ${(cause as Error).message}`;
  } finally {
    checkingExpiry.value = false;
  }
}
async function submit() {
  if (readonly.value || submitting.value) return;
  if (
    answeredCount.value < questions.value.length &&
    !confirm(
      `Вы ответили на ${answeredCount.value} из ${questions.value.length} вопросов. Завершить тест с оставшимися без ответа вопросами?`,
    )
  )
    return;
  submitError.value = "";
  if (!(await flush())) return;
  if (expired.value) {
    await resolveExpiry();
    return;
  }
  submitting.value = true;
  try {
    await accept(
      await request<Row>(`/employee/attempts/${id}/submit`, { method: "POST" }),
    );
  } catch (cause) {
    submitError.value = (cause as Error).message;
    if (cause instanceof ApiError && cause.status === 409) {
      try {
        await accept(await request<Row>(`/employee/attempts/${id}`));
      } catch {}
    }
  } finally {
    submitting.value = false;
  }
}
function jump(index: number) {
  questionIndex.value = index;
  document.getElementById("attempt-question-heading")?.focus();
}
function beforeUnload(event: BeforeUnloadEvent) {
  if (dirty.value || saving.value) {
    event.preventDefault();
    event.returnValue = "";
  }
}
function visibility() {
  if (document.hidden && dirty.value && !expired.value) void flush();
}
onBeforeRouteLeave(async () => {
  if (attempt.value.status !== "in_progress" || !dirty.value) return true;
  if (expired.value) return true;
  const saved = await flush();
  return (
    saved ||
    confirm(
      "Есть несохранённые ответы. При выходе они могут потеряться. Выйти без сохранения?",
    )
  );
});
onMounted(() => {
  load();
  window.addEventListener("beforeunload", beforeUnload);
  document.addEventListener("visibilitychange", visibility);
  timer = setInterval(() => {
    now.value = Date.now();
    if (
      !loading.value &&
      attempt.value.status === "in_progress" &&
      expired.value &&
      !expiryRequested
    )
      void resolveExpiry();
  }, 1000);
});
onUnmounted(() => {
  disposed = true;
  clearInterval(timer);
  clearTimeout(debounce);
  window.removeEventListener("beforeunload", beforeUnload);
  document.removeEventListener("visibilitychange", visibility);
});
</script>
<template>
  <div class="page-head">
    <div>
      <RouterLink
        :to="`/learn/exams/${attempt.exam_id || ''}`"
        class="link small"
        >← К тесту</RouterLink
      >
      <h1 style="margin-top: 12px">
        {{ attempt.title || "Прохождение теста" }}
      </h1>
      <p v-if="attempt.attempt_number">Попытка {{ attempt.attempt_number }}</p>
    </div>
  </div>
  <EmployeeState :loading="loading" :error="error" @retry="load"
    ><div v-if="submitError" class="error-box" role="alert">
      {{ submitError }}
    </div>
    <div v-if="expired" class="notice-box" role="status">
      <strong>Время вышло.</strong> Ответы больше не изменяются. Проверяем
      сохранённые ответы.
      <div class="form-actions">
        <button
          class="button"
          type="button"
          :disabled="checkingExpiry"
          @click="resolveExpiry"
        >
          {{ checkingExpiry ? "Проверяем результат…" : "Проверить результат" }}
        </button>
      </div>
    </div>
    <div class="learn-exam-layout">
      <section class="learn-content">
        <div v-if="question" class="panel">
          <div class="learn-content-head">
            <h2 id="attempt-question-heading" tabindex="-1">
              Вопрос {{ questionIndex + 1 }} из {{ questions.length }}
            </h2>
            <span class="muted small">{{ question.points }} балл.</span>
          </div>
          <MarkdownView :source="question.question_text" />
          <div v-if="question.type === 'free_text'" class="field learn-section">
            <label :for="`answer-${question.id}`">Ваш ответ</label
            ><textarea
              :id="`answer-${question.id}`"
              :value="answers[question.id]?.text_answer || ''"
              :disabled="readonly"
              rows="7"
              maxlength="10000"
              @input="
                textAnswer(
                  question,
                  ($event.target as HTMLTextAreaElement).value,
                )
              "
            ></textarea
            ><span class="muted small"
              >Свободный ответ проверит руководитель.</span
            >
          </div>
          <div
            v-else
            class="learn-answer-list"
            role="group"
            :aria-label="
              question.type === 'multiple_choice'
                ? 'Выберите все верные варианты'
                : 'Выберите один вариант'
            "
            :aria-disabled="readonly"
          >
            <p class="muted small">
              {{
                question.type === "multiple_choice"
                  ? "Выберите все подходящие варианты."
                  : "Выберите один вариант."
              }}
            </p>
            <label
              v-for="option in question.options || []"
              :key="option.id"
              class="learn-answer"
              ><input
                :type="
                  question.type === 'multiple_choice' ? 'checkbox' : 'radio'
                "
                :name="`attempt-question-${question.id}`"
                :value="option.id"
                :checked="
                  answers[question.id]?.selected_option_ids.includes(
                    option.id,
                  ) || false
                "
                :disabled="readonly"
                @change="
                  selectOption(
                    question,
                    option.id,
                    ($event.target as HTMLInputElement).checked,
                  )
                " /><MarkdownView :source="option.option_text"
            /></label>
          </div>
          <div class="learn-block-actions">
            <button
              class="button"
              type="button"
              :disabled="questionIndex === 0"
              @click="jump(questionIndex - 1)"
            >
              Назад</button
            ><button
              v-if="questionIndex < questions.length - 1"
              class="button primary"
              type="button"
              @click="jump(questionIndex + 1)"
            >
              Следующий вопрос</button
            ><button
              v-else
              class="button primary"
              type="button"
              :disabled="readonly || saving"
              @click="submit"
            >
              {{ submitting ? "Сдаём тест…" : "Завершить тест" }}
            </button>
          </div>
        </div>
        <div v-else class="empty">В попытке нет вопросов.</div>
      </section>
      <aside class="learn-attempt-sidebar">
        <div class="panel">
          <div class="learn-timer">
            <span>{{ secondsLeft == null ? "Лимит времени" : "Осталось" }}</span
            ><strong
              :class="
                secondsLeft != null && secondsLeft <= 60 ? 'danger-text' : ''
              "
              role="timer"
              aria-live="off"
              :aria-label="`Осталось времени ${timerLabel}`"
              >{{ timerLabel }}</strong
            >
          </div>
          <span
            v-if="secondsLeft != null && secondsLeft <= 60 && secondsLeft > 0"
            class="field-error"
            role="status"
            >Осталось меньше минуты.</span
          >
          <div class="learn-question-grid" aria-label="Переход к вопросу">
            <button
              v-for="(item, index) in questions"
              :key="item.id"
              class="learn-question-jump"
              :class="{
                active: questionIndex === index,
                answered: answered(item),
              }"
              type="button"
              :aria-label="`Вопрос ${index + 1}${answered(item) ? ', ответ выбран' : ''}`"
              :aria-current="questionIndex === index ? 'step' : undefined"
              @click="jump(index)"
            >
              {{ index + 1 }}
            </button>
          </div>
          <p class="muted small">
            Ответов: {{ answeredCount }} из {{ questions.length }}
          </p>
          <span class="learn-save-status" aria-live="polite">{{
            saveLabel
          }}</span>
          <div
            v-if="saveError"
            class="error-box"
            role="alert"
            style="margin-top: 12px"
          >
            {{ saveError
            }}<button
              class="link"
              type="button"
              :disabled="saving || expired"
              @click="flush"
            >
              Повторить сохранение
            </button>
          </div>
          <div class="form-actions">
            <button
              class="button primary"
              type="button"
              :disabled="readonly || saving || !questions.length"
              @click="submit"
            >
              {{ submitting ? "Сдаём…" : "Завершить тест" }}
            </button>
          </div>
          <p class="muted small" style="margin-top: 13px">
            После сдачи ответы нельзя изменить.
          </p>
        </div>
      </aside>
    </div></EmployeeState
  >
</template>
