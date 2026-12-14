<script setup lang="ts">
import { onMounted, ref } from "vue";
import { RouterLink } from "vue-router";
import { request, session, type Row } from "../../api";
import {
  getPage,
  dueLabel,
} from "../../employee/helpers";
import EmployeeState from "../../employee/EmployeeState.vue";
import CourseRow from "../../employee/CourseRow.vue";
const summary = ref<Row>({}),
  exams = ref<Row[]>([]),
  loading = ref(true),
  error = ref(""),
  examsError = ref("");
async function load() {
  loading.value = true;
  error.value = "";
  examsError.value = "";
  const [data, examData] = await Promise.allSettled([
    request<Row>("/employee/dashboard"),
    getPage("/employee/exams", 1, { status: "available" }),
  ]);
  if (data.status === "fulfilled") summary.value = data.value;
  else error.value = (data.reason as Error).message;
  if (examData.status === "fulfilled") exams.value = examData.value.items.slice(0, 3);
  else examsError.value = (examData.reason as Error).message;
  loading.value = false;
}
onMounted(load);
</script>
<template>
  <div class="page-head">
    <div>
      <h1>Моё обучение</h1>
      <p>
        {{
          session.user?.first_name
            ? `${session.user.first_name}, здесь ваше обучение и результаты`
            : "Курсы, тесты и материалы вашей команды"
        }}
      </p>
    </div>
    <RouterLink to="/learn/courses" class="button primary"
      >Мои курсы</RouterLink
    >
  </div>
  <EmployeeState :loading="loading" :error="error" @retry="load"
    ><div class="learn-summary">
      <div class="learn-summary-item">
        <span>Назначено курсов</span>
        <div class="learn-summary-value">
          {{ summary.assigned_courses || 0 }}
        </div>
        <span>{{ summary.in_progress_courses || 0 }} в процессе</span>
      </div>
      <div class="learn-summary-item">
        <span>Завершено курсов</span>
        <div class="learn-summary-value">
          {{ summary.completed_courses || 0 }}
        </div>
        <span>Из назначенных вам</span>
      </div>
      <div class="learn-summary-item">
        <span>Пройдено тестов</span>
        <div class="learn-summary-value">{{ summary.passed_exams || 0 }}</div>
        <span>Из {{ summary.assigned_exams || 0 }} назначенных</span>
      </div>
    </div>
    <div v-if="summary.overdue_trainings" class="notice-box" role="status">
      <strong
        >Есть просроченные задания: {{ summary.overdue_trainings }}.</strong
      >
      Откройте курсы и тесты, чтобы проверить сроки.
    </div></EmployeeState>
    <div v-if="!loading" class="learn-overview-grid">
      <div>
        <section v-if="!error">
          <div class="section-heading"><h2>Продолжить обучение</h2></div>
          <CourseRow
            v-if="summary.continue_course"
            :course="summary.continue_course"
          />
          <div v-else class="empty">
            {{
              summary.assigned_courses
                ? "Выберите курс в своём списке."
                : "Руководитель пока не назначил вам курсы."
            }}
          </div>
        </section>
        <section class="learn-section">
          <div class="section-heading">
            <h2>Доступные тесты</h2>
            <RouterLink to="/learn/exams" class="link small"
              >Все тесты →</RouterLink
            >
          </div>
          <div v-if="examsError" class="error-box" role="alert">
            Не удалось загрузить тесты. {{ examsError }}
            <button type="button" class="link" @click="load">Повторить</button>
          </div>
          <div v-else-if="!exams.length" class="empty">
            Доступных тестов пока нет.
          </div>
          <div v-for="exam in examsError ? [] : exams" :key="exam.id" class="item-row">
            <div class="item-row-main">
              <RouterLink :to="`/learn/exams/${exam.id}`" class="row-title">{{
                exam.title
              }}</RouterLink>
              <div class="row-subtitle">{{ dueLabel(exam.due_at) }}</div>
            </div>
            <RouterLink :to="`/learn/exams/${exam.id}`" class="button small"
              >Открыть</RouterLink
            >
          </div>
        </section>
      </div>
      <aside>
        <section class="panel">
          <h2>Ваши результаты</h2>
          <div class="item-row">
            <span>Средний балл</span
            ><strong class="numeric">{{
              summary.average_score == null
                ? "—"
                : `${Math.round(summary.average_score)}%`
            }}</strong>
          </div>
          <RouterLink to="/learn/results" class="link small"
            >История тестов →</RouterLink
          >
        </section>
      </aside>
    </div>
</template>
