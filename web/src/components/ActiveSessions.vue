<script setup lang="ts">
import { onMounted, ref } from "vue";
import { useRouter } from "vue-router";
import { clearSession, request, session } from "../api";

type SessionInfo = {
  id: string;
  device_label: string;
  created_at: string;
  last_seen_at: string;
  expires_at: string;
  current: boolean;
  delegated: boolean;
};

const router = useRouter();
const items = ref<SessionInfo[]>([]);
const loading = ref(true);
const busy = ref(false);
const error = ref("");
const success = ref("");
const date = (value: string) => new Date(value).toLocaleString("ru-RU");

async function load() {
  loading.value = true;
  error.value = "";
  try {
    items.value = await request<SessionInfo[]>("/auth/sessions");
  } catch (cause) {
    error.value = (cause as Error).message;
  } finally {
    loading.value = false;
  }
}

async function revoke(target: SessionInfo | "others" | "all") {
  if (busy.value) return;
  const exits = target === "all" || (typeof target === "object" && target.current);
  const question = typeof target === "object"
    ? target.current ? "Завершить сеанс на этом устройстве? Потребуется войти снова." : "Завершить выбранный сеанс?"
    : target === "others" ? "Завершить все другие сеансы?" : "Завершить все сеансы? Потребуется войти снова.";
  if (!confirm(question)) return;

  busy.value = true;
  error.value = "";
  success.value = "";
  try {
    if (typeof target === "string") {
      await request("/auth/sessions/revoke", { method: "POST", body: { scope: target } });
    } else {
      await request(`/auth/sessions/${target.id}`, { method: "DELETE" });
    }
    if (exits) {
      clearSession();
      await router.replace({ path: "/login", query: { next: "/settings" } });
    } else {
      success.value = "Сеансы завершены.";
      await load();
    }
  } catch (cause) {
    error.value = (cause as Error).message;
  } finally {
    busy.value = false;
  }
}

onMounted(() => {
  if (!session.user?.impersonator) void load();
});
</script>

<template>
  <section class="settings-row">
    <div class="settings-label">
      <h2>Активные сеансы</h2>
      <p>Посмотрите, с каких устройств открыт ваш аккаунт, и завершите ненужные сеансы.</p>
    </div>
    <div class="settings-panel">
      <p v-if="session.user?.impersonator" class="muted">
        Для управления сеансами вернитесь в свой аккаунт на платформе.
      </p>
      <template v-else>
        <div v-if="error" class="error-box" role="alert">
          {{ error }} <button class="link" @click="load">Повторить</button>
        </div>
        <div v-if="success" class="notice-box success-box" role="status">{{ success }}</div>
        <p v-if="loading && !items.length" class="loading" role="status">Загружаем сеансы…</p>
        <p v-else-if="!items.length && !error" class="muted">Активных сеансов нет.</p>
        <div v-for="item in items" :key="item.id" class="session-row">
          <div>
            <strong>{{ item.current ? "Это устройство" : item.device_label }}</strong>
            <p v-if="item.current" class="muted device-label">{{ item.device_label }}</p>
            <p class="muted">
              {{ item.delegated ? "Доступ от имени руководителя · " : "" }}
              Вход {{ date(item.created_at) }}
            </p>
            <p class="muted">Последняя активность {{ date(item.last_seen_at) }} · До {{ date(item.expires_at) }}</p>
          </div>
          <button class="text-button" :disabled="busy || loading" @click="revoke(item)">Завершить</button>
        </div>
        <div v-if="items.length" class="form-actions">
          <button class="button small" :disabled="busy || loading || !items.some((item) => !item.current)" @click="revoke('others')">
            Завершить другие
          </button>
          <button class="button small" :disabled="busy || loading" @click="revoke('all')">Завершить все</button>
        </div>
      </template>
    </div>
  </section>
</template>

<style scoped>
.session-row {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 16px;
  padding: 12px 0;
  border-bottom: 1px solid var(--border);
}
.session-row p { margin: 4px 0 0; font-size: 13px; }
.device-label { overflow-wrap: anywhere; }
.session-row button { flex-shrink: 0; }
@media (max-width: 640px) {
  .session-row { flex-direction: column; gap: 4px; }
  .session-row button, .form-actions button { min-height: 44px; }
}
</style>
