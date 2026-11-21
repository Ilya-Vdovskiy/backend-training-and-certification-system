<script setup lang="ts">
import { onMounted, ref, watch } from "vue";
import { RouterLink, useRoute, useRouter } from "vue-router";
import { request, type Row } from "../../api";
import { usePreferences } from "../../preferences";
import { usePage } from "../../employee/usePage";
import EmployeeState from "../../employee/EmployeeState.vue";
import EmployeePagination from "../../employee/EmployeePagination.vue";
import MarkdownView from "../../components/MarkdownView.vue";
const route = useRoute(),
  router = useRouter(),
  selectedVersion = ref(Number(route.query.version) || 0),
  versions = ref<Row[]>([]),
  acknowledging = ref(false);
const id = String(route.params.id),
  collection = ref<Row>({}),
  collectionError = ref("");
const { search, page } = usePreferences(`learn-collection:${id}`, {
  search: "",
  page: 1,
});
const { items, total, loading, error, load } = usePage(
  `/employee/collections/${id}/items`,
  () => ({ version: selectedVersion.value || undefined }),
  search,
  page,
);
async function loadCollection() {
  collectionError.value = "";
  try {
    collection.value = await request<Row>(
      `/employee/collections/${id}${route.query.version ? `?version=${route.query.version}` : ""}`,
    );
    selectedVersion.value = collection.value.version;
    versions.value = (
      await request<{ items: Row[] }>(`/employee/collections/${id}/versions`)
    ).items;
  } catch (cause) {
    collectionError.value = (cause as Error).message;
  }
}
onMounted(loadCollection);
watch(
  () => route.query.version,
  () => {
    selectedVersion.value = Number(route.query.version) || 0;
    loadCollection();
  },
);
async function acknowledge() {
  acknowledging.value = true;
  collectionError.value = "";
  try {
    await request(`/employee/collections/${id}/acknowledge`, {
      method: "POST",
      body: { version_id: collection.value.version_id },
    });
    await loadCollection();
  } catch (cause) {
    collectionError.value = (cause as Error).message;
  } finally {
    acknowledging.value = false;
  }
}
function chooseVersion(event: Event) {
  const version = (event.target as HTMLSelectElement).value;
  router.replace({ path: route.path, query: version ? { version } : {} });
}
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
  <section
    v-if="collection.version"
    class="notice-box"
    style="margin-bottom: 20px"
  >
    <p>
      Версия {{ collection.version }} · опубликована
      {{ new Date(collection.published_at).toLocaleDateString("ru-RU") }}
    </p>
    <p v-if="collection.acknowledged_at">
      Ознакомление подтверждено
      {{ new Date(collection.acknowledged_at).toLocaleString("ru-RU") }}
    </p>
    <button
      v-else
      class="button primary"
      type="button"
      :disabled="acknowledging"
      @click="acknowledge"
    >
      {{
        acknowledging ? "Сохраняем…" : "Подтвердить ознакомление с этой версией"
      }}
    </button>
    <div v-if="versions.length > 1" class="field" style="margin-top: 12px">
      <label for="collection-version">Версия документа</label
      ><select
        id="collection-version"
        :value="selectedVersion"
        @change="chooseVersion"
      >
        <option
          v-for="version in versions"
          :key="version.version_id"
          :value="version.version"
        >
          Версия {{ version.version
          }}{{
            version.acknowledged_at
              ? " · ознакомлен"
              : " · требуется ознакомление"
          }}
        </option>
      </select>
    </div>
  </section>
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
      :to="`/learn/knowledge/${id}/items/${item.id}?version=${item.version}`"
      class="learn-knowledge-item"
      ><h2>{{ item.name }}</h2>
      <p>{{ item.description || "Открыть материал" }}</p></RouterLink
    ><EmployeePagination :page="page" :total="total" @change="load"
  /></EmployeeState>
</template>
