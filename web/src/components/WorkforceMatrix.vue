<script setup lang="ts">
import { onMounted, ref } from "vue";
import { RouterLink } from "vue-router";
import { request, rows, type Row, type List } from "../api";
import { workforceDate, workforceLabel } from "../workforce";
const props = defineProps<{ employee?: boolean }>();
const items = ref<Row[]>([]),
  total = ref(0),
  offset = ref(0),
  loading = ref(true),
  error = ref(""),
  notice = ref("");
async function load() {
  loading.value = true;
  error.value = "";
  try {
    const data = await request<List>(
      props.employee
        ? `/employee/skills?page=${offset.value / 50 + 1}&page_size=50`
        : `/admin/competency-matrix?limit=50&offset=${offset.value}`,
    );
    items.value = rows(data);
    total.value = data.total ?? items.value.length;
  } catch (cause) {
    error.value = (cause as Error).message;
  } finally {
    loading.value = false;
  }
}
async function assign(row: Row) {
  error.value = "";
  try {
    for (const [kind, id] of [
      ["course", row.course_id],
      ["exam", row.exam_id],
    ]) {
      if (!id) continue;
      await request("/admin/assignments", {
        method: "POST",
        body: {
          content_type: kind,
          [`${kind}_id`]: id,
          target_type: "user",
          user_id: row.user_id,
        },
      });
    }
    notice.value =
      "Обучение назначено. Для повторной проверки создайте цикл переаттестации.";
  } catch (cause) {
    error.value = (cause as Error).message;
  }
}
function renewal(row: Row) {
  return {
    path: "/programs",
    query: {
      renew: "1",
      title: `Переаттестация: ${row.title}`,
      position: row.position_id,
      subdivision: row.subdivision_id || "",
      course: row.course_id || "",
      exam: row.exam_id || "",
    },
  };
}
onMounted(load);
</script>
<template>
  <section class="learn-section">
    <div class="page-head">
      <div>
        <h1 v-if="employee">Мои навыки</h1>
        <h2 v-else>Готовность к работе</h2>
        <p>
          Каждое требование подтверждается результатами обучения и оценкой
          наставника.
        </p>
      </div>
      <button class="button" @click="load">Обновить</button>
    </div>
    <div v-if="notice" class="notice-box success-box" role="status">
      {{ notice }}
    </div>
    <div v-if="error" class="error-box" role="alert">
      {{ error }} <button class="link" @click="load">Повторить</button>
    </div>
    <div v-if="loading" class="loading">Собираем подтверждения…</div>
    <div v-else-if="!items.length && !error" class="empty">
      Требований пока нет. Руководитель назначает должность и определяет
      необходимые навыки.
    </div>
    <div v-else-if="!error" class="table-wrap">
      <table class="data-table">
        <thead>
          <tr>
            <th v-if="!employee">Сотрудник</th>
            <th>Навык</th>
            <th>Подтверждение</th>
            <th>Состояние / срок</th>
            <th>Следующий шаг</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="row in items" :key="`${row.user_id}:${row.id}`">
            <td v-if="!employee">
              <div class="row-title">{{ row.employee_name }}</div>
              <div class="row-subtitle">{{ row.position_name }}</div>
            </td>
            <td>{{ row.title }}</td>
            <td>
              <div v-if="row.course_id">
                Курс: {{ workforceDate(row.course_at) }}
              </div>
              <div v-if="row.exam_id">
                Тест: {{ workforceDate(row.exam_at) }}
              </div>
              <div v-if="row.practice_template_id">
                Практика: {{ row.practice_outcome==='failed'?'Не зачтено':workforceDate(row.practice_at) }}
              </div>
              <details v-if="row.practice_evidence">
                <summary class="link small">Оценка наставника</summary>
                <p>
                  {{ row.practice_evidence.rubric_title }} · версия
                  {{ row.practice_evidence.template_version }}
                </p>
                <p>
                  {{
                    workforceLabel(row.practice_evidence.outcome || "assigned")
                  }}
                  · {{ workforceDate(row.practice_evidence.submitted_at) }}
                </p>
                <p>
                  Проверил:
                  {{ row.practice_evidence.reviewer_name || row.practice_evidence.mentor_name || "Ожидает оценки" }}
                </p>
                <ul>
                  <li
                    v-for="step in row.practice_evidence.rubric"
                    :key="step.id"
                  >
                    {{
                      row.practice_evidence.checklist?.[step.id]
                        ? "Выполнено:"
                        : "Не выполнено:"
                    }}
                    {{ step.text }}
                  </li>
                </ul>
                <p>{{ row.practice_evidence.notes }}</p>
              </details>
            </td>
            <td>
              <span
                class="badge"
                :class="
                  row.state === 'ready'
                    ? 'positive'
                    : row.state === 'expired'
                      ? 'negative'
                      : 'warning'
                "
                >{{ workforceLabel(row.state) }}</span
              >
              <div class="row-subtitle">
                {{
                  row.expires_at
                    ? `До ${workforceDate(row.expires_at)}`
                    : "Срок не установлен"
                }}
              </div>
            </td>
            <td v-if="employee">
              <RouterLink
                v-if="row.course_id && row.state !== 'ready'"
                class="link"
                :to="`/learn/courses/${row.course_id}`"
                >Открыть курс</RouterLink
              ><RouterLink
                v-if="row.exam_id && row.state !== 'ready'"
                class="link"
                :to="`/learn/exams/${row.exam_id}`"
                >Открыть тест</RouterLink
              ><RouterLink
                v-if="row.state === 'expired'"
                class="link"
                to="/learn/programs"
                >Проверить переаттестацию</RouterLink
              ><span v-if="row.state === 'pending_practice'" class="muted"
                >Ожидайте наставника</span
              ><span v-if="row.state === 'ready'" class="muted"
                >Подтверждено</span
              >
            </td>
            <td v-else>
              <button
                v-if="
                  ['missing', 'in_progress'].includes(row.state) &&
                  (row.course_id || row.exam_id)
                "
                class="link small"
                @click="assign(row)"
              >
                Назначить обучение</button
              ><RouterLink
                v-if="row.practice_template_id && row.state !== 'ready'"
                class="link small"
                :to="{
                  path: '/practice',
                  query: {
                    user: row.user_id,
                    template: row.practice_template_id,
                    competency: row.id,
                  },
                }"
                >Назначить наставника</RouterLink
              ><RouterLink
                v-if="row.state === 'expired' && (row.course_id || row.exam_id)"
                class="link small"
                :to="renewal(row)"
                >Создать переаттестацию</RouterLink
              >
            </td>
          </tr>
        </tbody>
      </table>
    </div>
    <div v-if="total > 50" class="pagination">
      <span>{{ offset + 1 }}–{{ offset + items.length }} из {{ total }}</span
      ><button
        class="button small"
        :disabled="!offset"
        @click="
          offset -= 50;
          load();
        "
      >
        Назад</button
      ><button
        class="button small"
        :disabled="offset + 50 >= total"
        @click="
          offset += 50;
          load();
        "
      >
        Далее
      </button>
    </div>
  </section>
</template>

<style scoped>
.data-table td > .link {
  display: block;
  width: fit-content;
  font-size: 13px;
  margin-block: 8px;
}
@media (max-width: 600px) {
  .data-table td > .link {
    min-height: 32px;
  }
}
</style>
