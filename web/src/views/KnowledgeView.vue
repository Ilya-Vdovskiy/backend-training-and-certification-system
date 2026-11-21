<script setup lang="ts">
import { onMounted, ref, watch } from "vue";
import { RouterLink } from "vue-router";
import { canEditResource, request, rows, type Row, type List } from "../api";
import ActionMenu from "../components/ActionMenu.vue";
import { usePreferences } from "../preferences";
const items = ref<Row[]>([]),
  loading = ref(true),
  error = ref("");
const { status, offset } = usePreferences("knowledge", {
  status: "active",
  offset: 0,
});
const size = 50;
async function load() {
  loading.value = true;
  error.value = "";
  try {
    items.value = rows(
      await request<List>(
        `/admin/collections?limit=${size}&offset=${offset.value}&status=${status.value}`,
      ),
    );
  } catch (cause) {
    error.value = (cause as Error).message;
  } finally {
    loading.value = false;
  }
}
async function archive(item: Row) {
  if (
    !confirm(
      `${item.is_active ? "Архивировать" : "Восстановить"} коллекцию «${item.title}»?`,
    )
  )
    return;
  try {
    await request(
      `/admin/collections/${item.id}/${item.is_active ? "archive" : "restore"}`,
      { method: "POST" },
    );
    await load();
  } catch (cause) {
    error.value = (cause as Error).message;
  }
}
onMounted(load);
watch(status, () => {
  offset.value = 0;
  load();
});
function changePage(direction: number) {
  offset.value = Math.max(0, offset.value + direction * size);
  load();
}
</script>
<template>
  <div class="page-head">
    <div>
      <h1>Справочник</h1>
      <p>Постоянные инструкции и стандарты работы</p>
    </div>
    <RouterLink to="/knowledge/new" class="button primary"
      >Новая коллекция</RouterLink
    >
  </div>
  <div class="tabs" aria-label="Состояние коллекций">
    <button
      v-for="tab in [
        { key: 'active', label: 'Действующие' },
        { key: 'archived', label: 'Архив' },
        { key: 'all', label: 'Все' },
      ]"
      :key="tab.key"
      class="tab"
      :class="{ active: status === tab.key }"
      @click="status = tab.key"
    >
      {{ tab.label }}
    </button>
  </div>
  <div v-if="error" class="error-box" role="alert">
    {{ error }} <button class="link" @click="load">Повторить</button>
  </div>
  <div v-if="loading" class="loading">Загружаем справочник…</div>
  <div v-else-if="!error && !items.length" class="empty">
    Пока нет коллекций. Создайте первую, чтобы собрать инструкции команды.
  </div>
  <div v-else-if="!error" class="table-wrap">
    <table class="data-table">
      <thead>
        <tr>
          <th>Коллекция</th>
          <th>Подразделения</th>
          <th>Состояние</th>
          <th class="align-right">Действия</th>
        </tr>
      </thead>
      <tbody>
        <tr v-for="item in items" :key="item.id">
          <td>
            <RouterLink :to="`/knowledge/${item.id}`" class="row-title">{{
              item.title
            }}</RouterLink>
            <div class="row-subtitle">
              {{
                item.published_version
                  ? `Версия ${item.published_version} · `
                  : "Черновик · "
              }}{{ item.subtitle || "Без подзаголовка"
              }}<span
                v-if="!canEditResource(item.subdivision_ids)"
                class="readonly-caption"
                >Общий материал · только просмотр</span
              >
            </div>
          </td>
          <td>{{ item.subdivision_ids?.length || 0 }}</td>
          <td>
            <span
              class="badge"
              :class="item.is_active ? 'positive' : 'negative'"
              >{{ item.is_active ? "Действует" : "Архив" }}</span
            >
          </td>
          <td class="align-right">
            <ActionMenu :label="`Действия: ${item.title}`">
              <RouterLink :to="`/knowledge/${item.id}`" class="link small"
                >Открыть</RouterLink
              ><button
                v-if="canEditResource(item.subdivision_ids)"
                class="link small"
                style="color: var(--negative)"
                @click="archive(item)"
              >
                {{ item.is_active ? "В архив" : "Восстановить" }}
              </button>
            </ActionMenu>
          </td>
        </tr>
      </tbody>
    </table>
  </div>
  <div
    v-if="!loading && !error && (offset || items.length === size)"
    class="pagination"
  >
    <span>{{ offset + 1 }}–{{ offset + items.length }}</span
    ><button class="button small" :disabled="!offset" @click="changePage(-1)">
      Назад</button
    ><button
      class="button small"
      :disabled="items.length < size"
      @click="changePage(1)"
    >
      Далее
    </button>
  </div>
</template>
