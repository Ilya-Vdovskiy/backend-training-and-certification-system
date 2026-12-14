<script setup lang="ts">
import { computed, onMounted, reactive, ref, watch } from "vue";
import { useRoute } from "vue-router";
import ReportFilters from "../components/ReportFilters.vue";
import { request, query, type Row, type List } from "../api";
import { usePreferences } from "../preferences";
import { richTextSummary } from "../richText";
import { workforceDate, workforceLabel } from "../workforce";
const route = useRoute();
const loading = ref(true),
  resultsLoading = ref(false),
  error = ref(""),
  resultsError = ref(""),
  analytics = ref<{ summary: Row; daily_activity: Row[]; bottlenecks?: Row[]; weak_questions?: Row[] }>({
    summary: {},
    daily_activity: [],
  }),
  results = ref<Row[]>([]),
  total = ref(0);
const { offset, tab, ...savedFilters } = usePreferences("analytics", {
  offset: 0,
  tab: "activity",
  user_id: "",
  subdivision_id: "",
  course_id: "",
  from: "",
  to: "",
});
const filters = reactive(savedFilters);
const bottlenecks = computed(() => analytics.value.bottlenecks || []);
const weakQuestions = computed(() => analytics.value.weak_questions || []);
watch(() => route.query.tab, (value) => {
  if (value === "details") tab.value = "details";
}, { immediate: true });
const maxValue = computed(() =>
  Math.max(
    1,
    ...analytics.value.daily_activity.map(
      (d) => Number(d.courses_completed || 0) + Number(d.exams_passed || 0),
    ),
  ),
);
const recent = computed(() => analytics.value.daily_activity.slice(-14));
async function load() {
  loading.value = true;
  error.value = "";
  try {
    analytics.value = await request("/admin/analytics");
  } catch (cause) {
    error.value = (cause as Error).message;
  } finally {
    loading.value = false;
  }
}
async function loadResults() {
  resultsError.value = "";
  if ((filters.from && !filters.to) || (!filters.from && filters.to)) {
    resultsError.value = "Укажите обе даты периода.";
    return;
  }
  resultsLoading.value = true;
  error.value = "";
  try {
    const data = await request<List>(
      `/admin/analytics/results${query({ ...filters, limit: 50, offset: offset.value })}`,
    );
    results.value = data.items || [];
    total.value = data.total || 0;
  } catch (cause) {
    resultsError.value = (cause as Error).message;
  } finally {
    resultsLoading.value = false;
  }
}
function openResults() {
  tab.value = "results";
  if (!results.value.length) loadResults();
}
function apply() {
  offset.value = 0;
  loadResults();
}
function changePage(dir: number) {
  offset.value = Math.max(0, offset.value + dir * 50);
  loadResults();
}
function date(value: string) {
  return value
    ? new Intl.DateTimeFormat("ru-RU", {
        day: "numeric",
        month: "short",
      }).format(new Date(value))
    : "—";
}
onMounted(() => {
  load();
  if (tab.value === "results") loadResults();
});
</script>
<template>
  <div class="page-head">
    <div>
      <h1>Аналитика</h1>
      <p>Прохождение обучения и результаты аттестации</p>
    </div>
  </div>
  <div class="tabs" role="tablist">
    <button
      class="tab"
      :class="{ active: tab === 'activity' }"
      @click="tab = 'activity'"
    >
      Активность</button
    ><button
      class="tab"
      :class="{ active: tab === 'results' }"
      @click="openResults"
    >
      Результаты тестов
    </button><button
      class="tab"
      :class="{ active: tab === 'details' }"
      @click="tab = 'details'"
    >
      Этапы и вопросы
    </button>
  </div>
  <div v-if="error && tab !== 'results'" class="error-box" role="alert" style="margin-top: 20px">
    {{ error }} <button class="link" @click="load">Повторить</button>
  </div>
  <div v-if="loading && tab !== 'results'" class="loading">
    Загружаем аналитику…
  </div>
  <template v-else-if="tab === 'activity' && !error"
    ><div class="kpi-strip" style="margin-top: 24px">
      <div class="kpi">
        <span class="kpi-label">Средний прогресс</span>
        <div class="kpi-value">
          {{ analytics.summary.average_progress_percent ?? 0 }}%
        </div>
        <span class="kpi-foot">по назначенным курсам</span>
      </div>
      <div class="kpi">
        <span class="kpi-label">Успешная сдача</span>
        <div class="kpi-value">
          {{ analytics.summary.exam_pass_rate_percent ?? 0 }}%
        </div>
        <span class="kpi-foot">завершённых попыток</span>
      </div>
      <div class="kpi">
        <span class="kpi-label">Охвачено сотрудников</span>
        <div class="kpi-value">
          {{ analytics.summary.assigned_employees ?? 0 }}
        </div>
        <span class="kpi-foot">с назначением</span>
      </div>
      <div class="kpi">
        <span class="kpi-label">Активных назначений</span>
        <div class="kpi-value">
          {{ analytics.summary.active_assignments ?? 0 }}
        </div>
        <span class="kpi-foot">сейчас</span>
      </div>
    </div>
    <div class="two-column" style="margin-top: 24px">
      <section class="panel">
        <div class="panel-heading">
          <div>
            <h2>Динамика за 14 дней</h2>
            <p>Завершённые курсы и успешные тесты по дням</p>
          </div>
        </div>
        <div v-if="recent.length" class="bar-list" style="margin-top: 20px">
          <div v-for="day in recent" :key="day.date" class="bar-row">
            <span>{{ date(day.date) }}</span>
            <div class="bar-track">
              <div
                class="bar-fill"
                :style="{
                  width: `${((Number(day.courses_completed || 0) + Number(day.exams_passed || 0)) / maxValue) * 100}%`,
                }"
              ></div>
            </div>
            <span class="bar-value">{{
              Number(day.courses_completed || 0) + Number(day.exams_passed || 0)
            }}</span>
          </div>
        </div>
        <div v-else class="empty">Активности пока нет.</div>
      </section>
      <aside class="panel">
        <h2>Состояние обучения</h2>
        <div class="item-row">
          <span>Назначено обучений</span
          ><strong class="numeric">{{
            analytics.summary.assigned_trainings ?? 0
          }}</strong>
        </div>
        <div class="item-row">
          <span>Завершено</span
          ><strong class="numeric" style="color: var(--positive)">{{
            analytics.summary.completed_trainings ?? 0
          }}</strong>
        </div>
        <div class="item-row">
          <span>Просрочено</span
          ><strong class="numeric" style="color: var(--negative)">{{
            analytics.summary.overdue_trainings ?? 0
          }}</strong>
        </div>
        <div class="item-row">
          <span>Курсов опубликовано</span
          ><strong class="numeric">{{
            analytics.summary.published_courses ?? 0
          }}</strong>
        </div>
        <div class="item-row">
          <span>Тестов активно</span
          ><strong class="numeric">{{
            analytics.summary.active_exams ?? 0
          }}</strong>
        </div>
      </aside>
    </div></template
  ><template v-else-if="tab === 'results'"
    ><ReportFilters
      :model-value="filters"
      @update:model-value="Object.assign(filters, $event)"
      @apply="apply"
    />
    <div v-if="resultsError" class="error-box" role="alert">{{ resultsError }}</div>
    <div v-if="resultsLoading" class="loading">Загружаем результаты…</div>
    <div v-else-if="!results.length" class="empty">
      Результатов по этим условиям пока нет.
    </div>
    <div v-else class="table-wrap">
      <table class="data-table">
        <thead>
          <tr>
            <th>Сотрудник</th>
            <th>Курс / тест</th>
            <th>Попытка</th>
            <th>Баллы</th>
            <th>Статус</th>
            <th>Дата</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="item in results" :key="item.attempt_id">
            <td class="row-title">{{ item.employee_name }}</td>
            <td>
              {{ item.course_title }}
              <div class="row-subtitle">{{ item.exam_title }}</div>
            </td>
            <td>{{ item.attempt_number }}</td>
            <td>
              {{ item.score_percent === null ? "—" : `${item.score_percent}%` }}
            </td>
            <td>
              <span
                class="badge"
                :class="
                  item.status === 'passed'
                    ? 'positive'
                    : item.status === 'failed'
                      ? 'negative'
                      : ''
                "
                >{{
                  item.status === "passed"
                    ? "Сдан"
                    : item.status === "failed"
                      ? "Не сдан"
                      : item.status
                }}</span
              >
            </td>
            <td>{{ date(item.finished_at || item.started_at) }}</td>
          </tr>
        </tbody>
      </table>
    </div>
    <div v-if="total > 50" class="pagination">
      <span>{{ offset + 1 }}–{{ offset + results.length }} из {{ total }}</span
      ><button class="button small" :disabled="!offset" @click="changePage(-1)">
        Назад</button
      ><button
        class="button small"
        :disabled="offset + 50 >= total"
        @click="changePage(1)"
      >
        Далее
      </button>
    </div></template>
  <div v-else-if="tab === 'details' && !error" class="stack analytics-details">
    <section class="panel">
      <div class="panel-heading">
        <h2>Задержки в программах</h2>
        <RouterLink class="link" to="/programs">Открыть программы</RouterLink>
      </div>
      <div v-if="!bottlenecks.length" class="empty">Просроченных или заблокированных этапов нет.</div>
      <div v-else class="table-wrap">
        <table class="data-table">
          <thead><tr><th>Сотрудник</th><th>Программа и этап</th><th>Срок</th><th>Состояние</th></tr></thead>
          <tbody>
            <tr v-for="row in bottlenecks" :key="row.step_id">
              <td class="row-title">{{ row.employee_name }}</td>
              <td>{{ row.program_title }}<div class="row-subtitle">{{ row.step_title }}</div></td>
              <td>{{ workforceDate(row.due_at) }}</td>
              <td>{{ row.status === 'blocked' ? workforceLabel(row.status) : 'Просрочено' }}</td>
            </tr>
          </tbody>
        </table>
      </div>
    </section>
    <section class="panel">
      <div class="panel-heading"><h2>Вопросы с частыми ошибками</h2></div>
      <div v-if="!weakQuestions.length" class="empty">Ошибочных ответов пока нет.</div>
      <div v-else class="table-wrap">
        <table class="data-table">
          <thead><tr><th>Тест и вопрос</th><th class="align-right">Ошибки</th><th class="align-right">Доля ошибок</th></tr></thead>
          <tbody>
            <tr v-for="row in weakQuestions" :key="`${row.question_id}:${row.question_text}`">
              <td>
                <RouterLink class="link" :to="`/exams/${row.exam_id}`">{{ row.exam_title }}</RouterLink>
                <div class="row-subtitle">{{ richTextSummary(row.question_text || '') }}</div>
              </td>
              <td class="align-right numeric">{{ row.incorrect_answers }} из {{ row.answers }}</td>
              <td class="align-right numeric">{{ row.error_percent }}%</td>
            </tr>
          </tbody>
        </table>
      </div>
    </section>
  </div>
</template>

<style scoped>
.analytics-details { margin-top: 24px; }
</style>
