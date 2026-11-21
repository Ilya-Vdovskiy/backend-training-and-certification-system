<script setup lang="ts">
import { onMounted, reactive, ref } from "vue";
import { useRoute } from "vue-router";
import { request, rows, session, type Row, type List } from "../api";
import {
  workforceOptions,
  workforceDate,
  workforceLabel,
  personName,
} from "../workforce";
const props = defineProps<{ employee?: boolean }>();
const route = useRoute(),
  items = ref<Row[]>([]),
  options = ref<Record<string, Row[]>>({ templates: [], users: [] }),
  loading = ref(true),
  saving = ref(false),
  error = ref(""),
  notice = ref(""),
  open = ref(false),
  selected = ref<Row | null>(null),
  offset = ref(0),
  total = ref(0);
const form = reactive({
    template_id: "",
    user_id: "",
    mentor_id: "",
    competency_id: "",
    due_at: "",
  }),
  assessment = reactive<{
    outcome: string;
    checklist: Record<string, boolean>;
    notes: string;
  }>({ outcome: "", checklist: {}, notes: "" });
async function load() {
  loading.value = true;
  error.value = "";
  try {
    const data = await request<List>(
      props.employee
        ? `/employee/mentoring?page=${offset.value / 50 + 1}&page_size=50`
        : `/admin/practice-assignments?limit=50&offset=${offset.value}`,
    );
    items.value = rows(data);
    total.value = data.total ?? items.value.length;
    if (!props.employee) options.value = await workforceOptions();
  } catch (cause) {
    error.value = (cause as Error).message;
  } finally {
    loading.value = false;
  }
}
function review(row: Row) {
  selected.value = row;
  assessment.outcome = "";
  assessment.notes = "";
  assessment.checklist = Object.fromEntries(
    row.rubric.map((s: Row) => [s.id, false]),
  );
}
async function assign() {
  saving.value = true;
  error.value = "";
  try {
    await request("/admin/practice-assignments", {
      method: "POST",
      body: {
        template_id: form.template_id,
        user_id: form.user_id,
        mentor_id: form.mentor_id,
        competency_id: form.competency_id || null,
        due_at: form.due_at ? new Date(form.due_at).toISOString() : null,
      },
    });
    open.value = false;
    notice.value =
      "Наставник назначен. Оценить сможет только выбранный наставник.";
    await load();
  } catch (cause) {
    error.value = (cause as Error).message;
  } finally {
    saving.value = false;
  }
}
async function submit() {
  if (!selected.value) return;
  if (
    assessment.outcome === "passed" &&
    selected.value.rubric.some(
      (step: Row) => step.required && !assessment.checklist[step.id],
    )
  ) {
    error.value =
      "Для зачёта отметьте каждый обязательный критерий. Если работа не выполнена, выберите итог «Не зачтено».";
    return;
  }
  saving.value = true;
  error.value = "";
  try {
    await request(
      `/${props.employee ? "employee/mentoring" : "admin/practice-assignments"}/${selected.value.id}/submit`,
      { method: "POST", body: assessment },
    );
    selected.value = null;
    notice.value = "Оценка сохранена вместе с критериями, проверяющим и датой.";
    await load();
  } catch (cause) {
    error.value = (cause as Error).message;
  } finally {
    saving.value = false;
  }
}
onMounted(async () => {
  await load();
  if (!props.employee && route.query.user) {
    Object.assign(form, {
      user_id: String(route.query.user),
      template_id: String(route.query.template || ""),
      competency_id: String(route.query.competency || ""),
    });
    open.value = true;
  }
});
</script>
<template>
  <section class="learn-section">
    <div class="page-head">
      <div>
        <h1 v-if="employee">Наставничество</h1>
        <h2 v-else>Оценка практики</h2>
        <p>
          {{
            employee
              ? "Ваши подопечные и критерии оценки их работы."
              : "Назначьте наставника и сохраните наблюдаемые результаты."
          }}
        </p>
      </div>
      <button v-if="!employee" class="button primary" @click="open = true">
        Назначить наставника
      </button>
    </div>
    <div v-if="notice" class="notice-box success-box" role="status">
      {{ notice }}
    </div>
    <div v-if="error" class="error-box" role="alert">
      {{ error }} <button class="link" @click="load">Повторить</button>
    </div>
    <div v-if="loading" class="loading">Загружаем оценки…</div>
    <div v-else-if="!error && !items.length" class="empty">
      {{
        employee
          ? "Подопечных пока нет. Здесь появятся сотрудники, которым вы назначены наставником."
          : "Практические оценки пока не назначены."
      }}
    </div>
    <div v-else-if="!error" class="table-wrap">
      <table class="data-table">
        <thead>
          <tr>
            <th>Сотрудник / наставник</th>
            <th>Оценка</th>
            <th>Срок / результат</th>
            <th class="align-right">Действия</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="row in items" :key="row.id">
            <td>
              {{ row.employee_name }}
              <div class="row-subtitle">Наставник: {{ row.mentor_name }}</div>
            </td>
            <td>
              {{ row.rubric_title }}
              <div class="row-subtitle">
                Версия {{ row.template_version }} ·
                {{ row.rubric.length }} критериев
              </div>
            </td>
            <td>
              {{
                row.submitted_at
                  ? workforceLabel(row.outcome)
                  : `До ${workforceDate(row.due_at)}`
              }}
              <div class="row-subtitle">
                {{ workforceDate(row.submitted_at) }}
              </div>
            </td>
            <td class="align-right">
              <button
                v-if="!row.submitted_at && row.mentor_id === session.user?.id"
                class="link"
                @click="review(row)"
              >
                Оценить
              </button>
              <details v-else-if="row.submitted_at">
                <summary class="link">Подтверждение</summary>
                <p>{{ row.notes || "Без комментария" }}</p>
                <p v-for="step in row.rubric" :key="step.id">
                  {{
                    row.checklist?.[step.id] ? "Выполнено:" : "Не выполнено:"
                  }}
                  {{ step.text }}
                </p>
                <p class="muted">
                  {{ row.mentor_name }} · {{ workforceDate(row.submitted_at) }}
                </p>
              </details>
              <span v-else class="muted">Ожидает наставника</span>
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
    <div v-if="open" class="side-panel" @click.self="open = false">
      <section
        class="side-panel-content"
        role="dialog"
        aria-modal="true"
        aria-label="Назначить наставника"
      >
        <div class="side-panel-head">
          <h1>Назначить наставника</h1>
          <button
            class="icon-button"
            aria-label="Закрыть"
            @click="open = false"
          >
            ×
          </button>
        </div>
        <div v-if="error" class="error-box" role="alert">{{ error }}</div>
        <form class="stack" @submit.prevent="assign">
          <label for="practice-user">Сотрудник</label
          ><select id="practice-user" v-model="form.user_id" required>
            <option value="">Выберите сотрудника</option>
            <option
              v-for="u in options.users.filter((u) => u.role === 'employee')"
              :key="u.id"
              :value="u.id"
            >
              {{ personName(u) }}
            </option></select
          ><label for="practice-mentor">Наставник</label
          ><select id="practice-mentor" v-model="form.mentor_id" required>
            <option value="">Выберите наставника</option>
            <option
              v-for="u in options.users.filter((u) => u.id !== form.user_id)"
              :key="u.id"
              :value="u.id"
            >
              {{ personName(u) }}
            </option></select
          ><label for="practice-template">Чеклист</label
          ><select id="practice-template" v-model="form.template_id" required>
            <option value="">Выберите чеклист</option>
            <option v-for="t in options.templates" :key="t.id" :value="t.id">
              {{ t.title }} · v{{ t.version }}
            </option></select
          ><label for="practice-due">Срок оценки</label
          ><input
            class="input"
            id="practice-due"
            v-model="form.due_at"
            type="datetime-local"
          /><button class="button primary" :disabled="saving">
            {{ saving ? "Назначаем…" : "Назначить" }}
          </button>
        </form>
      </section>
    </div>
    <div v-if="selected" class="side-panel" @click.self="selected = null">
      <section
        class="side-panel-content"
        role="dialog"
        aria-modal="true"
        aria-label="Оценить практику"
      >
        <div class="side-panel-head">
          <div>
            <h1>{{ selected.employee_name }}</h1>
            <p>
              {{ selected.rubric_title }} · версия
              {{ selected.template_version }}
            </p>
          </div>
          <button
            class="icon-button"
            aria-label="Закрыть"
            @click="selected = null"
          >
            ×
          </button>
        </div>
        <div v-if="error" class="error-box" role="alert">{{ error }}</div>
        <form class="stack" @submit.prevent="submit">
          <label
            v-for="step in selected.rubric"
            :key="step.id"
            class="inline-check"
            ><input v-model="assessment.checklist[step.id]" type="checkbox" />{{
              step.text
            }}
            {{ step.required ? "(обязательно)" : "" }}</label
          ><label for="practice-outcome">Итог</label
          ><select id="practice-outcome" v-model="assessment.outcome" required>
            <option value="">Выберите итог</option>
            <option value="passed">
              Зачтено: все обязательные критерии выполнены
            </option>
            <option value="failed">
              Не зачтено: требуется дополнительная работа
            </option></select
          ><label for="practice-notes">Наблюдения и рекомендации</label
          ><textarea
            id="practice-notes"
            v-model="assessment.notes"
            maxlength="10000"
            rows="5"
          />
          <p class="muted">
            После отправки оценка сохраняется в истории. Для повторной оценки
            назначается новый чеклист.
          </p>
          <button class="button primary" :disabled="saving">
            {{ saving ? "Сохраняем…" : "Сохранить оценку" }}
          </button>
        </form>
      </section>
    </div>
  </section>
</template>

<style scoped>
.inline-check {
  min-height: 44px;
  line-height: 1.5;
}
</style>
