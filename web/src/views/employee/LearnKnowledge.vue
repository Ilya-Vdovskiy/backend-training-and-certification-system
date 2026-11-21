<script setup lang="ts">
import { ref } from "vue";
import { RouterLink } from "vue-router";
import { usePreferences } from "../../preferences";
import { usePage } from "../../employee/usePage";
import EmployeeState from "../../employee/EmployeeState.vue";
import EmployeePagination from "../../employee/EmployeePagination.vue";
const { search, page } = usePreferences("learn-knowledge", {
  search: "",
  page: 1,
});
const { items, total, loading, error, load } = usePage(
  "/employee/collections",
  () => ({}),
  search,
  page,
);
</script>
<template>
  <div class="page-head">
    <div>
      <h1>Справочник</h1>
      <p>Инструкции, стандарты и материалы вашей команды</p>
    </div>
  </div>
  <div class="toolbar">
    <input
      v-model="search"
      class="input"
      style="max-width: 440px"
      type="search"
      aria-label="Поиск в справочнике"
      placeholder="Название или содержание"
    /><span v-if="!loading && !error" class="muted small push"
      >Найдено: {{ total }}</span
    >
  </div>
  <EmployeeState :loading="loading" :error="error" @retry="load()"
    ><div v-if="!items.length" class="empty">
      {{
        search
          ? "Материалы не найдены. Измените запрос."
          : "Руководитель пока не добавил доступные вам коллекции."
      }}
    </div>
    <RouterLink
      v-for="item in items"
      :key="item.id"
      :to="`/learn/knowledge/${item.id}`"
      class="learn-knowledge-item"
      ><h2>{{ item.title }}</h2>
      <p>
        {{ item.subtitle || "Материалы для команды"
        }}<span v-if="item.item_count != null">
          · {{ item.item_count }} материалов</span
        >
      </p>
      <p class="small" :class="item.acknowledged_at ? 'muted' : 'danger-text'">
        Версия {{ item.version }} ·
        {{
          item.acknowledged_at
            ? "Ознакомление подтверждено"
            : "Требуется ознакомление"
        }}
      </p>
      <span class="link small">Открыть коллекцию →</span></RouterLink
    ><EmployeePagination :page="page" :total="total" @change="load"
  /></EmployeeState>
</template>
