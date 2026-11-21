<script setup lang="ts">
import { onMounted, reactive, ref } from "vue";
import { useRouter } from "vue-router";
import { clearSession, request, session, type Row } from "../api";
const router = useRouter();
const list = ref<Row[]>([]), loading = ref(true), busy = ref(false), error = ref(""), success = ref("");
const password = reactive({ current_password: "", new_password: "" });
const date = (value: string) => new Date(value).toLocaleString("ru-RU");
async function load() {
  loading.value = true; error.value = "";
  try { list.value = await request<Row[]>("/auth/sessions"); }
  catch (cause) { error.value = (cause as Error).message; }
  finally { loading.value = false; }
}
async function revoke(id?: string, scope?: "others" | "all") {
  if (busy.value || !confirm(scope === "all" ? "Завершить все сеансы, включая этот? Потребуется войти снова." : scope === "others" ? "Завершить все другие сеансы?" : "Завершить выбранный сеанс?")) return;
  busy.value = true; error.value = ""; success.value = "";
  try {
    await request(scope ? "/auth/sessions/revoke" : `/auth/sessions/${id}`, { method: scope ? "POST" : "DELETE", ...(scope ? { body: { scope } } : {}) });
    if (scope === "all" || list.value.find(row => row.id === id)?.current) { clearSession(); await router.replace("/login"); }
    else { success.value = "Сеансы завершены."; await load(); }
  } catch (cause) { error.value = (cause as Error).message; }
  finally { busy.value = false; }
}
async function changePassword() {
  if (busy.value) return;
  busy.value = true; error.value = "";
  try { await request("/auth/change-password", { method: "POST", body: { ...password } }); clearSession(); await router.replace("/login?reason=password-updated"); }
  catch (cause) { error.value = (cause as Error).message; }
  finally { busy.value = false; password.current_password = ""; password.new_password = ""; }
}
onMounted(load);
</script>
<template>
  <div class="page-head"><div><h1>Сеансы и пароль</h1><p>Устройства, на которых открыт ваш аккаунт в Площадке</p></div><button class="button" :disabled="loading || busy" @click="load">Обновить</button></div>
  <div v-if="error" class="error-box" role="alert">{{ error }} <button class="link" @click="load">Повторить</button></div>
  <div v-if="success" class="notice-box success-box" role="status">{{ success }}</div>
  <div v-if="session.user?.must_change_password" class="notice-box" role="status">Замените временный пароль, чтобы открыть остальные разделы.</div>
  <section class="settings-row"><div class="settings-label"><h2>Активные сеансы</h2><p>Завершение сеанса сразу закрывает доступ с выбранного устройства.</p><p v-if="session.user?.impersonator">Управление сеансами доступно после возврата в свой аккаунт.</p><div v-else class="form-actions"><button class="button small" :disabled="busy || loading" @click="revoke(undefined, 'others')">Завершить другие</button><button class="button small" :disabled="busy || loading" @click="revoke(undefined, 'all')">Завершить все</button></div></div>
    <div class="settings-panel"><div v-if="loading" class="loading" role="status">Загружаем сеансы…</div><p v-else-if="!list.length" class="muted">Активных сеансов нет.</p>
      <div v-for="item in list" :key="item.id" class="session-row"><div><strong>{{ item.current ? "Это устройство" : item.device_label }}</strong><p v-if="item.current" class="muted device-label">{{ item.device_label }}</p><p class="muted">{{ item.delegated ? "Доступ от имени руководителя · " : "" }}Вход {{ date(item.created_at) }}</p><p class="muted">Последняя активность {{ date(item.last_seen_at) }} · До {{ date(item.expires_at) }}</p></div><button v-if="!session.user?.impersonator" class="text-button" :disabled="busy" @click="revoke(item.id)">Завершить</button></div>
    </div>
  </section>
  <section v-if="!session.user?.impersonator" class="settings-row"><div class="settings-label"><h2>Смена пароля</h2><p>От 12 до 72 байт. После смены все ваши сеансы завершатся.</p></div><form class="settings-panel" @submit.prevent="changePassword"><div class="field"><label for="session-password-current">Текущий пароль</label><input id="session-password-current" v-model="password.current_password" class="input" type="password" autocomplete="current-password" required /></div><div class="field"><label for="session-password-new">Новый пароль</label><input id="session-password-new" v-model="password.new_password" class="input" type="password" autocomplete="new-password" minlength="12" maxlength="72" aria-describedby="session-password-help" required /><small id="session-password-help" class="muted">Используйте длинную уникальную фразу. Для кириллицы 72 байта — примерно 36 букв.</small></div><div class="form-actions"><button class="button primary" :disabled="busy">Изменить пароль</button></div></form></section>
</template>
<style scoped>
.session-row { display:flex; align-items:flex-start; justify-content:space-between; gap:16px; padding:16px 0; border-bottom:1px solid var(--border); }
.session-row:first-child { padding-top:0; }.session-row:last-child { border-bottom:0; padding-bottom:0; }.session-row p { margin:5px 0 0; font-size:13px; }.device-label { overflow-wrap:anywhere; }.session-row > div { min-width:0; }.session-row button { flex-shrink:0; }
@media(max-width:640px) { .session-row { flex-direction:column; }.session-row button { min-height:44px; } }
</style>
