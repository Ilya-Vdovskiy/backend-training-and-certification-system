<script setup lang="ts">
import { usePreferences } from "../../preferences";
import { RouterLink } from "vue-router";
import { usePage } from "../../employee/usePage";
import { date, status, statusClass } from "../../employee/helpers";
import EmployeeState from "../../employee/EmployeeState.vue";
import EmployeePagination from "../../employee/EmployeePagination.vue";
const { search, page } = usePreferences("learn-results", {
  search: "",
  page: 1,
});
const { items, total, loading, error, load } = usePage(
  "/employee/results",
  () => ({}),
  search,
  page,
);
</script>
<template>
  <div class="page-head">
    <div>
      <h1>Результаты</h1>
      <p>Ваши попытки, оценки и ответы на проверке</p>
    </div>
    <RouterLink to="/learn/exams" class="button">Мои тесты</RouterLink>
  </div>
  <div class="toolbar">
    <input
      v-model="search"
      class="input"
      type="search"
      style="max-width: 420px"
      placeholder="Найти результат по тесту"
      aria-label="Поиск результатов"
    />
  </div>
  <EmployeeState :loading="loading" :error="error" @retry="load()"
    ><div v-if="!items.length" class="empty">Завершённых попыток пока нет.</div>
    <div v-else class="table-wrap">
      <table class="data-table">
        <thead>
          <tr>
            <th>Тест</th>
            <th>Попытка / дата</th>
            <th>Результат</th>
            <th>Статус</th>
            <th class="align-right">Действие</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="attempt in items" :key="attempt.id">
            <td class="row-title">
              {{ attempt.title || attempt.exam_title }}
              <div v-if="attempt.course_version" class="row-subtitle">
                {{ attempt.course_title }} · версия {{ attempt.course_version }}
              </div>
            </td>
            <td>
              Попытка {{ attempt.attempt_number }}
              <div class="row-subtitle">
                {{ date(attempt.finished_at || attempt.started_at, true) }}
              </div>
            </td>
            <td class="numeric">
              {{
                ["passed", "failed"].includes(attempt.status) &&
                attempt.score_percent != null
                  ? `${Math.round(attempt.score_percent)}%`
                  : "—"
              }}
            </td>
            <td>
              <span class="badge" :class="statusClass(attempt.status)">{{
                status(attempt.status)
              }}</span>
            </td>
            <td class="align-right">
              <RouterLink
                :to="
                  attempt.status === 'in_progress'
                    ? `/learn/attempts/${attempt.id}`
                    : `/learn/results/${attempt.id}`
                "
                class="link small"
                >{{
                  attempt.status === "in_progress" ? "Продолжить" : "Открыть"
                }}</RouterLink
              >
            </td>
          </tr>
        </tbody>
      </table>
    </div>
    <EmployeePagination :page="page" :total="total" @change="load"
  /></EmployeeState>
</template>
