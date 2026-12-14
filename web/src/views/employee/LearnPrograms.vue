<script setup lang="ts">
import { nextTick, onMounted, ref, watch } from "vue";
import { RouterLink, useRoute, useRouter } from "vue-router";
import { request, rows, type Row, type List } from "../../api";
import { workforceDate, workforceLabel } from "../../workforce";
import ContentPreview from "../../components/ContentPreview.vue";
const route = useRoute(), router = useRouter();
const items = ref<Row[]>([]),
  selected = ref<Row | null>(null),
  loading = ref(true),
  saving = ref(""),
  error = ref(""),
  offset = ref(0),
  total = ref(0);
let detailVersion = 0;
async function load() {
  loading.value = true;
  error.value = "";
  try {
    const data = await request<List>(
      `/employee/programs?page=${offset.value / 20 + 1}&page_size=20`,
    );
    items.value = rows(data);
    total.value = data.total ?? items.value.length;
    if (typeof route.query.id === "string") await detail(route.query.id);
  } catch (cause) {
    error.value = (cause as Error).message;
  } finally {
    loading.value = false;
  }
}
async function detail(id: string) {
  const version = ++detailVersion;
  error.value = "";
  try {
    const result = await request<Row>(`/employee/programs/${id}`);
    if (version !== detailVersion) return;
    selected.value = result;
  } catch (cause) {
    if (version === detailVersion) error.value = (cause as Error).message;
  }
}
async function complete(step: Row, block: Row) {
  if (!selected.value || saving.value) return;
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
onMounted(load);
watch(() => route.query.id, (id) => {
  selected.value = null;
  if (typeof id === "string") detail(id);
  else { detailVersion++; error.value = ""; }
});
watch([() => selected.value?.id, () => route.query.step, () => route.query.course, loading], async () => {
  if (loading.value || !selected.value) return;
  const step = typeof route.query.step === "string"
    ? route.query.step
    : selected.value.steps?.find((value: Row) =>
        value.status === "assigned" && value.course_id === route.query.course,
      )?.id;
  if (!step) return;
  await nextTick();
  document.getElementById(`program-step-${step}`)?.scrollIntoView();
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
    <button v-if="selected" class="button" @click="router.push('/learn/programs')">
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
      :id="`program-step-${step.id}`"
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
            :disabled="!!saving"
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
          <RouterLink v-if="!exam.passed" class="button small" :to="`/learn/exams/${exam.id}`">
            Открыть тест
          </RouterLink>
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
            <RouterLink class="link" :to="{ path: '/learn/programs', query: { id: item.id } }">
              Открыть программу
            </RouterLink>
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
