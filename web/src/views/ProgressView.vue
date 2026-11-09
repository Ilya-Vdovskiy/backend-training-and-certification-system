<script setup lang="ts">
import { onMounted, ref } from "vue";
import { RouterLink, useRoute } from "vue-router";
import { request, type Row } from "../api";
const route = useRoute(),
  id = String(route.params.id);
const user = ref<Row>({}),
  progress = ref<Row>({}),
  loading = ref(true),
  error = ref(""),
  offset = ref(0);
async function load() {
  loading.value = true;
  error.value = "";
  try {
    const [u, p] = await Promise.all([
      request<Row>(`/admin/users/${id}`),
      request<Row>(
        `/admin/users/${id}/progress?limit=50&offset=${offset.value}`,
      ),
    ]);
    user.value = u;
    progress.value = p;
  } catch (cause) {
    error.value = (cause as Error).message;
  } finally {
    loading.value = false;
  }
}
function changePage(dir: number) {
  offset.value = Math.max(0, offset.value + dir * 50);
  load();
}
onMounted(load);
</script>
<template>
  <div class="page-head">
    <div>
      <RouterLink to="/people" class="link small">← К сотрудникам</RouterLink>
      <h1 style="margin-top: 12px">
        {{ user.last_name || "Прогресс" }} {{ user.first_name || "" }}
      </h1>
      <p>{{ user.position || "Обучение и результаты аттестации" }}</p>
    </div>
  </div>
  <div v-if="error" class="error-box" role="alert">
    {{ error }} <button class="link" @click="load">Повторить</button>
  </div>
  <div v-if="loading" class="loading">Загружаем прогресс…</div>
  <template v-else-if="!error"
    ><div class="section-heading"><h2>Курсы</h2></div>
    <div v-if="!progress.courses?.length" class="empty">
      Назначенных курсов пока нет.
    </div>
    <div v-else class="table-wrap">
      <table class="data-table">
        <thead>
          <tr>
            <th>Курс</th>
            <th>Прогресс</th>
            <th>Статус</th>
            <th>Последний тест</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="course in progress.courses" :key="course.course_id">
            <td class="row-title">{{ course.title }}</td>
            <td class="numeric">{{ course.progress_percent }}%</td>
            <td>
              {{
                course.progress_status === "completed"
                  ? "Завершён"
                  : course.progress_status === "overdue"
                    ? "Просрочен"
                    : "В работе"
              }}
            </td>
            <td>
              {{
                course.latest_exam_result?.score_percent == null
                  ? "—"
                  : `${course.latest_exam_result.score_percent}%`
              }}
            </td>
          </tr>
        </tbody>
      </table>
    </div>
    <div v-if="offset || progress.courses?.length === 50" class="pagination">
      <button class="button small" :disabled="!offset" @click="changePage(-1)">
        Назад</button
      ><button
        class="button small"
        :disabled="progress.courses?.length < 50"
        @click="changePage(1)"
      >
        Далее
      </button>
    </div>
    <div class="section-heading" style="margin-top: 30px">
      <h2>Последние попытки тестов</h2>
    </div>
    <div v-if="!progress.recent_exam_results?.length" class="empty">
      Попыток тестов пока нет.
    </div>
    <div v-else class="table-wrap">
      <table class="data-table">
        <thead>
          <tr>
            <th>Тест</th>
            <th>Курс</th>
            <th>Результат</th>
            <th>Статус</th>
          </tr>
        </thead>
        <tbody>
          <tr
            v-for="result in progress.recent_exam_results"
            :key="result.attempt_id"
          >
            <td class="row-title">{{ result.exam_title }}</td>
            <td>{{ result.course_title }}</td>
            <td>
              {{
                result.score_percent == null ? "—" : `${result.score_percent}%`
              }}
            </td>
            <td>{{ result.status }}</td>
          </tr>
        </tbody>
      </table>
    </div></template
  >
</template>
