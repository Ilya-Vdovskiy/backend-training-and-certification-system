<script setup lang="ts">
import { onMounted, reactive, ref } from "vue";
import { useRouter } from "vue-router";
import { clearSession, request, session, type Row } from "../api";
import { theme, toggleTheme } from "../theme";
import { canInstall, installApp, standalone } from "../install";
const router = useRouter();
const loading = ref(true),
  saving = ref(false),
  error = ref(""),
  success = ref(""),
  passwordError = ref(""),
  passwordSaving = ref(false);
const settings = reactive({
  locale: "ru-RU",
  timezone: "Europe/Moscow",
  email_notifications: true,
  in_app_notifications: true,
});
const password = reactive({ current_password: "", new_password: "" });
async function load() {
  loading.value = true;
  error.value = "";
  try {
    if (session.user?.role === "owner")
      Object.assign(settings, await request<Row>("/admin/settings"));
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
    await request("/admin/settings", {
      method: "PATCH",
      body: { ...settings, organization_id: undefined },
    });
    success.value = "Настройки сохранены.";
  } catch (cause) {
    error.value = (cause as Error).message;
  } finally {
    saving.value = false;
  }
}
async function changePassword() {
  passwordSaving.value = true;
  passwordError.value = "";
  try {
    await request("/auth/change-password", {
      method: "POST",
      body: { ...password },
    });
    clearSession();
    await router.replace("/login");
  } catch (cause) {
    passwordError.value = (cause as Error).message;
  } finally {
    passwordSaving.value = false;
    password.current_password = "";
    password.new_password = "";
  }
}
onMounted(load);
</script>
<template>
  <div class="page-head">
    <div>
      <h1>Настройки</h1>
      <p>Параметры организации и вашей учётной записи</p>
    </div>
  </div>
  <div v-if="error" class="error-box" role="alert">
    {{ error }} <button class="link" @click="load">Повторить</button>
  </div>
  <div v-if="success" class="notice-box success-box" role="status">
    {{ success }}
  </div>
  <div v-if="loading" class="loading">Загружаем настройки…</div>
  <template v-else
    ><div v-if="session.user?.role === 'owner'" class="settings-row">
      <div class="settings-label">
        <h2>Регион и время</h2>
        <p>Язык и часовой пояс для дат и уведомлений организации.</p>
      </div>
      <form class="settings-panel" @submit.prevent="save">
        <div class="field">
          <label for="locale">Локаль</label
          ><input
            id="locale"
            v-model="settings.locale"
            class="input"
            placeholder="ru-RU"
            required
          />
        </div>
        <div class="field">
          <label for="timezone">Часовой пояс</label
          ><input
            id="timezone"
            v-model="settings.timezone"
            class="input"
            placeholder="Europe/Moscow"
            required
          /><small class="muted"
            >Название зоны из базы IANA, например Europe/Moscow.</small
          >
        </div>
        <div class="form-actions">
          <button class="button primary" :disabled="saving">
            {{ saving ? "Сохраняем…" : "Сохранить" }}
          </button>
        </div>
      </form>
    </div>
    <div v-if="session.user?.role === 'owner'" class="settings-row">
      <div class="settings-label">
        <h2>Уведомления</h2>
        <p>
          Предпочтения организации. Доставка уведомлений будет доступна после
          подключения отдельного сервиса.
        </p>
      </div>
      <div class="settings-panel">
        <label class="switch-row"
          ><span
            ><strong>Почтовые уведомления</strong
            ><small>Сохранить предпочтение для писем</small></span
          ><input
            v-model="settings.email_notifications"
            type="checkbox"
            aria-label="Почтовые уведомления" /></label
        ><label class="switch-row"
          ><span
            ><strong>Уведомления в приложении</strong
            ><small>Сохранить предпочтение для панели</small></span
          ><input
            v-model="settings.in_app_notifications"
            type="checkbox"
            aria-label="Уведомления в приложении"
        /></label>
        <div class="form-actions">
          <button class="button primary" :disabled="saving" @click="save">
            Сохранить
          </button>
        </div>
      </div>
    </div>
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
    <div v-if="!session.user?.impersonator" class="settings-row">
      <div class="settings-label">
        <h2>Безопасность</h2>
        <p>
          После смены пароля все текущие сеансы завершатся. Войдите с новым
          паролем.
        </p>
      </div>
      <form class="settings-panel" @submit.prevent="changePassword">
        <div v-if="passwordError" class="error-box" role="alert">
          {{ passwordError }}
        </div>
        <div class="field">
          <label for="current-password">Текущий пароль</label
          ><input
            id="current-password"
            v-model="password.current_password"
            class="input"
            type="password"
            autocomplete="current-password"
            required
          />
        </div>
        <div class="field">
          <label for="new-password">Новый пароль</label
          ><input
            id="new-password"
            v-model="password.new_password"
            class="input"
            type="password"
            autocomplete="new-password"
            minlength="12"
            required
          />
        </div>
        <div class="form-actions">
          <button class="button" :disabled="passwordSaving">
            Изменить пароль
          </button>
        </div>
      </form>
    </div></template
  >
</template>
