<script setup lang="ts">
import { reactive, ref } from "vue";
import { useRouter } from "vue-router";
import { changeAccountLogin, changeAccountPassword, session } from "../api";

const props = defineProps<{ next: string }>();
const router = useRouter();
const login = reactive({ name: "", password: "", error: "", saving: false });
const password = reactive({ current: "", next: "", error: "", saving: false });
const changing = ref(false);

async function updateLogin() {
  if (changing.value) return;
  login.error = "";
  const next = login.name.trim().toLowerCase();
  if (!/^[a-z0-9_.@+-]{3,100}$/.test(next)) {
    login.error = "Проверьте длину и символы нового логина.";
    return;
  }
  if (next === session.user?.login?.toLowerCase()) {
    login.error = "Укажите новый логин.";
    return;
  }
  changing.value = login.saving = true;
  try {
    await changeAccountLogin(next, login.password);
    await router.replace({ path: "/login", query: { reason: "login-updated", next: props.next } });
  } catch (error) {
    login.error = (error as Error).message;
  } finally {
    changing.value = login.saving = false;
    login.password = "";
  }
}

async function updatePassword() {
  if (changing.value) return;
  password.error = "";
  if (new TextEncoder().encode(password.next).length > 72) {
    password.error = "Пароль слишком длинный. Сократите его.";
    return;
  }
  changing.value = password.saving = true;
  try {
    await changeAccountPassword(password.current, password.next);
    await router.replace({ path: "/login", query: { reason: "password-updated", next: props.next } });
  } catch (error) {
    password.error = (error as Error).message;
  } finally {
    changing.value = password.saving = false;
    password.current = "";
    password.next = "";
  }
}
</script>

<template>
  <template v-if="!session.user?.impersonator">
    <section v-if="!session.user?.must_change_password" class="settings-row">
      <div class="settings-label">
        <h2>Логин</h2>
        <p>Текущий логин: <strong>{{ session.user?.login }}</strong></p>
        <p>После смены логина нужно войти заново на всех устройствах.</p>
      </div>
      <form class="settings-panel" @submit.prevent="updateLogin">
        <div v-if="login.error" class="error-box" role="alert">{{ login.error }}</div>
        <div class="field">
          <label for="account-login-new">Новый логин</label>
          <input id="account-login-new" v-model="login.name" class="input" autocomplete="off"
            minlength="3" maxlength="100" aria-describedby="account-login-help" required />
          <small id="account-login-help" class="muted">От 3 символов. Латинские буквы, цифры и символы . _ @ + -</small>
        </div>
        <div class="field">
          <label for="account-login-password">Текущий пароль</label>
          <input id="account-login-password" v-model="login.password" class="input"
            type="password" autocomplete="current-password" required />
        </div>
        <div class="form-actions"><button class="button" :disabled="changing">
          {{ login.saving ? "Сохраняем…" : "Изменить логин" }}
        </button></div>
      </form>
    </section>
    <section class="settings-row">
      <div class="settings-label">
        <h2>Пароль</h2>
        <p>После смены пароля нужно войти заново на всех устройствах.</p>
      </div>
      <form class="settings-panel" @submit.prevent="updatePassword">
        <div v-if="password.error" class="error-box" role="alert">{{ password.error }}</div>
        <div class="field">
          <label for="account-password-current">Текущий пароль</label>
          <input id="account-password-current" v-model="password.current" class="input"
            type="password" autocomplete="current-password" required />
        </div>
        <div class="field">
          <label for="account-password-new">Новый пароль</label>
          <input id="account-password-new" v-model="password.next" class="input"
            type="password" autocomplete="new-password" minlength="12" maxlength="72"
            aria-describedby="account-password-help" required />
          <small id="account-password-help" class="muted">Используйте уникальный пароль от 12 символов.</small>
        </div>
        <div class="form-actions"><button class="button" :disabled="changing">
          {{ password.saving ? "Сохраняем…" : "Изменить пароль" }}
        </button></div>
      </form>
    </section>
  </template>
</template>
