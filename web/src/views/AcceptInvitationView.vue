<script setup lang="ts">
import { onMounted, ref, watch } from "vue";
import { RouterLink, useRoute, useRouter } from "vue-router";
import { ApiError, logout, request, session, type Row } from "../api";
import { theme, toggleTheme } from "../theme";
const route = useRoute(), router = useRouter();
let token = "";
let revision = 0;
const invitation = ref<Row | null>(null), loading = ref(true), saving = ref(false), accepted = ref(false), error = ref(""), password = ref(""), repeated = ref("");
async function inspect(hash: string) {
  const version = ++revision;
  token = new URLSearchParams(hash.slice(1)).get("token") || "";
  const requestedToken = token;
  loading.value = true; error.value = "";
  saving.value = false; accepted.value = false; invitation.value = null;
  password.value = ""; repeated.value = "";
  try {
    if (hash) await router.replace({ path: "/invite", query: route.query });
    if (!requestedToken) throw new Error("Откройте полную ссылку приглашения, которую передал администратор.");
    const result = await request("/auth/invitations/inspect", {
      method: "POST", body: { token: requestedToken },
    });
    if (version === revision) invitation.value = result;
  } catch (cause) {
    if (version === revision) error.value = invitationError(cause);
  } finally { if (version === revision) loading.value = false; }
}
function invitationError(cause: unknown) {
  return cause instanceof ApiError && cause.status === 410
    ? "Приглашение недоступно или срок действия истёк. Попросите администратора выдать новую ссылку."
    : (cause as Error).message;
}
async function accept() {
  if (saving.value || !token || !invitation.value) return;
  if (password.value !== repeated.value) { error.value = "Пароли не совпадают."; return; }
  const bytes = new TextEncoder().encode(password.value).length;
  if (bytes < 12 || bytes > 72) { error.value = "Длина пароля должна быть от 12 до 72 байт."; return; }
  const version = revision;
  saving.value = true; error.value = "";
  try {
    await request("/auth/invitations/accept", { method: "POST", body: { token, new_password: password.value } });
    if (version === revision) { accepted.value = true; token = ""; }
  } catch (cause) {
    if (version === revision) error.value = invitationError(cause);
  } finally {
    if (version === revision) { saving.value = false; password.value = ""; repeated.value = ""; }
  }
}
async function switchToLogin() {
  if (saving.value) return;
  saving.value = true;
  try {
    if (session.user) await logout();
    await router.replace("/login");
  } catch (cause) {
    error.value = (cause as Error).message;
  } finally { saving.value = false; }
}
onMounted(() => inspect(route.hash));
watch(() => route.hash, (hash) => { if (hash) inspect(hash); });
</script>
<template>
  <main class="login-page invite-page"><div class="login-main"><div class="login-card"><div class="brand"><span class="brand-mark" aria-hidden="true"><i></i><i></i><i></i></span><span>площадка</span></div><h1>{{ accepted ? "Пароль установлен" : "Приглашение в команду" }}</h1><p v-if="accepted">Войдите с логином, который выдал администратор, и вашим новым паролем.</p><p v-else-if="invitation">{{ invitation.organization_name }} · Ссылка действует до {{ new Date(invitation.expires_at).toLocaleString("ru-RU") }}</p><p v-else>Создайте личный пароль для входа в Площадку.</p>
    <div v-if="loading" class="loading" role="status">Проверяем приглашение…</div><div v-if="error" class="error-box" role="alert">{{ error }}</div><button v-if="accepted" type="button" class="button primary" :disabled="saving" @click="switchToLogin">{{ session.user ? "Сменить аккаунт и войти" : "Перейти ко входу" }}</button>
    <form v-else-if="invitation" @submit.prevent="accept"><div class="field"><label for="invite-password">Ваш новый пароль</label><input id="invite-password" v-model="password" class="input" type="password" autocomplete="new-password" minlength="12" maxlength="72" aria-describedby="invite-password-help" required /><small id="invite-password-help" class="muted">От 12 до 72 байт. Для кириллицы верхний предел — примерно 36 букв.</small></div><div class="field"><label for="invite-password-repeat">Повторите пароль</label><input id="invite-password-repeat" v-model="repeated" class="input" type="password" autocomplete="new-password" required /></div><button class="button primary" :disabled="saving">{{ saving ? "Сохраняем…" : "Принять приглашение" }}</button></form><div class="login-footer"><RouterLink v-if="!accepted" to="/login">Уже есть доступ? Войти</RouterLink><button type="button" class="text-button" @click="toggleTheme">{{ theme === "light" ? "Тёмная тема" : "Светлая тема" }}</button></div>
  </div></div></main>
</template>
<style scoped>.invite-page { display:block; }.invite-page .login-main { min-height:100dvh; }.invite-page .brand { margin-bottom:32px; }.invite-page h1 { font-size:28px; }.invite-page .login-footer { display:flex;align-items:center;flex-wrap:wrap;gap:16px; }.invite-page .login-footer a,.invite-page .login-footer button { min-height:44px;display:inline-flex;align-items:center; }</style>
