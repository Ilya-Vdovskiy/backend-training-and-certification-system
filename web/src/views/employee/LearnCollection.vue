<script setup lang="ts">
import { onMounted, ref } from "vue";
import { RouterLink, useRoute } from "vue-router";
import { request, type Row } from "../../api";
import { usePreferences } from "../../preferences";
import { usePage } from "../../employee/usePage";
import EmployeeState from "../../employee/EmployeeState.vue";
import EmployeePagination from "../../employee/EmployeePagination.vue";
import MarkdownView from "../../components/MarkdownView.vue";
import { richTextSummary } from "../../richText";
const id = String(useRoute().params.id);
const collection = ref<Row>({});
const collectionError = ref("");
const { search, page } = usePreferences(`learn-collection:${id}`, {
  search: "",
  page: 1,
});
const { items, total, loading, error, load } = usePage(
  `/employee/collections/${id}/items`,
  () => ({}),
  search,
  page,
);
async function loadCollection() {
  collectionError.value = "";
  try {
    collection.value = await request<Row>(`/employee/collections/${id}`);
  } catch (cause) {
    collectionError.value = (cause as Error).message;
  }
}
onMounted(loadCollection);
function retry() {
  loadCollection();
  load();
}
</script>
<template>
  <div class="page-head">
    <div>
      <RouterLink to="/learn/knowledge" class="link small"
        >← Справочник</RouterLink
      >
      <h1 style="margin-top: 12px">{{ collection.title || "Коллекция" }}</h1>
      <MarkdownView v-if="collection.subtitle" :source="collection.subtitle" />
    </div>
  </div>
  <div class="toolbar">
    <input
      v-model="search"
      class="input"
      type="search"
      style="max-width: 440px"
      aria-label="Поиск материалов коллекции"
      placeholder="Найти материал"
    />
  </div>
  <EmployeeState
    :loading="loading"
    :error="error || collectionError"
    @retry="retry"
    ><div v-if="!items.length" class="empty">
      {{
        search
          ? "Ничего не найдено. Измените запрос."
          : "В коллекции пока нет материалов."
      }}
    </div>
    <RouterLink
      v-for="item in items"
      :key="item.id"
      :to="`/learn/knowledge/${id}/items/${item.id}`"
      class="learn-knowledge-item"
      ><h2>{{ item.name }}</h2>
      <p>{{ item.description ? richTextSummary(item.description) : "Открыть материал" }}</p></RouterLink
    ><EmployeePagination :page="page" :total="total" @change="load"
  /></EmployeeState>
</template>
