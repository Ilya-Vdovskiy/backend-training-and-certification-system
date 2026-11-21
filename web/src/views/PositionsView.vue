<script setup lang="ts">
import { onMounted, ref } from "vue";
import WorkforceManager from "../components/WorkforceManager.vue";
import { allRows, request, type Row, type List, rows } from "../api";
import { personName } from "../workforce";
const members = ref<Row[]>([]),
  positions = ref<Row[]>([]),
  error = ref(""),
  notice = ref(""),
  saving = ref(""),
  offset = ref(0),
  total = ref(0);
async function load() {
  try {
    const [m, p] = await Promise.all([
      request<List>(
        `/admin/position-memberships?limit=50&offset=${offset.value}`,
      ),
      allRows("/admin/positions"),
    ]);
    members.value = rows(m);
    total.value = m.total ?? members.value.length;
    positions.value = p.filter((x) => x.is_active);
  } catch (cause) {
    error.value = (cause as Error).message;
  }
}
async function assign(row: Row) {
  saving.value = row.user_id;
  error.value = "";
  try {
    await request("/admin/position-memberships", {
      method: "PUT",
      body: { user_id: row.user_id, position_id: row.position_id },
    });
    notice.value =
      "Должность назначена. Подходящие программы появятся после обработки правил.";
    await load();
  } catch (cause) {
    error.value = (cause as Error).message;
  } finally {
    saving.value = "";
  }
}
onMounted(load);
</script>
<template>
  <WorkforceManager kind="positions" />
  <section class="learn-section">
    <div class="page-head">
      <div>
        <h2>Должности сотрудников</h2>
        <p>
          Одна основная должность; результаты прежней должности сохраняются.
        </p>
      </div>
      <button class="button" @click="load">Обновить должности</button>
    </div>
    <div v-if="error" class="error-box" role="alert">{{ error }}</div>
    <div v-if="notice" class="notice-box success-box" role="status">
      {{ notice }}
    </div>
    <div v-if="!members.length" class="empty">
      Сотрудников в доступных подразделениях пока нет.
    </div>
    <div v-else class="table-wrap">
      <table class="data-table">
        <thead>
          <tr>
            <th>Сотрудник</th>
            <th>Должность</th>
            <th class="align-right">Действие</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="row in members" :key="row.user_id">
            <td>{{ personName(row) }}</td>
            <td>
              <select
                v-model="row.position_id"
                :aria-label="`Должность: ${row.name}`"
              >
                <option :value="null">Не назначена</option>
                <option v-for="p in positions" :key="p.id" :value="p.id">
                  {{ p.name }}
                </option>
              </select>
            </td>
            <td class="align-right">
              <button
                class="button small"
                :disabled="!row.position_id || saving === row.user_id"
                @click="assign(row)"
              >
                {{ saving === row.user_id ? "Сохраняем…" : "Назначить" }}
              </button>
            </td>
          </tr>
        </tbody>
      </table>
    </div>
    <div v-if="total > 50" class="pagination">
      <span>{{ offset + 1 }}–{{ offset + members.length }} из {{ total }}</span
      ><button
        class="button small"
        :disabled="!offset"
        @click="
          offset -= 50;
          load();
        "
      >
        Назад</button
      ><button
        class="button small"
        :disabled="offset + 50 >= total"
        @click="
          offset += 50;
          load();
        "
      >
        Далее
      </button>
    </div>
  </section>
</template>
