<script setup lang="ts">
import { ref } from "vue";
import { RouterLink, useRoute } from "vue-router";
import { usePreferences } from "../../preferences";
import { usePage } from "../../employee/usePage";
import { status, statusClass, dueLabel, overdue } from "../../employee/helpers";
import EmployeeState from "../../employee/EmployeeState.vue";
import EmployeePagination from "../../employee/EmployeePagination.vue";
const route = useRoute();
const { tab, search, page } = usePreferences("learn-exams", {
  tab: "all",
  search: "",
  page: 1,
});
const { items, total, loading, error, load } = usePage(
  "/employee/exams",
  () => ({
    status: tab.value,
    course_id:
      typeof route.query.course_id === "string" ? route.query.course_id : "",
  }),
  search,
  page,
);
</script>
<template>
  <div class="page-head">
    <div>
      <h1>Мои тесты</h1>
      <p>Самостоятельная аттестация и проверка знаний по курсам</p>
    </div>
    <RouterLink to="/learn/results" class="button">Результаты</RouterLink>
  </div>
  <div v-if="route.query.course_id" class="notice-box">
    Показаны тесты выбранного курса.
    <RouterLink to="/learn/exams" class="link">Все тесты →</RouterLink>
  </div>
  <div class="tabs" role="tablist" aria-label="Тесты по статусу">
    <button
      v-for="item in [
        { id: 'all', label: 'Все' },
        { id: 'available', label: 'Доступные' },
        { id: 'in_progress', label: 'В процессе' },
        { id: 'passed', label: 'Пройденные' },
        { id: 'pending_review', label: 'На проверке' },
      ]"
      :key="item.id"
      class="tab"
      role="tab"
      :class="{ active: tab === item.id }"
      :aria-selected="tab === item.id"
      @click="tab = item.id"
    >
      {{ item.label }}
    </button>
  </div>
  <div class="toolbar">
    <input
      v-model="search"
      class="input"
      style="max-width: 420px"
      type="search"
      placeholder="Найти тест"
      aria-label="Поиск тестов"
    /><span v-if="!loading && !error" class="muted small push"
      >Найдено: {{ total }}</span
    >
  </div>
  <EmployeeState :loading="loading" :error="error" @retry="load()"
    ><div v-if="!items.length" class="empty">
      {{
        search
          ? "Ничего не найдено. Измените запрос."
          : "Тестов в этом разделе пока нет."
      }}
    </div>
    <article v-for="exam in items" :key="exam.id" class="learn-course-row">
      <div class="learn-course-main">
        <div class="learn-row-kinds">
          <span class="muted small">{{
            exam.course_title || "Отдельный тест"
          }}</span
          ><span
            class="badge"
            :class="statusClass(exam.latest_status || 'available')"
            >{{ status(exam.latest_status || "available") }}</span
          >
        </div>
        <RouterLink :to="`/learn/exams/${exam.id}`" class="learn-row-title">{{
          exam.title
        }}</RouterLink>
        <p class="learn-row-description">
          {{ exam.question_count }} вопросов<span
            v-if="exam.time_limit_minutes"
          >
            · {{ exam.time_limit_minutes }} мин</span
          >
          · проходной балл {{ exam.passing_score_percent }}%
        </p>
        <span
          class="small"
          :class="
            overdue(exam.due_at) && exam.latest_status !== 'passed'
              ? 'danger-text'
              : 'muted'
          "
          >{{ dueLabel(exam.due_at) }}</span
        >
        <div
          v-if="exam.locked_reason && !exam.active_attempt_id"
          class="row-subtitle"
        >
          {{ exam.locked_reason }}
        </div>
      </div>
      <RouterLink
        :to="`/learn/exams/${exam.id}`"
        class="button"
        :class="exam.active_attempt_id || exam.can_start ? 'primary' : ''"
        >{{ exam.active_attempt_id ? "Продолжить" : "Открыть" }}</RouterLink
      >
    </article>
    <EmployeePagination :page="page" :total="total" @change="load"
  /></EmployeeState>
</template>
