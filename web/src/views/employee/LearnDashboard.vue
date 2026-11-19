<script setup lang="ts">
import { onMounted, ref } from "vue";
import { RouterLink } from "vue-router";
import { request, session, type Row } from "../../api";
import {
  getPage,
  date,
  notificationPath,
  status,
  statusClass,
  dueLabel,
} from "../../employee/helpers";
import EmployeeState from "../../employee/EmployeeState.vue";
import CourseRow from "../../employee/CourseRow.vue";
const summary = ref<Row>({}),
  notices = ref<Row[]>([]),
  exams = ref<Row[]>([]),
  loading = ref(true),
  error = ref("");
async function load() {
  loading.value = true;
  error.value = "";
  try {
    const [data, notificationData, examData] = await Promise.all([
      request<Row>("/employee/dashboard"),
      getPage("/employee/notifications"),
      getPage("/employee/exams", 1, { status: "available" }),
    ]);
    summary.value = data;
    notices.value = notificationData.items.slice(0, 4);
    exams.value = examData.items.slice(0, 3);
  } catch (cause) {
    error.value = (cause as Error).message;
  } finally {
    loading.value = false;
  }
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
    </div>
    <div class="learn-overview-grid">
      <div>
        <section>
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
          <div v-if="!exams.length" class="empty">
            Доступных тестов пока нет.
          </div>
          <div v-for="exam in exams" :key="exam.id" class="item-row">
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
          <div class="panel-heading">
            <div>
              <h2>Уведомления</h2>
              <p v-if="summary.unread_notifications">
                Непрочитанных: {{ summary.unread_notifications }}
              </p>
            </div>
            <RouterLink to="/learn/notifications" class="link small"
              >Все →</RouterLink
            >
          </div>
          <div v-if="!notices.length" class="empty">
            Новых событий пока нет.
          </div>
          <div v-for="notice in notices" :key="notice.id" class="learn-notice">
            <span
              v-if="!notice.read_at"
              class="learn-unread-dot"
              aria-label="Не прочитано"
            ></span>
            <div class="learn-notice-body">
              <RouterLink :to="notificationPath(notice)" class="row-title">{{
                notice.title
              }}</RouterLink>
              <p>{{ notice.body }}</p>
              <span class="muted small">{{ date(notice.created_at) }}</span>
            </div>
          </div>
        </section>
        <section class="learn-section panel">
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
    </div></EmployeeState
  >
</template>
