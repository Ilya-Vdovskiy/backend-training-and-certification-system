<script setup lang="ts">
import { RouterLink } from "vue-router";
import { type Row } from "../api";
import { date, status, statusClass } from "./helpers";
import MarkdownView from "../components/MarkdownView.vue";
const props = withDefaults(
  defineProps<{ attempt: Row; employeeLinks?: boolean }>(),
  { employeeLinks: true },
);
function answer(question: Row) {
  return (props.attempt.answers || []).find(
    (value: Row) => value.question_id === question.id,
  );
}
function chosen(question: Row) {
  const value = answer(question);
  return (question.options || []).filter((option: Row) =>
    value?.selected_option_ids?.includes(option.id),
  );
}
</script>
<template>
  <div class="learn-result-hero">
    <div>
      <span class="badge" :class="statusClass(attempt.status)">{{
        status(attempt.status)
      }}</span>
      <h2 style="margin-top: 13px">
        {{
          attempt.status === "pending_review"
            ? "Ответы отправлены на проверку"
            : attempt.status === "passed"
              ? "Тест успешно пройден"
              : attempt.status === "failed"
                ? "Проходной балл пока не набран"
                : "Попытка завершена"
        }}
      </h2>
      <p class="muted small">
        Попытка {{ attempt.attempt_number }} ·
        {{ date(attempt.finished_at || attempt.started_at, true) }}
      </p>
      <p v-if="attempt.timed_out" class="muted small">
        Время закончилось. Проверены сохранённые ответы.
      </p>
    </div>
    <div v-if="['passed', 'failed'].includes(attempt.status)">
      <div class="learn-result-score">
        {{
          attempt.score_percent == null
            ? "—"
            : `${Math.round(attempt.score_percent)}%`
        }}
      </div>
      <p class="muted small" style="margin-top: 7px">
        {{ attempt.score_points ?? "—" }} из
        {{ attempt.max_points ?? "—" }} баллов
      </p>
      <p v-if="attempt.questions?.length" class="muted small">
        Полностью верных ответов:
        {{
          (attempt.answers || []).filter(
            (answer: Row) => answer.is_correct === true,
          ).length
        }}
        из {{ attempt.questions.length }}
      </p>
    </div>
  </div>
  <div
    v-if="attempt.status === 'pending_review'"
    class="notice-box"
    style="margin-top: 22px"
  >
    В тесте есть свободные ответы. Руководитель проверит их; итоговый балл
    появится здесь после проверки.
  </div>
  <div v-if="employeeLinks" class="form-actions">
    <RouterLink :to="`/learn/exams/${attempt.exam_id}`" class="button"
      >К тесту</RouterLink
    ><RouterLink
      v-if="attempt.course_id"
      :to="`/learn/courses/${attempt.course_id}`"
      class="button"
      >К курсу</RouterLink
    ><RouterLink to="/learn/results" class="link">Все результаты →</RouterLink>
  </div>
  <section
    v-if="
      ['passed', 'failed'].includes(attempt.status) && attempt.questions?.length
    "
    class="learn-section"
  >
    <h2>Разбор ответов</h2>
    <article
      v-for="(question, index) in attempt.questions"
      :key="question.id"
      class="learn-question-result"
    >
      <div class="section-heading">
        <h2>Вопрос {{ Number(index) + 1 }}</h2>
        <span
          v-if="answer(question)?.points_awarded != null"
          class="badge"
          :class="answer(question)?.is_correct ? 'positive' : 'negative'"
          >{{ answer(question).points_awarded }} /
          {{ question.points }} балл.</span
        >
      </div>
      <MarkdownView :source="question.question_text" />
      <div class="learn-response-line">
        <span class="muted small">Ваш ответ</span
        ><MarkdownView
          v-if="question.type === 'free_text'"
          :source="answer(question)?.text_answer || 'Ответ не дан'"
        /><template v-else-if="chosen(question).length"
          ><MarkdownView
            v-for="option in chosen(question)"
            :key="option.id"
            :source="option.option_text"
        /></template>
        <p v-else class="muted" style="margin: 6px 0 0">Ответ не выбран.</p>
      </div>
      <div
        v-if="
          question.type !== 'free_text' &&
          question.options?.some((option: Row) => option.is_correct)
        "
        class="learn-response-line"
      >
        <span class="muted small">Правильный ответ</span
        ><MarkdownView
          v-for="option in question.options.filter(
            (option: Row) => option.is_correct,
          )"
          :key="option.id"
          :source="option.option_text"
        />
      </div>
      <MarkdownView
        v-if="question.explanation"
        style="margin-top: 12px"
        :source="question.explanation"
      />
    </article>
  </section>
</template>
