<script setup lang="ts">
import { onMounted, ref } from "vue";
import { RouterLink } from "vue-router";
import { request, query, type Row, type List } from "../../api";
import { usePreferences } from "../../preferences";
import { date } from "../../employee/helpers";
import EmployeeState from "../../employee/EmployeeState.vue";
const items = ref<Row[]>([]),
  total = ref(0),
  loading = ref(true),
  error = ref("");
const { offset } = usePreferences("manual-reviews", { offset: 0 });
async function load() {
  loading.value = true;
  error.value = "";
  try {
    const result = await request<List>(
      `/admin/learning/reviews${query({ limit: 50, offset: offset.value })}`,
    );
    items.value = result.items;
    total.value = result.total || 0;
    if (!items.value.length && offset.value) {
      offset.value = 0;
      await load();
    }
  } catch (cause) {
    error.value = (cause as Error).message;
  } finally {
    loading.value = false;
  }
}
function page(direction: number) {
  offset.value = Math.max(0, offset.value + direction * 50);
  load();
}
onMounted(load);
</script>
<template>
  <div class="page-head">
    <div>
      <h1>Проверка ответов</h1>
      <p>Свободные ответы сотрудников, ожидающие вашей оценки</p>
    </div>
    <button class="button" type="button" :disabled="loading" @click="load">
      Обновить
    </button>
  </div>
  <EmployeeState :loading="loading" :error="error" @retry="load"
    ><div v-if="!items.length" class="empty">
      Все отправленные ответы проверены.
    </div>
    <div v-else class="table-wrap">
      <table class="data-table">
        <thead>
          <tr>
            <th>Сотрудник</th>
            <th>Тест</th>
            <th>Отправлен</th>
            <th class="align-right">Действие</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="item in items" :key="item.id">
            <td class="row-title">{{ item.employee_name }}</td>
            <td>
              {{ item.exam_title || item.title }}
              <div class="row-subtitle">Попытка {{ item.attempt_number }}</div>
            </td>
            <td>{{ date(item.submitted_at || item.finished_at, true) }}</td>
            <td class="align-right">
              <RouterLink :to="`/reviews/${item.id}`" class="button small"
                >Проверить</RouterLink
              >
            </td>
          </tr>
        </tbody>
      </table>
    </div>
    <div v-if="total > 50" class="pagination">
      <span
        >{{ offset + 1 }}–{{ Math.min(offset + items.length, total) }} из
        {{ total }}</span
      ><button
        class="button small"
        type="button"
        :disabled="!offset"
        @click="page(-1)"
      >
        Назад</button
      ><button
        class="button small"
        type="button"
        :disabled="offset + 50 >= total"
        @click="page(1)"
      >
        Далее
      </button>
    </div></EmployeeState
  >
</template>
