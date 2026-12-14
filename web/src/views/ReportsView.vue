<script setup lang="ts">
import { onMounted, reactive, ref } from "vue";
import ReportFilters from "../components/ReportFilters.vue";
import { request, downloadReport, query, type Row, type List } from "../api";
import { usePreferences } from "../preferences";
const { offset, ...savedFilters } = usePreferences("reports", {
  offset: 0,
  user_id: "",
  subdivision_id: "",
  course_id: "",
  from: "",
  to: "",
});
const filters = reactive(savedFilters);
const items = ref<Row[]>([]),
  total = ref(0),
  loading = ref(true),
  exporting = ref(false),
  error = ref("");
async function load() {
  if ((filters.from && !filters.to) || (!filters.from && filters.to)) {
    error.value = "Укажите обе даты периода.";
    return;
  }
  loading.value = true;
  error.value = "";
  try {
    const data = await request<List>(
      `/admin/reports${query({ ...filters, limit: 50, offset: offset.value })}`,
    );
    items.value = data.items || [];
    total.value = data.total || 0;
  } catch (cause) {
    error.value = (cause as Error).message;
  } finally {
    loading.value = false;
  }
}
function apply() {
  offset.value = 0;
  load();
}
function changePage(dir: number) {
  offset.value = Math.max(0, offset.value + dir * 50);
  load();
}
async function exportCSV() {
  if ((filters.from && !filters.to) || (!filters.from && filters.to)) {
    error.value = "Укажите обе даты периода.";
    return;
  }
  exporting.value = true;
  error.value = "";
  try {
    await downloadReport(filters);
  } catch (cause) {
    error.value = (cause as Error).message;
  } finally {
    exporting.value = false;
  }
}
function date(value: string) {
  return value
    ? new Intl.DateTimeFormat("ru-RU", {
        day: "numeric",
        month: "short",
        year: "numeric",
      }).format(new Date(value))
    : "—";
}
onMounted(load);
</script>
<template>
  <div class="page-head">
    <div>
      <h1>Отчёты</h1>
      <p>Прогресс сотрудников по назначенным курсам</p>
    </div>
    <button class="button" :disabled="exporting" @click="exportCSV">
      {{ exporting ? "Готовим CSV…" : "Скачать CSV" }}
    </button>
  </div>
  <ReportFilters
    :model-value="filters"
    @update:model-value="Object.assign(filters, $event)"
    @apply="apply"
  />
  <div v-if="error" class="error-box" role="alert">
    {{ error }} <button class="link" @click="load">Повторить</button>
  </div>
  <div v-if="loading" class="loading">Загружаем отчёт…</div>
  <div v-else-if="!error && !items.length" class="empty">
    За выбранный период назначений нет.
  </div>
  <div v-else-if="!error" class="table-wrap">
    <table class="data-table">
      <thead>
        <tr>
          <th>Сотрудник</th>
          <th>Курс</th>
          <th>Назначен / срок</th>
          <th>Прогресс</th>
          <th>Тест</th>
        </tr>
      </thead>
      <tbody>
        <tr v-for="item in items" :key="`${item.user_id}-${item.course_id}`">
          <td class="row-title">{{ item.employee_name }}</td>
          <td>{{ item.course_title }}</td>
          <td>
            {{ date(item.assigned_at) }}
            <div class="row-subtitle">Срок: {{ date(item.due_at) }}</div>
          </td>
          <td>
            <span class="numeric">{{ item.progress_percent }}%</span>
            <div class="row-subtitle">
              {{
                item.progress_status === "completed"
                  ? "Завершён"
                  : item.progress_status === "overdue"
                    ? "Просрочен"
                    : "В работе"
              }}
            </div>
          </td>
          <td>
            {{
              item.exam_score_percent === null
                ? "—"
                : `${item.exam_score_percent}%`
            }}
            <div class="row-subtitle">
              {{ item.exam_status || "Нет результата" }}
            </div>
          </td>
        </tr>
      </tbody>
    </table>
  </div>
  <div v-if="!loading && total > 50" class="pagination">
    <span>{{ offset + 1 }}–{{ offset + items.length }} из {{ total }}</span
    ><button class="button small" :disabled="!offset" @click="changePage(-1)">
      Назад</button
    ><button
      class="button small"
      :disabled="offset + 50 >= total"
      @click="changePage(1)"
    >
      Далее
    </button>
  </div>
</template>
