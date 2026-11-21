<script setup lang="ts">
import { onMounted, ref } from "vue";
import { RouterLink, useRoute, useRouter } from "vue-router";
import { request, type Row } from "../../api";
import EmployeeState from "../../employee/EmployeeState.vue";
import AttemptResult from "../../employee/AttemptResult.vue";
const id = String(useRoute().params.id),
  router = useRouter(),
  attempt = ref<Row>({}),
  loading = ref(true),
  error = ref("");
async function load() {
  loading.value = true;
  error.value = "";
  try {
    const value = await request<Row>(`/employee/attempts/${id}`);
    if (value.status === "in_progress") {
      await router.replace(`/learn/attempts/${id}`);
      return;
    }
    attempt.value = value;
  } catch (cause) {
    error.value = (cause as Error).message;
  } finally {
    loading.value = false;
  }
}
onMounted(load);
</script>
<template>
  <div class="page-head">
    <div>
      <RouterLink to="/learn/results" class="link small"
        >← Все результаты</RouterLink
      >
      <h1 style="margin-top: 12px">{{ attempt.title || "Результат теста" }}</h1>
      <p v-if="attempt.course_version" class="muted">
        {{ attempt.course_title }} · версия {{ attempt.course_version }}
      </p>
    </div>
    <button class="button" type="button" :disabled="loading" @click="load">
      Обновить
    </button>
  </div>
  <EmployeeState :loading="loading" :error="error" @retry="load"
    ><AttemptResult :attempt="attempt"
  /></EmployeeState>
</template>
