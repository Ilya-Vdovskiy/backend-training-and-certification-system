<script setup lang="ts">
import { onMounted, ref } from "vue";
import { request, session, type Row } from "../api";
import AccountCredentials from "../components/AccountCredentials.vue";
import ActiveSessions from "../components/ActiveSessions.vue";
import { theme, toggleTheme } from "../theme";
import { canInstall, installApp, standalone } from "../install";
const loading = ref(true), saving = ref(false), error = ref(""), success = ref("");
const timezone = ref<string | null>(null);
const timezones = [
  ["UTC", "Мировое время (UTC)"],
  ["Europe/Kaliningrad", "Калининград (UTC+2)"],
  ["Europe/Moscow", "Москва, Санкт-Петербург (UTC+3)"],
  ["Europe/Samara", "Самара, Ижевск (UTC+4)"],
  ["Asia/Yekaterinburg", "Екатеринбург, Уфа (UTC+5)"],
  ["Asia/Omsk", "Омск (UTC+6)"],
  ["Asia/Novosibirsk", "Новосибирск, Красноярск (UTC+7)"],
  ["Asia/Irkutsk", "Иркутск, Улан-Удэ (UTC+8)"],
  ["Asia/Yakutsk", "Якутск, Чита (UTC+9)"],
  ["Asia/Vladivostok", "Владивосток, Хабаровск (UTC+10)"],
  ["Asia/Magadan", "Магадан, Южно-Сахалинск (UTC+11)"],
  ["Asia/Kamchatka", "Петропавловск-Камчатский, Анадырь (UTC+12)"],
  ["Europe/Minsk", "Минск"],
  ["Asia/Almaty", "Алматы, Астана"],
  ["Asia/Tashkent", "Ташкент"],
  ["Asia/Yerevan", "Ереван"],
  ["Asia/Tbilisi", "Тбилиси"],
  ["Asia/Baku", "Баку"],
];
async function load() {
  loading.value = true;
  error.value = "";
  try {
    if (session.user?.role === "owner") {
      const current = await request<Row>("/admin/settings");
      timezone.value = current.timezone;
    }
  } catch (cause) {
    error.value = (cause as Error).message;
  } finally {
    loading.value = false;
  }
}
async function save() {
  saving.value = true;
  error.value = "";
  success.value = "";
  try {
    const updated = await request<Row>("/admin/settings", {
      method: "PATCH",
      body: { timezone: timezone.value },
    });
    if (session.user) session.user.timezone = updated.timezone;
    success.value = "Настройки сохранены.";
  } catch (cause) {
    error.value = (cause as Error).message;
  } finally {
    saving.value = false;
  }
}
onMounted(load);
</script>
<template>
  <div class="page-head">
    <div>
      <h1>Настройки</h1>
      <p>{{ session.user?.role === "owner" ? "Часовой пояс организации и настройки аккаунта" : "Настройки аккаунта и приложения" }}</p>
    </div>
  </div>
  <div v-if="error" class="error-box" role="alert">
    {{ error }} <button class="link" @click="load">Повторить</button>
  </div>
  <div v-if="success" class="notice-box success-box" role="status">
    {{ success }}
  </div>
  <div v-if="loading" class="loading">Загружаем настройки…</div>
  <template v-else>
    <div v-if="session.user?.role === 'owner' && timezone !== null" class="settings-row">
      <div class="settings-label">
        <h2>Время организации</h2>
        <p>Используется для сроков обучения.</p>
      </div>
      <form class="settings-panel" @submit.prevent="save">
        <div class="field">
          <label for="timezone">Часовой пояс</label>
          <select id="timezone" v-model="timezone" class="input" required>
            <option v-if="!timezones.some(([zone]) => zone === timezone)" :value="timezone">
              {{ timezone.split("/").at(-1)?.replaceAll("_", " ") }} (текущий)
            </option>
            <option v-for="[zone, label] in timezones" :key="zone" :value="zone">{{ label }}</option>
          </select>
        </div>
        <div class="form-actions">
          <button class="button primary" :disabled="saving">
            {{ saving ? "Сохраняем…" : "Сохранить" }}
          </button>
        </div>
      </form>
    </div>
    <ActiveSessions />
    <AccountCredentials next="/settings" />
    <div class="settings-row">
      <div class="settings-label">
        <h2>Внешний вид и установка</h2>
        <p>
          Тема применяется на всех экранах. Приложение можно установить на
          телефон с домашнего экрана браузера.
        </p>
      </div>
      <div class="settings-panel">
        <div class="switch-row">
          <span
            ><strong>Тема интерфейса</strong
            ><small>{{ theme === "light" ? "Светлая" : "Тёмная" }}</small></span
          ><button class="button small" @click="toggleTheme">
            Переключить
          </button>
        </div>
        <div class="switch-row">
          <span
            ><strong>Приложение на устройстве</strong
            ><small>{{
              standalone
                ? "Установлено"
                : "Доступно через меню браузера «Добавить на главный экран»"
            }}</small></span
          ><button v-if="canInstall" class="button small" @click="installApp">
            Установить
          </button>
        </div>
      </div>
    </div>
  </template>
</template>
