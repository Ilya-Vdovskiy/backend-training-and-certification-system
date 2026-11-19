<script setup lang="ts">
import { ref } from "vue";
import { usePreferences } from "../../preferences";
import { usePage } from "../../employee/usePage";
import CourseRow from "../../employee/CourseRow.vue";
import EmployeeState from "../../employee/EmployeeState.vue";
import EmployeePagination from "../../employee/EmployeePagination.vue";
const { tab, search, page } = usePreferences("learn-courses", {
  tab: "all",
  search: "",
  page: 1,
});
const { items, total, loading, error, load } = usePage(
  "/employee/courses",
  () => ({
    status: tab.value === "mandatory" ? "all" : tab.value,
    category: tab.value === "mandatory" ? "mandatory" : "",
  }),
  search,
  page,
);
</script>
<template>
  <div class="page-head">
    <div>
      <h1>Мои курсы</h1>
      <p>Назначенные вам материалы и прогресс обучения</p>
    </div>
  </div>
  <div class="tabs" role="tablist" aria-label="Курсы по статусу">
    <button
      v-for="item in [
        { id: 'all', label: 'Все' },
        { id: 'in_progress', label: 'В процессе' },
        { id: 'completed', label: 'Завершённые' },
        { id: 'mandatory', label: 'Обязательные' },
      ]"
      :key="item.id"
      class="tab"
      role="tab"
      :class="{ active: tab === item.id }"
      :aria-selected="tab === item.id"
      @click="tab = item.id"
    >
      {{ item.label }}
    </button>
  </div>
  <div class="toolbar">
    <input
      v-model="search"
      class="input"
      style="max-width: 420px"
      type="search"
      placeholder="Найти курс"
      aria-label="Поиск курсов"
    /><span v-if="!loading && !error" class="muted small push"
      >Найдено: {{ total }}</span
    >
  </div>
  <EmployeeState :loading="loading" :error="error" @retry="load()"
    ><div v-if="!items.length" class="empty">
      {{
        search
          ? "Ничего не найдено. Измените запрос."
          : "Курсов в этом разделе пока нет."
      }}
    </div>
    <CourseRow
      v-for="course in items"
      :key="course.id"
      :course="course" /><EmployeePagination
      :page="page"
      :total="total"
      @change="load"
  /></EmployeeState>
</template>
