<script setup lang="ts">
import { RouterLink } from "vue-router";
import { type Row } from "../api";
import { richTextSummary } from "../richText";
import ProgressBar from "./ProgressBar.vue";
import { status, statusClass, category, dueLabel, overdue } from "./helpers";
defineProps<{ course: Row }>();
</script>
<template>
  <article class="learn-course-row">
    <div class="learn-course-main">
      <div class="learn-row-kinds">
        <span class="muted small"
          >{{ category(course.category)
          }}<span v-if="course.duration">
            · {{ course.duration }} мин</span
          ></span
        ><span class="badge" :class="statusClass(course.progress_status)">{{
          status(course.progress_status)
        }}</span>
      </div>
      <RouterLink :to="`/learn/courses/${course.id}`" class="learn-row-title">{{
        course.title
      }}</RouterLink>
      <p v-if="course.description" class="learn-row-description">
        {{ richTextSummary(course.description).replace(/[*_#`]/g, "") }}
      </p>
      <ProgressBar :value="course.progress_percent || 0" /><span
        class="small"
        :class="
          overdue(course.due_at) && course.progress_status !== 'completed'
            ? 'danger-text'
            : 'muted'
        "
        >{{ dueLabel(course.due_at) }}</span
      >
    </div>
    <RouterLink
      :to="`/learn/courses/${course.id}`"
      class="button"
      :class="course.progress_status !== 'completed' ? 'primary' : ''"
      >{{
        course.progress_status === "completed"
          ? "Открыть"
          : course.progress_status === "in_progress"
            ? "Продолжить"
            : "Начать"
      }}</RouterLink
    >
  </article>
</template>
