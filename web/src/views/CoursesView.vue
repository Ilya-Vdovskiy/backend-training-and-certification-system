<script setup lang="ts">
import { computed, onMounted, ref, watch } from "vue";
import { RouterLink, useRouter } from "vue-router";
import { ApiError, canEditResource, request, allRows, type Row } from "../api";
import ActionMenu from "../components/ActionMenu.vue";
import { usePreferences } from "../preferences";
const router = useRouter();
async function cloneCourse(item: Row, independent: boolean) {
  try {
    const result = await request<Row>(
      `/admin/courses/${item.id}/${independent ? "copy" : "revision"}`,
      { method: "POST", body: {} },
    );
    await router.push(`/courses/${result.id}`);
  } catch (cause) {
    error.value = (cause as Error).message;
  }
}
const items = ref<Row[]>([]),
  loading = ref(true),
  error = ref("");
const { status, offset } = usePreferences("courses", { status: "", offset: 0 });
const filtered = computed(() =>
  status.value
    ? items.value.filter((item) => item.status === status.value)
    : items.value,
);
const size = 50;
const visible = computed(() =>
  filtered.value.slice(offset.value, offset.value + size),
);
async function load() {
  loading.value = true;
  error.value = "";
  try {
    items.value = await allRows("/admin/courses?status=all");
    if (offset.value >= filtered.value.length) offset.value = 0;
  } catch (cause) {
    error.value = (cause as Error).message;
  } finally {
    loading.value = false;
  }
}
async function action(item: Row, verb: "publish" | "archive" | "restore") {
  if (verb === "archive" && !confirm(`Архивировать курс «${item.title}»?`))
    return;
  try {
    await request(`/admin/courses/${item.id}/${verb}`, { method: "POST" });
    await load();
  } catch (cause) {
    error.value =
      cause instanceof ApiError && cause.status === 409 && verb === "archive"
        ? "Курс используется в активном обучении. Сначала завершите или отмените назначения и незавершённые попытки тестов."
        : (cause as Error).message;
  }
}
async function remove(item: Row) {
  if (
    !confirm(
      `Удалить курс «${item.title}» безвозвратно? Связанные неиспользуемые тесты также будут удалены. Если курс уже использовался в обучении, его история будет сохранена и удаление не выполнится.`,
    )
  )
    return;
  try {
    await request(`/admin/courses/${item.id}`, { method: "DELETE" });
    await load();
  } catch (cause) {
    error.value =
      cause instanceof ApiError && cause.status === 409
        ? "Курс связан с назначениями или историей обучения. Удаление заблокировано, чтобы сохранить результаты сотрудников."
        : (cause as Error).message;
  }
}
function changePage(direction: number) {
  offset.value = Math.max(0, offset.value + direction * size);
}
onMounted(load);
watch(status, () => {
  offset.value = 0;
});
</script>
<template>
  <div class="page-head">
    <div>
      <h1>Курсы</h1>
      <p>Материалы для подготовки команды</p>
    </div>
    <RouterLink to="/courses/new" class="button primary">Новый курс</RouterLink>
  </div>
  <div class="tabs" role="tablist" aria-label="Статус курсов">
    <button
      v-for="tab in [
        { key: '', label: 'Все' },
        { key: 'draft', label: 'Черновики' },
        { key: 'published', label: 'Опубликованные' },
        { key: 'archived', label: 'Архив' },
      ]"
      :key="tab.key"
      class="tab"
      :class="{ active: status === tab.key }"
      @click="status = tab.key"
    >
      {{ tab.label }}
    </button>
  </div>
  <div v-if="error" class="error-box" role="alert" style="margin-top: 20px">
    {{ error }} <button class="link" @click="load">Повторить</button>
  </div>
  <div v-if="loading" class="loading">Загружаем курсы…</div>
  <div v-else-if="!error && !filtered.length" class="empty">
    Курсов с таким статусом пока нет.
  </div>
  <div v-else-if="!error" class="table-wrap">
    <table class="data-table">
      <thead>
        <tr>
          <th>Курс</th>
          <th>Категория</th>
          <th>Длительность</th>
          <th>Статус</th>
          <th class="align-right">Действия</th>
        </tr>
      </thead>
      <tbody>
        <tr v-for="item in visible" :key="item.id">
          <td>
            <RouterLink class="row-title" :to="`/courses/${item.id}`">{{
              item.title
            }}</RouterLink>
            <div class="row-subtitle">
              Версия {{ item.version || 1 }} ·
              {{ item.description || "Без описания"
              }}<span
                v-if="!canEditResource(item.subdivision_ids)"
                class="readonly-caption"
                >Общий материал · только просмотр</span
              >
            </div>
          </td>
          <td>
            {{
              item.category === "mandatory"
                ? "Обязательный"
                : item.category === "urgent"
                  ? "Срочный"
                  : "Дополнительный"
            }}
          </td>
          <td class="numeric">
            {{ item.duration ? `${item.duration} мин` : "—" }}
          </td>
          <td>
            <span
              class="badge"
              :class="
                item.status === 'published'
                  ? 'positive'
                  : item.status === 'archived'
                    ? 'negative'
                    : ''
              "
              >{{
                item.status === "published"
                  ? "Опубликован"
                  : item.status === "archived"
                    ? "Архив"
                    : "Черновик"
              }}</span
            >
          </td>
          <td class="align-right">
            <ActionMenu :label="`Действия: ${item.title}`">
              <RouterLink :to="`/courses/${item.id}`" class="link small"
                >Открыть</RouterLink
              ><button
                v-if="
                  canEditResource(item.subdivision_ids) &&
                  item.status !== 'draft'
                "
                @click="cloneCourse(item, false)"
              >
                Новая версия</button
              ><button
                v-if="canEditResource(item.subdivision_ids)"
                @click="cloneCourse(item, true)"
              >
                Копировать курс</button
              ><RouterLink
                v-if="
                  canEditResource(item.subdivision_ids) &&
                  item.status === 'published'
                "
                :to="`/assignments?new=1&course_id=${item.id}&content_type=course`"
                >Назначить версию {{ item.version || 1 }}</RouterLink
              ><button
                v-if="
                  canEditResource(item.subdivision_ids) &&
                  item.status === 'draft'
                "
                class="link small"
                @click="action(item, 'publish')"
              >
                Опубликовать</button
              ><button
                v-if="
                  canEditResource(item.subdivision_ids) &&
                  item.status !== 'archived'
                "
                class="link small"
                style="color: var(--negative)"
                @click="action(item, 'archive')"
              >
                Архив
              </button>
              <button
                v-if="
                  canEditResource(item.subdivision_ids) &&
                  item.status === 'archived'
                "
                type="button"
                @click="action(item, 'restore')"
              >
                Восстановить
              </button>
              <button
                v-if="canEditResource(item.subdivision_ids)"
                type="button"
                class="danger-text"
                @click="remove(item)"
              >
                Удалить курс
              </button>
            </ActionMenu>
          </td>
        </tr>
      </tbody>
    </table>
  </div>
  <div v-if="!loading && !error && filtered.length > size" class="pagination">
    <span
      >{{ offset + 1 }}–{{ offset + visible.length }} из
      {{ filtered.length }}</span
    ><button class="button small" :disabled="!offset" @click="changePage(-1)">
      Назад</button
    ><button
      class="button small"
      :disabled="offset + size >= filtered.length"
      @click="changePage(1)"
    >
      Далее
    </button>
  </div>
</template>
