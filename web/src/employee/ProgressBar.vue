<script setup lang="ts">
import { percent } from "./helpers";
withDefaults(defineProps<{ value: number; label?: string }>(), {
  label: "Прогресс курса",
});
</script>
<template>
  <div class="learn-progress">
    <div
      class="learn-progress-track"
      role="progressbar"
      :aria-valuenow="percent(value)"
      aria-valuemin="0"
      aria-valuemax="100"
      :aria-label="label"
    >
      <span :style="{ width: `${percent(value)}%` }"></span>
    </div>
    <span class="numeric">{{ percent(value) }}%</span>
  </div>
</template>
