<script setup lang="ts">
import { onMounted, ref } from "vue";
import { RouterLink, useRoute } from "vue-router";
import { request, rows, type Row, type List } from "../../api";
import { workforceDate, workforceLabel } from "../../workforce";
import ContentPreview from "../../components/ContentPreview.vue";
const route = useRoute();
const items = ref<Row[]>([]),
  selected = ref<Row | null>(null),
  loading = ref(true),
  saving = ref(""),
  error = ref(""),
  offset = ref(0),
  total = ref(0);
async function load() {
  loading.value = true;
  error.value = "";
  try {
    const data = await request<List>(
      `/employee/programs?page=${offset.value / 20 + 1}&page_size=20`,
    );
    items.value = rows(data);
    total.value = data.total ?? items.value.length;
    if (selected.value) await detail(selected.value.id);
  } catch (cause) {
    error.value = (cause as Error).message;
  } finally {
    loading.value = false;
  }
}
async function detail(id: string) {
  error.value = "";
  try {
    selected.value = await request<Row>(`/employee/programs/${id}`);
  } catch (cause) {
    error.value = (cause as Error).message;
  }
}
async function complete(step: Row, block: Row) {
  if (!selected.value) return;
  saving.value = block.id;
  error.value = "";
  try {
    await request(
      `/employee/programs/${selected.value.id}/steps/${step.id}/materials/${block.id}/complete`,
      { method: "POST" },
    );
    await load();
  } catch (cause) {
    error.value = (cause as Error).message;
  } finally {
    saving.value = "";
  }
}
onMounted(async () => {
  await load();
  if (route.query.id) await detail(String(route.query.id));
});
</script>
<template>
  <div class="page-head">
    <div>
      <h1>{{ selected ? selected.title : "Мои программы" }}</h1>
      <p>
        {{
          selected
            ? `Цикл ${selected.cycle} · назначен ${workforceDate(selected.enrolled_at)}`
            : "Ввод в должность и плановая переаттестация с отдельной историей каждого цикла."
        }}
      </p>
    </div>
    <button v-if="selected" class="button" @click="selected = null">
      Все программы</button
    ><button v-else class="button" @click="load">Обновить</button>
  </div>
  <div v-if="error" class="error-box" role="alert">
    {{ error }} <button class="link" @click="load">Повторить</button>
  </div>
  <div v-if="loading" class="loading">Загружаем программы…</div>
  <template v-else-if="selected"
    ><div class="notice-box">
      {{ workforceLabel(selected.status) }} · каждый материал и тест
      подтверждаются заново для этого цикла.
    </div>
    <section
      v-for="step in selected.steps"
      :key="step.id"
      class="learn-section"
    >
      <div class="page-head">
        <div>
          <h2>{{ step.ordinal }}. {{ step.title }}</h2>
          <p>
            Открытие: {{ workforceDate(step.available_at) }} · выполнить до
            {{ workforceDate(step.due_at) }}
          </p>
        </div>
        <span
          class="badge"
          :class="
            step.status === 'completed'
              ? 'positive'
              : step.overdue
                ? 'negative'
                : 'warning'
          "
          >{{ step.overdue ? "Просрочено · " : ""
          }}{{ workforceLabel(step.status) }}</span
        >
      </div>
      <p v-if="step.status === 'blocked'" class="notice-box">
        Программа или учебный материал сейчас недоступны для вашей должности или
        подразделения. Руководитель увидит причину и сможет исправить
        назначение.
      </p>
      <p v-if="step.status === 'queued'" class="muted">
        Этап откроется в указанную дату после обработки правил.
      </p>
      <template v-if="['assigned', 'completed'].includes(step.status)"
        ><details
          v-for="block in step.materials"
          :key="block.id"
          class="learn-section"
        >
          <summary>
            {{ block.completed ? "Изучено: " : "" }}{{ block.module_title }} ·
            материал
            {{ step.materials.indexOf(block) + 1 }}
          </summary>
          <ContentPreview :block="block" /><button
            v-if="!block.completed && step.status === 'assigned'"
            class="button primary"
            :disabled="saving === block.id"
            @click="complete(step, block)"
          >
            {{
              saving === block.id
                ? "Сохраняем…"
                : "Материал изучен в этом цикле"
            }}
          </button>
          <p v-else class="muted">Изучено в этом цикле</p>
        </details>
        <div v-for="exam in step.exams" :key="exam.id" class="learn-section">
          <span
            >{{ exam.title }} ·
            {{
              exam.passed ? "Зачтено в этом цикле" : "Требуется пройти"
            }}</span
          >
          <RouterLink class="button small" :to="`/learn/exams/${exam.id}`">{{
            exam.passed ? "Результат теста" : "Открыть тест"
          }}</RouterLink>
        </div></template
      >
    </section></template
  >
  <div v-else-if="!items.length && !error" class="empty">
    Программы пока не назначены. Они появятся здесь после назначения должности и
    обработки правил обучения.
  </div>
  <div v-else-if="!error" class="table-wrap">
    <table class="data-table">
      <thead>
        <tr>
          <th>Программа</th>
          <th>Прогресс</th>
          <th>Ближайший срок</th>
          <th>Действие</th>
        </tr>
      </thead>
      <tbody>
        <tr v-for="item in items" :key="item.id">
          <td>
            <div class="row-title">{{ item.title }}</div>
            <div class="row-subtitle">
              Цикл {{ item.cycle }} · {{ workforceLabel(item.status) }}
            </div>
          </td>
          <td>{{ item.completed_steps }} из {{ item.total_steps }}</td>
          <td>{{ workforceDate(item.next_due_at) }}</td>
          <td>
            <button class="link" @click="detail(item.id)">
              Открыть программу
            </button>
          </td>
        </tr>
      </tbody>
    </table>
  </div>
  <div v-if="!selected && total > 20" class="pagination">
    <span>{{ offset + 1 }}–{{ offset + items.length }} из {{ total }}</span
    ><button
      class="button small"
      :disabled="!offset"
      @click="
        offset -= 20;
        load();
      "
    >
      Назад</button
    ><button
      class="button small"
      :disabled="offset + 20 >= total"
      @click="
        offset += 20;
        load();
      "
    >
      Далее
    </button>
  </div>
</template>
