<script setup lang="ts">
import { computed, onMounted, ref } from "vue";
import { RouterLink, useRoute } from "vue-router";
import { request, type Row } from "../../api";
import {
  getPage,
  category,
  dueLabel,
  status,
  statusClass,
} from "../../employee/helpers";
import EmployeeState from "../../employee/EmployeeState.vue";
import ProgressBar from "../../employee/ProgressBar.vue";
import ContentPreview from "../../components/ContentPreview.vue";
import MarkdownView from "../../components/MarkdownView.vue";
import { richTextSummary } from "../../richText";
import LegacyDetails from "../../employee/LegacyDetails.vue";
const route = useRoute(),
  id = String(route.params.id),
  course = ref<Row>({}),
  exams = ref<Row[]>([]),
  examsTotal = ref(0),
  loading = ref(true),
  saving = ref(false),
  error = ref(""),
  examsError = ref(""),
  actionError = ref(""),
  selected = ref("");
const blocks = computed<Row[]>(() =>
  ((course.value.modules || []) as Row[]).flatMap((module) =>
    (module.blocks || []).map((block: Row) => ({
      ...block,
      module_title: module.title,
      module_id: module.id,
      module_description: module.description,
    })),
  ),
);
const current = computed(
  () =>
    blocks.value.find((block) => block.id === selected.value) ||
    blocks.value[0],
);
const currentIndex = computed(() =>
  blocks.value.findIndex((block) => block.id === current.value?.id),
);
const programStep = computed(() =>
  course.value.program_enrollment_id
    ? course.value
    : exams.value.find((exam) => exam.program_enrollment_id),
);
const blockType = (value: string) =>
  ({
    text: "Текст",
    image: "Изображение",
    video: "Видео",
    audio: "Аудио",
    file: "Файл",
    list: "Список",
    checklist: "Чеклист",
    quote: "Цитата",
    warning: "Важно",
    recipe: "Инструкция",
  })[value] || "Материал";
function accept(data: Row, advance = false) {
  course.value = data;
  if (advance && data.next_block_id) selected.value = data.next_block_id;
  else if (
    !selected.value ||
    !blocks.value.some((block) => block.id === selected.value)
  )
    selected.value = data.next_block_id || blocks.value[0]?.id || "";
}
async function load() {
  loading.value = true;
  error.value = "";
  try {
    const [detail] = await Promise.all([
      request<Row>(`/employee/courses/${id}`),
      loadExams(),
    ]);
    accept(detail);
  } catch (cause) {
    error.value = (cause as Error).message;
  } finally {
    loading.value = false;
  }
}
async function loadExams() {
  examsError.value = "";
  try {
    const examData = await getPage("/employee/exams", 1, { course_id: id });
    exams.value = examData.items;
    examsTotal.value = examData.total;
  } catch (cause) {
    examsError.value = (cause as Error).message;
  }
}
async function start() {
  if (saving.value) return;
  saving.value = true;
  actionError.value = "";
  try {
    accept(
      await request<Row>(`/employee/courses/${id}/start`, { method: "POST" }),
    );
  } catch (cause) {
    actionError.value = (cause as Error).message;
  } finally {
    saving.value = false;
  }
}
async function complete() {
  if (!current.value || saving.value) return;
  saving.value = true;
  actionError.value = "";
  try {
    accept(
      await request<Row>(
        `/employee/courses/${id}/blocks/${current.value.id}/complete`,
        { method: "POST" },
      ),
      true,
    );
    document.getElementById("learn-content-heading")?.focus();
  } catch (cause) {
    actionError.value = (cause as Error).message;
  } finally {
    saving.value = false;
  }
}
function select(id: string) {
  selected.value = id;
  actionError.value = "";
  document
    .getElementById("learn-content-heading")
    ?.scrollIntoView({ block: "start", behavior: "auto" });
}
onMounted(load);
</script>
<template>
  <div class="page-head">
    <div>
      <RouterLink to="/learn/courses" class="link small"
        >← Мои курсы</RouterLink
      >
      <h1 style="margin-top: 12px">{{ course.title || "Курс" }}</h1>
      <p>
        {{ category(course.category)
        }}<span v-if="course.duration"> · {{ course.duration }} мин</span> ·
        {{ dueLabel(course.due_at) }}
      </p>
    </div>
    <span
      v-if="!loading && !error"
      class="badge"
      :class="statusClass(course.progress_status)"
      >{{ status(course.progress_status) }}</span
    >
  </div>
  <EmployeeState :loading="loading" :error="error" @retry="load"
    ><MarkdownView
      v-if="course.description"
      :source="course.description"
    /><ProgressBar :value="course.progress_percent || 0" />
    <p class="muted small">
      Материалы: {{ course.completed_blocks || 0 }} из
      {{ course.total_blocks || 0
      }}<span v-if="course.total_exams">
        · тесты: {{ course.completed_exams || 0 }} из
        {{ course.total_exams }}</span
      >
    </p>
    <div v-if="programStep" class="notice-box">
      Чтобы подтвердить материалы в текущем цикле, откройте
      <RouterLink class="link" :to="{ path: '/learn/programs', query: {
        id: programStep.program_enrollment_id, step: programStep.program_step_id, course: id,
      } }">этап программы</RouterLink>.
    </div>
    <div v-if="course.progress_status === 'not_started'" class="notice-box">
      <p>
        Начните курс, чтобы отмечать изученные материалы и сохранять прогресс.
      </p>
      <button
        class="button primary"
        type="button"
        :disabled="saving"
        @click="start"
      >
        {{ saving ? "Начинаем…" : "Начать обучение" }}
      </button>
    </div>
    <div v-if="actionError" class="error-box" role="alert">
      {{ actionError }}
    </div>
    <div
      v-if="course.progress_status === 'completed'"
      class="notice-box success-box"
      role="status"
    >
      Курс завершён. Материалы остаются доступны для повторения.
    </div>
    <div class="learn-course-layout learn-section">
      <aside class="learn-module-nav" aria-label="Содержание курса">
        <div
          v-for="module in course.modules || []"
          :key="module.id"
          class="learn-module-group"
        >
          <h2>{{ module.title }}</h2>
          <button
            v-for="(block, index) in module.blocks || []"
            :key="block.id"
            class="learn-block-link"
            :class="{
              active: current?.id === block.id,
              completed: block.completed,
            }"
            :aria-current="current?.id === block.id ? 'step' : undefined"
            type="button"
            :disabled="saving"
            @click="select(block.id)"
          >
            <span class="learn-block-mark" aria-hidden="true"
              ><svg
                v-if="block.completed"
                width="14"
                height="14"
                viewBox="0 0 16 16"
                fill="none"
                stroke="currentColor"
                stroke-width="1.8"
              >
                <path d="m3 8 3 3 7-7" /></svg
              ><svg
                v-else
                width="14"
                height="14"
                viewBox="0 0 16 16"
                fill="none"
                stroke="currentColor"
                stroke-width="1.3"
              >
                <circle cx="8" cy="8" r="5" /></svg></span
            ><span
              >{{ Number(index) + 1 }}. {{ blockType(block.type)
              }}<span v-if="block.content?.title">
                · {{ richTextSummary(block.content.title) }}</span
              ><span v-if="block.completed" class="sr-only"
                >, изучен</span
              ></span
            >
          </button>
        </div>
        <p v-if="!blocks.length" class="muted small">Материалов пока нет.</p>
      </aside>
      <div class="learn-content">
        <section v-if="current" class="panel">
          <header class="learn-content-head">
            <div>
              <span class="muted small">{{ current.module_title }}</span>
              <h2 id="learn-content-heading" tabindex="-1">
                {{ blockType(current.type) }} · {{ currentIndex + 1 }} из
                {{ blocks.length }}
              </h2>
            </div>
            <span v-if="current.completed" class="badge positive">Изучен</span>
          </header>
          <MarkdownView
            v-if="current.module_description"
            :source="current.module_description"
          /><ContentPreview :key="current.id" :block="current" /><LegacyDetails
            v-if="current.type === 'recipe'"
            :value="current.content"
            :omit="['text', 'body', 'description', 'steps', 'items', 'title']"
          />
          <div class="learn-block-actions">
            <button
              class="button"
              type="button"
              :disabled="saving || currentIndex <= 0"
              @click="selected = blocks[currentIndex - 1]?.id"
            >
              Предыдущий</button
            ><button
              v-if="
                !current.completed && course.progress_status !== 'not_started'
              "
              class="button primary"
              type="button"
              :disabled="saving"
              @click="complete"
            >
              {{ saving ? "Сохраняем…" : "Материал изучен" }}</button
            ><button
              v-else-if="currentIndex < blocks.length - 1"
              class="button primary"
              type="button"
              :disabled="saving"
              @click="selected = blocks[currentIndex + 1]?.id"
            >
              Следующий</button
            ><span v-else-if="current.completed" class="muted small"
              >Все материалы просмотрены</span
            >
          </div>
        </section>
        <div v-else class="empty">В курсе пока нет доступных материалов.</div>
        <section v-if="examsError || exams.length" class="learn-section">
          <h2>Тесты по курсу</h2>
          <div v-if="examsError" class="error-box" role="alert">
            {{ examsError }} <button type="button" class="link" @click="loadExams">Повторить</button>
          </div>
          <p v-if="!course.materials_completed" class="muted small">
            Изучите все материалы курса, чтобы перейти к аттестации.
          </p>
          <div v-for="exam in examsError ? [] : exams" :key="exam.id" class="item-row">
            <div class="item-row-main">
              <RouterLink :to="`/learn/exams/${exam.id}`" class="row-title">{{
                exam.title
              }}</RouterLink>
              <div class="row-subtitle">
                {{ exam.question_count }} вопросов · проходной балл
                {{ exam.passing_score_percent }}%
              </div>
            </div>
            <RouterLink :to="`/learn/exams/${exam.id}`" class="button small">{{
              exam.active_attempt_id ? "Продолжить" : "Открыть"
            }}</RouterLink>
          </div>
          <RouterLink
            v-if="examsTotal > exams.length"
            :to="`/learn/exams?course_id=${id}`"
            class="link small"
            >Все тесты курса: {{ examsTotal }} →</RouterLink
          >
        </section>
      </div>
    </div></EmployeeState
  >
</template>
