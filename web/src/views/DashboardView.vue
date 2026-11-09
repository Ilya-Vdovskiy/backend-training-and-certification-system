<script setup lang="ts">
import { computed, onMounted, ref } from "vue";
import { RouterLink } from "vue-router";
import { request, rows, session, type Row } from "../api";
const loading = ref(true),
  error = ref(""),
  summary = ref<Row>({}),
  daily = ref<Row[]>([]),
  assignments = ref<Row[]>([]);
const recent = computed(() => daily.value.slice(-10));
const chartMax = computed(() =>
  Math.max(
    1,
    ...recent.value.map(
      (day) =>
        Number(day.courses_completed || 0) + Number(day.exams_passed || 0),
    ),
  ),
);
const metrics = computed(() => [
  {
    label: "Сотрудников",
    value: summary.value.employees ?? 0,
    foot:
      session.user?.role === "admin"
        ? "в ваших подразделениях"
        : "в организации",
  },
  {
    label: "Назначено обучений",
    value: summary.value.assigned_trainings ?? 0,
    foot: "курсов и тестов сотрудникам",
  },
  {
    label: "Завершено",
    value: summary.value.completed_trainings ?? 0,
    foot: "курсов сотрудниками",
  },
  {
    label: "Просрочено",
    value: summary.value.overdue_trainings ?? 0,
    foot: "требуют внимания",
    alert: Number(summary.value.overdue_trainings || 0) > 0,
  },
]);
async function load() {
  loading.value = true;
  error.value = "";
  try {
    const [analytics, assignmentData] = await Promise.all([
      request<{ summary: Row; daily_activity: Row[] }>("/admin/analytics"),
      request<Row[]>("/admin/assignments?limit=5&offset=0"),
    ]);
    summary.value = analytics.summary;
    daily.value = analytics.daily_activity || [];
    assignments.value = rows(assignmentData);
  } catch (cause) {
    error.value = (cause as Error).message;
  } finally {
    loading.value = false;
  }
}
onMounted(load);
function status(value: string) {
  return (
    (
      {
        assigned: "Назначено",
        active: "Назначено",
        in_progress: "В процессе",
        completed: "Завершено",
        overdue: "Просрочено",
        cancelled: "Отменено",
      } as Record<string, string>
    )[value] || value
  );
}
function date(value: string) {
  return value
    ? new Intl.DateTimeFormat("ru-RU", {
        day: "numeric",
        month: "short",
      }).format(new Date(value))
    : "—";
}
</script>
<template>
  <div class="page-head">
    <div>
      <h1>Обзор обучения</h1>
      <p>
        {{
          session.user?.role === "admin"
            ? "Подготовка сотрудников ваших подразделений"
            : "Подготовка команды во всей организации"
        }}
      </p>
    </div>
    <div class="page-actions">
      <RouterLink to="/assignments?new=1" class="button primary"
        >Назначить обучение</RouterLink
      >
    </div>
  </div>
  <div v-if="error" class="error-box" role="alert">
    {{ error }} <button class="link" @click="load">Повторить</button>
  </div>
  <div v-if="loading" class="loading">Загружаем данные…</div>
  <template v-else-if="!error">
    <div class="kpi-strip">
      <div v-for="metric in metrics" :key="metric.label" class="kpi">
        <span class="kpi-label">{{ metric.label }}</span>
        <div
          class="kpi-value"
          :style="metric.alert ? { color: 'var(--negative)' } : {}"
        >
          {{ metric.value }}
        </div>
        <span class="kpi-foot">{{ metric.foot }}</span>
      </div>
    </div>
    <div class="two-column" style="margin-top: 24px">
      <section class="panel">
        <div class="panel-heading">
          <div>
            <h2>Активность за 10 дней</h2>
            <p>Завершённые курсы и успешно сданные тесты</p>
          </div>
          <RouterLink to="/analytics" class="link small"
            >Вся аналитика →</RouterLink
          >
        </div>
        <div v-if="recent.length" class="bar-list" style="padding-top: 12px">
          <div v-for="day in recent" :key="day.date" class="bar-row">
            <span>{{ date(day.date) }}</span>
            <div class="bar-track">
              <div
                class="bar-fill"
                :style="{
                  width: `${((Number(day.courses_completed || 0) + Number(day.exams_passed || 0)) / chartMax) * 100}%`,
                }"
              ></div>
            </div>
            <span class="bar-value">{{
              Number(day.courses_completed || 0) + Number(day.exams_passed || 0)
            }}</span>
          </div>
        </div>
        <div v-else class="empty">Данных об активности пока нет.</div>
      </section>
      <aside>
        <div class="section-heading">
          <h2>Последние назначения</h2>
          <RouterLink to="/assignments" class="link small">Все →</RouterLink>
        </div>
        <div class="panel" style="padding-top: 6px; padding-bottom: 6px">
          <div v-if="assignments.length">
            <div v-for="item in assignments" :key="item.id" class="item-row">
              <div class="item-row-main">
                <div class="item-row-title truncate">
                  {{
                    item.course_title ||
                    item.exam_title ||
                    item.course_id ||
                    item.exam_id
                  }}
                </div>
                <div class="item-row-sub">
                  {{
                    item.target_type === "organization"
                      ? "Вся организация"
                      : item.target_type === "subdivision"
                        ? "Подразделение"
                        : "Сотрудник"
                  }}
                  · {{ date(item.assigned_at) }}
                </div>
              </div>
              <span
                class="badge"
                :class="
                  item.status === 'assigned' ||
                  item.status === 'active' ||
                  item.status === 'completed'
                    ? 'positive'
                    : item.status === 'overdue'
                      ? 'negative'
                      : ''
                "
                >{{ status(item.status) }}</span
              >
            </div>
          </div>
          <div v-else class="empty" style="border: 0; padding: 25px 0">
            Назначений пока нет.
          </div>
        </div>
        <div class="section-heading" style="margin-top: 25px">
          <h2>Каталог</h2>
        </div>
        <div class="panel">
          <div class="item-row">
            <span>Опубликованных курсов</span
            ><strong class="numeric">{{
              summary.published_courses ?? 0
            }}</strong>
          </div>
          <div class="item-row">
            <span>Активных тестов</span
            ><strong class="numeric">{{ summary.active_exams ?? 0 }}</strong>
          </div>
          <div class="item-row">
            <span>Средний прогресс</span
            ><strong class="numeric"
              >{{ summary.average_progress_percent ?? 0 }}%</strong
            >
          </div>
          <div class="item-row">
            <span>Успешная сдача тестов</span
            ><strong class="numeric"
              >{{ summary.exam_pass_rate_percent ?? 0 }}%</strong
            >
          </div>
        </div>
      </aside>
    </div>
  </template>
</template>
