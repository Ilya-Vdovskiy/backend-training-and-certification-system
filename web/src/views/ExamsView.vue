<script setup lang="ts">
import { onMounted, ref, watch } from "vue";
import { RouterLink } from "vue-router";
import {
  canEditResource,
  request,
  rows,
  allRows,
  query,
  type Row,
  type List,
} from "../api";
import ActionMenu from "../components/ActionMenu.vue";
import { usePreferences } from "../preferences";
const items = ref<Row[]>([]),
  courses = ref<Row[]>([]),
  loading = ref(true),
  error = ref("");
const {
  course: filter,
  status,
  offset,
} = usePreferences("exams", { course: "", status: "all", offset: 0 });
const size = 50;
async function load() {
  loading.value = true;
  error.value = "";
  try {
    const [exams, courseData] = await Promise.all([
      request<List>(
        `/admin/exams${query({ limit: size, offset: offset.value, course_id: filter.value, status: status.value })}`,
      ),
      allRows("/admin/courses?status=all"),
    ]);
    items.value = rows(exams);
    courses.value = rows(courseData);
  } catch (cause) {
    error.value = (cause as Error).message;
  } finally {
    loading.value = false;
  }
}
const courseName = (id: string) =>
  !id
    ? "Отдельный тест"
    : courses.value.find((item) => item.id === id)?.title || "—";
async function action(item: Row, verb: "activate" | "archive") {
  if (verb === "archive" && !confirm(`Выключить тест «${item.title}»?`)) return;
  try {
    await request(`/admin/exams/${item.id}/${verb}`, { method: "POST" });
    await load();
  } catch (cause) {
    error.value = (cause as Error).message;
  }
}
onMounted(load);
watch([filter, status], () => {
  offset.value = 0;
  load();
});
function changePage(direction: number) {
  offset.value = Math.max(0, offset.value + direction * size);
  load();
}
</script>
<template>
  <div class="page-head">
    <div>
      <h1>Тесты</h1>
      <p>Самостоятельная аттестация и тесты по курсам</p>
    </div>
    <RouterLink to="/exams/new" class="button primary">Новый тест</RouterLink>
  </div>
  <div class="toolbar">
    <select
      v-model="filter"
      style="max-width: 300px"
      aria-label="Фильтр по курсу"
    >
      <option value="">Все курсы</option>
      <option v-for="course in courses" :key="course.id" :value="course.id">
        {{ course.title }}
      </option>
    </select>
    <select
      v-model="status"
      aria-label="Состояние тестов"
      style="max-width: 220px"
    >
      <option value="all">Все тесты</option>
      <option value="active">Активные</option>
      <option value="archived">Неактивные / архив</option>
    </select>
  </div>
  <div v-if="error" class="error-box" role="alert">
    {{ error }} <button class="link" @click="load">Повторить</button>
  </div>
  <div v-if="loading" class="loading">Загружаем тесты…</div>
  <div v-else-if="!error && !items.length" class="empty">Тестов пока нет.</div>
  <div v-else-if="!error" class="table-wrap">
    <table class="data-table">
      <thead>
        <tr>
          <th>Тест</th>
          <th>Курс</th>
          <th>Порог</th>
          <th>Состояние</th>
          <th class="align-right">Действия</th>
        </tr>
      </thead>
      <tbody>
        <tr v-for="item in items" :key="item.id">
          <td>
            <RouterLink :to="`/exams/${item.id}`" class="row-title">{{
              item.title
            }}</RouterLink>
            <div class="row-subtitle">
              {{
                canEditResource(item.subdivision_ids)
                  ? "Проверка знаний"
                  : "Общий материал · только просмотр"
              }}
            </div>
          </td>
          <td>{{ courseName(item.course_id) }}</td>
          <td class="numeric">{{ item.passing_score_percent }}%</td>
          <td>
            <span
              class="badge"
              :class="item.is_active ? 'positive' : 'warning'"
              >{{ item.is_active ? "Активен" : "Выключен" }}</span
            >
          </td>
          <td class="align-right">
            <ActionMenu :label="`Действия: ${item.title}`">
              <RouterLink :to="`/exams/${item.id}`" class="link small"
                >Открыть</RouterLink
              ><button
                v-if="canEditResource(item.subdivision_ids) && !item.is_active"
                class="link small"
                @click="action(item, 'activate')"
              >
                Включить</button
              ><button
                v-else-if="canEditResource(item.subdivision_ids)"
                class="link small"
                style="color: var(--negative)"
                @click="action(item, 'archive')"
              >
                Выключить
              </button>
            </ActionMenu>
          </td>
        </tr>
      </tbody>
    </table>
  </div>
  <div
    v-if="!loading && !error && (offset || items.length === size)"
    class="pagination"
  >
    <span>{{ offset + 1 }}–{{ offset + items.length }}</span
    ><button class="button small" :disabled="!offset" @click="changePage(-1)">
      Назад</button
    ><button
      class="button small"
      :disabled="items.length < size"
      @click="changePage(1)"
    >
      Далее
    </button>
  </div>
</template>
