<script setup lang="ts">
import { onMounted, ref } from "vue";
import { RouterLink } from "vue-router";
import { clearSession, request, type Row } from "../api";
import { theme, toggleTheme } from "../theme";
const token = new URLSearchParams(location.hash.slice(1)).get("token") || "";
// Keep the opaque secret out of the URL/history before requesting account metadata.
if (location.hash) history.replaceState(history.state, "", location.pathname + location.search);
const invitation = ref<Row | null>(null), loading = ref(true), saving = ref(false), accepted = ref(false), error = ref(""), password = ref(""), repeated = ref("");
async function inspect() {
  loading.value = true; error.value = "";
  try { if (!token) throw new Error("Откройте полную ссылку приглашения, которую передал администратор."); invitation.value = await request("/auth/invitations/inspect", { method: "POST", body: { token } }); }
  catch { error.value = "Приглашение недоступно или срок действия истёк. Попросите администратора выдать новую ссылку."; }
  finally { loading.value = false; }
}
async function accept() {
  if (saving.value) return;
  if (password.value !== repeated.value) { error.value = "Пароли не совпадают."; return; }
  const bytes = new TextEncoder().encode(password.value).length;
  if (bytes < 12 || bytes > 72) { error.value = "Длина пароля должна быть от 12 до 72 байт."; return; }
  saving.value = true; error.value = "";
  try { await request("/auth/invitations/accept", { method: "POST", body: { token, new_password: password.value } }); clearSession(); accepted.value = true; }
  catch (cause) { error.value = (cause as Error).message; }
  finally { saving.value = false; password.value = ""; repeated.value = ""; }
}
onMounted(inspect);
</script>
<template>
  <main class="login-page invite-page"><div class="login-main"><div class="login-card"><div class="brand"><span class="brand-mark" aria-hidden="true"><i></i><i></i><i></i></span><span>площадка</span></div><h1>{{ accepted ? "Пароль установлен" : "Приглашение в команду" }}</h1><p v-if="accepted">Войдите с логином, который выдал администратор, и вашим новым паролем.</p><p v-else-if="invitation">{{ invitation.organization_name }} · Ссылка действует до {{ new Date(invitation.expires_at).toLocaleString("ru-RU") }}</p><p v-else>Создайте личный пароль для входа в Площадку.</p>
    <div v-if="loading" class="loading" role="status">Проверяем приглашение…</div><div v-if="error" class="error-box" role="alert">{{ error }}</div><RouterLink v-if="accepted" class="button primary" to="/login">Перейти ко входу</RouterLink>
    <form v-else-if="invitation" @submit.prevent="accept"><div class="field"><label for="invite-password">Ваш новый пароль</label><input id="invite-password" v-model="password" class="input" type="password" autocomplete="new-password" minlength="12" maxlength="72" aria-describedby="invite-password-help" required /><small id="invite-password-help" class="muted">От 12 до 72 байт. Для кириллицы верхний предел — примерно 36 букв.</small></div><div class="field"><label for="invite-password-repeat">Повторите пароль</label><input id="invite-password-repeat" v-model="repeated" class="input" type="password" autocomplete="new-password" required /></div><button class="button primary" :disabled="saving">{{ saving ? "Сохраняем…" : "Принять приглашение" }}</button></form><div class="login-footer"><RouterLink v-if="!accepted" to="/login">Уже есть доступ? Войти</RouterLink><button type="button" class="text-button" @click="toggleTheme">{{ theme === "light" ? "Тёмная тема" : "Светлая тема" }}</button></div>
  </div></div></main>
</template>
<style scoped>.invite-page { display:block; }.invite-page .login-main { min-height:100dvh; }.invite-page .brand { margin-bottom:32px; }.invite-page h1 { font-size:28px; }.invite-page .login-footer { display:flex;align-items:center;flex-wrap:wrap;gap:16px; }.invite-page .login-footer a,.invite-page .login-footer button { min-height:44px;display:inline-flex;align-items:center; }</style>
