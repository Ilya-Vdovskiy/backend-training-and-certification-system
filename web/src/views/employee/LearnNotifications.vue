<script setup lang="ts">
import { ref } from "vue";
import { RouterLink, useRouter } from "vue-router";
import { request, type Row } from "../../api";
import { usePage } from "../../employee/usePage";
import { date, notificationPath } from "../../employee/helpers";
import EmployeeState from "../../employee/EmployeeState.vue";
import EmployeePagination from "../../employee/EmployeePagination.vue";
const router = useRouter(),
  { items, total, page, loading, error, load } = usePage(
    "/employee/notifications",
  ),
  saving = ref(false),
  actionError = ref("");
async function read(item: Row) {
  if (saving.value) return;
  saving.value = true;
  actionError.value = "";
  try {
    if (!item.read_at)
      await request(
        `/employee/notifications/${encodeURIComponent(item.id)}/read`,
        { method: "POST" },
      );
    await router.push(notificationPath(item));
  } catch (cause) {
    actionError.value = (cause as Error).message;
  } finally {
    saving.value = false;
  }
}
async function readAll() {
  saving.value = true;
  actionError.value = "";
  try {
    await request("/employee/notifications/read-all", { method: "POST" });
    await load();
  } catch (cause) {
    actionError.value = (cause as Error).message;
  } finally {
    saving.value = false;
  }
}
</script>
<template>
  <div class="page-head">
    <div>
      <h1>Уведомления</h1>
      <p>Назначения, сроки и результаты обучения</p>
    </div>
    <button
      class="button"
      type="button"
      :disabled="saving || loading || total === 0"
      @click="readAll"
    >
      Прочитать все
    </button>
  </div>
  <div v-if="actionError" class="error-box" role="alert">{{ actionError }}</div>
  <EmployeeState :loading="loading" :error="error" @retry="load()"
    ><div v-if="!items.length" class="empty">Событий пока нет.</div>
    <article v-for="item in items" :key="item.id" class="learn-notice">
      <span
        v-if="!item.read_at"
        class="learn-unread-dot"
        aria-label="Не прочитано"
      ></span>
      <div class="learn-notice-body">
        <div class="learn-notice-head">
          <RouterLink
            :to="notificationPath(item)"
            class="row-title"
            :aria-disabled="saving"
            @click.prevent="read(item)"
            >{{ item.title }}</RouterLink
          ><time class="muted small" :datetime="item.created_at">{{
            date(item.created_at, true)
          }}</time>
        </div>
        <p>{{ item.body }}</p>
        <button
          class="link small"
          type="button"
          :disabled="saving"
          @click="read(item)"
        >
          Открыть →
        </button>
      </div>
    </article>
    <EmployeePagination :page="page" :total="total" @change="load"
  /></EmployeeState>
</template>
