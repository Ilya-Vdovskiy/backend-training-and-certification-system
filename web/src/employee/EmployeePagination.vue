<script setup lang="ts">
defineProps<{
  page: number;
  total: number;
  pageSize?: number;
  busy?: boolean;
}>();
const emit = defineEmits<{ change: [page: number] }>();
</script>
<template>
  <div v-if="total > (pageSize || 24)" class="pagination">
    <span
      >{{ (page - 1) * (pageSize || 24) + 1 }}–{{
        Math.min(page * (pageSize || 24), total)
      }}
      из {{ total }}</span
    ><button
      class="button small"
      type="button"
      :disabled="page <= 1 || busy"
      @click="emit('change', page - 1)"
    >
      Назад</button
    ><button
      class="button small"
      type="button"
      :disabled="page * (pageSize || 24) >= total || busy"
      @click="emit('change', page + 1)"
    >
      Далее
    </button>
  </div>
</template>
