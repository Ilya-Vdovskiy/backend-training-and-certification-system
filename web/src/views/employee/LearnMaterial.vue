<script setup lang="ts">
import { onMounted, ref } from "vue";
import { RouterLink, useRoute } from "vue-router";
import { request, type Row } from "../../api";
import MaterialContent from "../../components/MaterialContent.vue";
import EmployeeState from "../../employee/EmployeeState.vue";

const route = useRoute(),
  id = String(route.params.id),
  itemId = String(route.params.itemId),
  item = ref<Row>({}),
  loading = ref(true),
  error = ref("");

async function load() {
  loading.value = true;
  error.value = "";
  try {
    item.value = await request<Row>(`/employee/collections/${id}/items/${itemId}`);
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
      <RouterLink :to="`/learn/knowledge/${id}`" class="link small">← К коллекции</RouterLink>
      <h1 style="margin-top: 12px">{{ item.name || "Материал" }}</h1>
    </div>
  </div>
  <EmployeeState :loading="loading" :error="error" @retry="load">
    <article class="learn-content"><MaterialContent :item="item" /></article>
  </EmployeeState>
</template>
