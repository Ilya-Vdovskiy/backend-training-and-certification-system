<script setup lang="ts">
defineProps<{ loading: boolean; error?: string }>();
const emit = defineEmits<{ retry: [] }>();
</script>
<template>
  <div v-if="error" class="error-box" role="alert">
    {{ error }}
    <button class="link" type="button" @click="emit('retry')">Повторить</button>
  </div>
  <div v-if="loading" class="loading" role="status" aria-live="polite">
    Загружаем данные…
  </div>
  <slot v-else-if="!error" />
</template>
