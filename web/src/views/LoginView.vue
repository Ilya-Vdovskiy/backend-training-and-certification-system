<script setup lang="ts">
import { ref } from "vue";
import { useRoute, useRouter } from "vue-router";
import { login, restoreSession, session } from "../api";
import { theme, toggleTheme } from "../theme";
const route = useRoute(),
  router = useRouter();
const username = ref(""),
  password = ref(""),
  loading = ref(false),
  error = ref(session.restoreError),
  showPassword = ref(false);
function nextPath() {
  return typeof route.query.next === "string" &&
    route.query.next.startsWith("/") &&
    !route.query.next.startsWith("//")
    ? route.query.next
    : "/";
}
async function retryRestore() {
  if (loading.value) return;
  loading.value = true;
  error.value = "";
  try {
    await restoreSession();
    if (session.user) await router.replace(nextPath());
    else error.value = "Сеанс завершён. Войдите снова.";
  } catch (cause) {
    error.value = (cause as Error).message;
  } finally {
    loading.value = false;
  }
}
async function submit() {
  if (loading.value) return;
  loading.value = true;
  error.value = "";
  try {
    await login(username.value.trim(), password.value);
    await router.replace(nextPath());
  } catch (cause) {
    error.value = (cause as Error).message;
  } finally {
    loading.value = false;
    password.value = "";
  }
}
</script>
<template>
  <div class="login-page">
    <aside class="login-aside">
      <div class="brand">
        <span class="brand-mark" aria-hidden="true"><i></i><i></i><i></i></span
        ><span>площадка</span>
      </div>
      <div>
        <div class="login-line"></div>
        <div class="login-statement">
          Знания команды.<br />Порядок в работе.
        </div>
        <p class="muted" style="max-width: 350px; margin-top: 20px">
          Курсы, аттестация и развитие сотрудников в одном рабочем пространстве.
        </p>
      </div>
      <small>Обучение команды · {{ new Date().getFullYear() }}</small>
    </aside>
    <main class="login-main">
      <form class="login-card" @submit.prevent="submit">
        <h1>Войти в Площадку</h1>
        <p>Используйте учётную запись вашей организации.</p>
        <div
          v-if="
            route.query.reason === 'profile-updated' ||
            route.query.reason === 'password-updated'
          "
          class="notice-box success-box"
          role="status"
        >
          {{
            route.query.reason === "profile-updated"
              ? "Контакты сохранены. Войдите снова, чтобы продолжить."
              : "Пароль изменён. Войдите с новым паролем."
          }}
        </div>
        <div v-if="error" class="error-box" role="alert">{{ error }}</div>
        <button
          v-if="session.restoreError"
          type="button"
          class="text-button"
          :disabled="loading"
          @click="retryRestore"
        >
          Повторить восстановление сеанса
        </button>
        <div class="field">
          <label for="login">Логин</label
          ><input
            id="login"
            v-model="username"
            class="input"
            autocomplete="username"
            required
            autofocus
          />
        </div>
        <div class="field">
          <label for="password">Пароль</label
          ><input
            id="password"
            v-model="password"
            class="input"
            :type="showPassword ? 'text' : 'password'"
            autocomplete="current-password"
            required
          />
        </div>
        <label class="inline-check"
          ><input v-model="showPassword" type="checkbox" />Показать
          пароль</label
        ><button class="button primary" type="submit" :disabled="loading">
          {{ loading ? "Входим…" : "Войти" }}
        </button>
        <div class="login-footer">
          Доступ выдаёт администратор вашей организации.
          <button type="button" class="text-button" @click="toggleTheme">
            {{ theme === "light" ? "Тёмная тема" : "Светлая тема" }}
          </button>
        </div>
      </form>
    </main>
  </div>
</template>
