<script setup lang="ts">
import { computed, onMounted, reactive, ref } from "vue";
import { RouterLink, useRoute } from "vue-router";
import { request, type Row } from "../../api";
import { validateForm } from "../../forms";
import { date, status, statusClass } from "../../employee/helpers";
import EmployeeState from "../../employee/EmployeeState.vue";
import MarkdownView from "../../components/MarkdownView.vue";
import AttemptResult from "../../employee/AttemptResult.vue";
const id = String(useRoute().params.id),
  attempt = ref<Row>({}),
  loading = ref(true),
  saving = ref(false),
  error = ref(""),
  formError = ref(""),
  success = ref(""),
  scores = reactive<Record<string, number | null>>({});
const freeQuestions = computed<Row[]>(() =>
  ((attempt.value.questions || []) as Row[]).filter(
    (question) => question.type === "free_text",
  ),
);
function answer(questionId: string) {
  return (attempt.value.answers || []).find(
    (value: Row) => value.question_id === questionId,
  );
}
async function load() {
  loading.value = true;
  error.value = "";
  try {
    attempt.value = await request<Row>(`/admin/learning/attempts/${id}`);
    for (const key of Object.keys(scores)) delete scores[key];
    for (const question of freeQuestions.value)
      scores[question.id] = answer(question.id)?.points_awarded ?? null;
  } catch (cause) {
    error.value = (cause as Error).message;
  } finally {
    loading.value = false;
  }
}
async function grade() {
  if (
    saving.value ||
    attempt.value.status !== "pending_review" ||
    !validateForm("#manual-grade-form")
  )
    return;
  if (
    !confirm(
      "Сохранить оценки и завершить проверку? После сохранения оценки нельзя изменить.",
    )
  )
    return;
  saving.value = true;
  formError.value = "";
  try {
    attempt.value = await request<Row>(`/admin/learning/attempts/${id}/grade`, {
      method: "POST",
      body: {
        scores: freeQuestions.value.map((question) => ({
          question_id: question.id,
          points_awarded: Number(scores[question.id]),
        })),
      },
    });
    success.value =
      "Проверка завершена. Сотруднику доступен итоговый результат.";
  } catch (cause) {
    formError.value = (cause as Error).message;
  } finally {
    saving.value = false;
  }
}
onMounted(load);
</script>
<template>
  <div class="page-head">
    <div>
      <RouterLink to="/reviews" class="link small"
        >← К ответам на проверке</RouterLink
      >
      <h1 style="margin-top: 12px">
        {{ attempt.exam_title || attempt.title || "Проверка попытки" }}
      </h1>
      <p>
        {{ attempt.employee_name || "Ответ сотрудника"
        }}<span v-if="attempt.finished_at">
          · {{ date(attempt.finished_at, true) }}</span
        >
      </p>
    </div>
    <span
      v-if="attempt.status"
      class="badge"
      :class="statusClass(attempt.status)"
      >{{ status(attempt.status) }}</span
    >
  </div>
  <div v-if="success" class="notice-box success-box" role="status">
    {{ success }}
  </div>
  <EmployeeState :loading="loading" :error="error" @retry="load"
    ><AttemptResult
      v-if="attempt.status !== 'pending_review'"
      :attempt="attempt"
      :employee-links="false"
    />
    <form v-else id="manual-grade-form" @submit.prevent="grade">
      <div class="notice-box">
        Оцените каждый свободный ответ. Баллы за вопросы с вариантами уже
        посчитаны; итоговый результат получит сотрудник после сохранения.
      </div>
      <div v-if="formError" class="error-box" role="alert">{{ formError }}</div>
      <section
        v-for="(question, index) in freeQuestions"
        :key="question.id"
        class="editor-section"
      >
        <div class="section-heading">
          <h2>Свободный ответ {{ index + 1 }}</h2>
          <span class="muted small">Максимум: {{ question.points }} балл.</span>
        </div>
        <MarkdownView :source="question.question_text" />
        <div class="learn-response-line">
          <span class="muted small">Ответ сотрудника</span
          ><MarkdownView
            :source="answer(question.id)?.text_answer || 'Ответ не дан'"
          />
        </div>
        <div
          v-if="question.explanation"
          class="notice-box"
          style="margin-top: 16px"
        >
          <span class="muted small">Пояснение к вопросу</span
          ><MarkdownView :source="question.explanation" />
        </div>
        <div class="field" style="max-width: 220px; margin-top: 20px">
          <label :for="`grade-${question.id}`">Баллы за ответ</label
          ><input
            :id="`grade-${question.id}`"
            v-model.number="scores[question.id]"
            class="input"
            type="number"
            min="0"
            :max="question.points"
            step="1"
            required
          />
        </div>
      </section>
      <div class="form-actions">
        <button
          class="button primary"
          :disabled="saving || !freeQuestions.length"
        >
          {{ saving ? "Сохраняем…" : "Сохранить оценки" }}</button
        ><RouterLink to="/reviews" class="button"
          >Вернуться к списку</RouterLink
        >
      </div>
    </form></EmployeeState
  >
</template>
