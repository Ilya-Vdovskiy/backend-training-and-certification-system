<script setup lang="ts">
import { onMounted, ref } from "vue";
import { RouterLink, useRoute, useRouter } from "vue-router";
import { request, type Row } from "../../api";
import { dueLabel, status, statusClass } from "../../employee/helpers";
import EmployeeState from "../../employee/EmployeeState.vue";
import MarkdownView from "../../components/MarkdownView.vue";
const id = String(useRoute().params.id),
  router = useRouter(),
  exam = ref<Row>({}),
  loading = ref(true),
  starting = ref(false),
  error = ref(""),
  startError = ref("");
async function load() {
  loading.value = true;
  error.value = "";
  try {
    exam.value = await request<Row>(`/employee/exams/${id}`);
  } catch (cause) {
    error.value = (cause as Error).message;
  } finally {
    loading.value = false;
  }
}
async function start() {
  if (starting.value) return;
  starting.value = true;
  startError.value = "";
  try {
    const attempt = await request<Row>(`/employee/exams/${id}/attempts`, {
      method: "POST",
    });
    await router.push(
      attempt.status === "in_progress"
        ? `/learn/attempts/${attempt.id}`
        : `/learn/results/${attempt.id}`,
    );
  } catch (cause) {
    startError.value = (cause as Error).message;
    await load();
  } finally {
    starting.value = false;
  }
}
onMounted(load);
</script>
<template>
  <div class="page-head">
    <div>
      <RouterLink to="/learn/exams" class="link small">← Мои тесты</RouterLink>
      <h1 style="margin-top: 12px">{{ exam.title || "Тест" }}</h1>
      <p>
        {{ exam.course_title || "Самостоятельная аттестация" }} ·
        {{ dueLabel(exam.due_at) }}
      </p>
    </div>
    <span
      v-if="!loading && !error"
      class="badge"
      :class="statusClass(exam.latest_status || 'available')"
      >{{ status(exam.latest_status || "available") }}</span
    >
  </div>
  <EmployeeState :loading="loading" :error="error" @retry="load"
    ><MarkdownView v-if="exam.description" :source="exam.description" />
    <section class="panel learn-section">
      <h2>Перед началом</h2>
      <dl class="learn-rule-list">
        <div>
          <dt>Вопросов</dt>
          <dd>{{ exam.question_count || 0 }}</dd>
        </div>
        <div>
          <dt>Время</dt>
          <dd>
            {{
              exam.time_limit_minutes
                ? `${exam.time_limit_minutes} мин`
                : "Без ограничения"
            }}
          </dd>
        </div>
        <div>
          <dt>Проходной балл</dt>
          <dd>{{ exam.passing_score_percent }}%</dd>
        </div>
        <div>
          <dt>Использовано попыток</dt>
          <dd>{{ exam.attempts_used || 0 }}</dd>
        </div>
        <div>
          <dt>Осталось попыток</dt>
          <dd>
            {{
              exam.remaining_attempts == null
                ? "Без ограничения"
                : exam.remaining_attempts
            }}
          </dd>
        </div>
        <div>
          <dt>Лучший результат</dt>
          <dd>
            {{
              exam.best_score == null ? "—" : `${Math.round(exam.best_score)}%`
            }}
          </dd>
        </div>
      </dl>
      <p>
        Ответы сохраняются во время прохождения. После сдачи изменить их нельзя.
      </p>
      <p v-if="exam.time_limit_minutes" class="muted">
        Отсчёт начинается после нажатия «Начать тест» и продолжается при
        закрытии страницы. Когда время закончится, будут проверены сохранённые
        ответы.
      </p>
      <p class="muted">
        Свободные ответы проверяет руководитель; до проверки результат будет
        иметь статус «На проверке».
      </p>
      <div
        v-if="exam.locked_reason && !exam.active_attempt_id"
        class="notice-box"
        role="status"
      >
        {{ exam.locked_reason }}
        <div v-if="exam.program_enrollment_id" style="margin-top: 10px">
          <RouterLink class="link" :to="{ path: '/learn/programs', query: {
            id: exam.program_enrollment_id, step: exam.program_step_id,
          } }">Открыть этап программы →</RouterLink>
        </div>
        <div v-else-if="exam.course_id" style="margin-top: 10px">
          <RouterLink :to="`/learn/courses/${exam.course_id}`" class="link"
            >Открыть курс →</RouterLink
          >
        </div>
      </div>
      <div v-if="startError" class="error-box" role="alert">
        {{ startError }}
      </div>
      <div class="form-actions">
        <button
          v-if="exam.active_attempt_id || exam.can_start"
          class="button primary"
          type="button"
          :disabled="starting"
          @click="start"
        >
          {{
            starting
              ? "Открываем…"
              : exam.active_attempt_id
                ? "Продолжить попытку"
                : "Начать тест"
          }}</button
        ><RouterLink to="/learn/results" class="button"
          >История результатов</RouterLink
        >
      </div>
    </section></EmployeeState
  >
</template>
