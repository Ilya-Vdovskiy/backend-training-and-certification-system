<script setup lang="ts">
import { onMounted, ref } from "vue";
import { RouterLink } from "vue-router";
import { request, type Row } from "../api";
import { workforceDate, workforceLabel } from "../workforce";
const data = ref<Row>({
    expiring_competencies: [],
    bottlenecks: [],
    weak_questions: [],
  }),
  loading = ref(true),
  error = ref("");
async function load() {
  loading.value = true;
  error.value = "";
  try {
    data.value = await request<Row>("/admin/workforce-analytics");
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
      <h1>Обучение и готовность команды</h1>
      <p>
        Просроченные этапы, истекающие подтверждения и вопросы, в которых чаще
        ошибаются.
      </p>
    </div>
    <button class="button" @click="load">Обновить</button>
  </div>
  <div v-if="error" class="error-box" role="alert">
    {{ error }} <button class="link" @click="load">Повторить</button>
  </div>
  <div v-if="loading" class="loading">Собираем результаты…</div>
  <template v-else-if="!error"
    ><section class="learn-section">
      <div class="page-head">
        <h2>Задержки в программах</h2>
        <RouterLink class="link" to="/programs"
          >Управлять программами</RouterLink
        >
      </div>
      <div v-if="!data.bottlenecks.length" class="empty">
        Просроченных или заблокированных этапов нет.
      </div>
      <div v-else class="table-wrap">
        <table class="data-table">
          <thead>
            <tr>
              <th>Сотрудник</th>
              <th>Программа / этап</th>
              <th>Срок</th>
              <th>Действие</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="row in data.bottlenecks" :key="row.step_id">
              <td>{{ row.employee_name }}</td>
              <td>
                {{ row.program_title }}
                <div class="row-subtitle">
                  {{ row.step_title }} · {{ workforceLabel(row.status) }}
                </div>
              </td>
              <td>{{ workforceDate(row.due_at) }}</td>
              <td>
                <RouterLink class="link" to="/programs">{{
                  row.status === "blocked"
                    ? "Проверить область и материал"
                    : "Проверить назначение и напомнить сотруднику"
                }}</RouterLink>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </section>
    <section class="learn-section">
      <div class="page-head">
        <h2>Подтверждения истекают в течение 30 дней</h2>
        <RouterLink class="link" to="/competencies"
          >Открыть матрицу готовности</RouterLink
        >
      </div>
      <div v-if="!data.expiring_competencies.length" class="empty">
        Истекающих подтверждений нет.
      </div>
      <div v-else class="table-wrap">
        <table class="data-table">
          <thead>
            <tr>
              <th>Сотрудник</th>
              <th>Навык</th>
              <th>Срок</th>
              <th>Действие</th>
            </tr>
          </thead>
          <tbody>
            <tr
              v-for="row in data.expiring_competencies"
              :key="`${row.user_id}:${row.id}`"
            >
              <td>{{ row.employee_name }}</td>
              <td>{{ row.title }}</td>
              <td>{{ workforceDate(row.expires_at) }}</td>
              <td>
                <RouterLink class="link" to="/competencies"
                  >Назначить переаттестацию</RouterLink
                >
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </section>
    <section class="learn-section">
      <h2>Вопросы, которым нужно внимание</h2>
      <div v-if="!data.weak_questions.length" class="empty">
        Ошибочных ответов пока нет.
      </div>
      <div v-else class="table-wrap">
        <table class="data-table">
          <thead>
            <tr>
              <th>Тест / вопрос</th>
              <th class="align-right">Ошибки</th>
              <th class="align-right">Доля ошибок</th>
              <th>Действие</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="row in data.weak_questions" :key="row.question_id">
              <td>
                {{ row.exam_title }}
                <div class="row-subtitle">{{ row.question_text }}</div>
              </td>
              <td class="align-right">
                {{ row.incorrect_answers }} из {{ row.answers }}
              </td>
              <td class="align-right">{{ row.error_percent }}%</td>
              <td>
                <RouterLink class="link" :to="`/exams/${row.exam_id}`"
                  >Проверить формулировку и учебный материал</RouterLink
                >
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </section></template
  >
</template>
