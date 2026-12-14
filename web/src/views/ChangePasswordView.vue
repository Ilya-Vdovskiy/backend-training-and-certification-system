<script setup lang="ts">
import { reactive, ref } from "vue";
import { useRoute, useRouter } from "vue-router";
import { changeAccountPassword, logout } from "../api";
import { returnPath } from "../navigation";
import { theme, toggleTheme } from "../theme";

const route = useRoute();
const router = useRouter();
const form = reactive({ current: "", next: "", confirmation: "" });
const error = ref("");
const busy = ref(false);

async function submit() {
  if (busy.value) return;
  error.value = "";
  const length = new TextEncoder().encode(form.next).length;
  if (length < 12 || length > 72) {
    error.value = "Длина нового пароля должна быть от 12 до 72 байт.";
    return;
  }
  if (form.current === form.next || form.next !== form.confirmation) {
    error.value = form.current === form.next
      ? "Новый пароль должен отличаться от временного."
      : "Новый пароль и подтверждение не совпадают.";
    return;
  }
  const next = returnPath(route.query.next);
  busy.value = true;
  try {
    await changeAccountPassword(form.current, form.next);
    await router.replace({ path: "/login", query: { next, reason: "password-updated" } });
  } catch (cause) {
    error.value = (cause as Error).message;
  } finally {
    busy.value = false;
    form.current = "";
    form.next = "";
    form.confirmation = "";
  }
}

async function exit() {
  if (busy.value) return;
  busy.value = true;
  try {
    await logout();
    await router.replace("/login");
  } catch (cause) {
    error.value = (cause as Error).message;
  } finally {
    busy.value = false;
  }
}
</script>

<template>
  <main class="login-page password-page">
    <div class="login-main">
      <form class="login-card" @submit.prevent="submit">
        <div class="brand">
          <span class="brand-mark" aria-hidden="true"><i></i><i></i><i></i></span>
          <span>площадка</span>
        </div>
        <h1>Замените временный пароль</h1>
        <p>Задайте личный пароль, затем войдите с ним в свой аккаунт.</p>
        <div v-if="error" class="error-box" role="alert">{{ error }}</div>
        <div class="field">
          <label for="temporary-password">Временный пароль</label>
          <input id="temporary-password" v-model="form.current" class="input" type="password"
            autocomplete="current-password" maxlength="1024" :disabled="busy" required autofocus />
        </div>
        <div class="field">
          <label for="replacement-password">Новый пароль</label>
          <input id="replacement-password" v-model="form.next" class="input" type="password"
            autocomplete="new-password" minlength="12" maxlength="72" aria-describedby="password-length" :disabled="busy" required />
          <small id="password-length" class="muted">От 12 до 72 байт. Кириллица занимает больше места, чем латиница.</small>
        </div>
        <div class="field">
          <label for="repeat-password">Повторите новый пароль</label>
          <input id="repeat-password" v-model="form.confirmation" class="input" type="password"
            autocomplete="new-password" maxlength="72" :disabled="busy" required />
        </div>
        <button class="button primary" :disabled="busy">{{ busy ? "Выполняем…" : "Сохранить пароль" }}</button>
        <div class="login-footer">
          <button type="button" class="text-button" :disabled="busy" @click="exit">Выйти</button>
          <button type="button" class="text-button" @click="toggleTheme">{{ theme === "light" ? "Тёмная тема" : "Светлая тема" }}</button>
        </div>
      </form>
    </div>
  </main>
</template>

<style scoped>
.password-page { display: block; }
.login-main { min-height: 100dvh; }
.brand { margin-bottom: 24px; }
.login-footer { display: flex; flex-wrap: wrap; gap: 16px; }
.login-footer button { min-height: 44px; }
</style>
