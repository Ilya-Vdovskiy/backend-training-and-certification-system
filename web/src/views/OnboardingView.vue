<script setup lang="ts">
import { computed, onMounted, ref, watch } from "vue";
import { RouterLink } from "vue-router";
import { allRows, request, session, type Row } from "../api";
const checklist = ref<Row | null>(null), invitations = ref<Row[]>([]), subdivisions = ref<Row[]>([]), people = ref<Row[]>([]), loading = ref(true), busy = ref(false), error = ref(""), success = ref("");
const csv = ref(""), report = ref<Row | null>(null), userID = ref(""), link = ref(""), linkExpires = ref(""), invitationLogin = ref("");
const eligiblePeople = computed(() => people.value.filter(person => ["admin", "employee"].includes(person.role) && (person.status === "active" || person.role === "employee" && person.status === "training") && (session.user?.role === "owner" || person.role === "employee")));
const progress = computed(() => checklist.value ? Math.round(100 * checklist.value.completed / checklist.value.total) : 0);
const statusLabel = (value: string) => ({ pending: "Ожидает принятия", accepted: "Принято", revoked: "Отозвано", expired: "Срок истёк" })[value] || value;
watch(csv, () => { report.value = null; });
async function load() {
  loading.value = true; error.value = "";
  try {
    const result = await Promise.all([request<Row>("/admin/onboarding/checklist"), request<Row[]>("/admin/onboarding/invitations"), allRows("/admin/users"), allRows("/admin/subdivisions")]);
    [checklist.value, invitations.value, people.value, subdivisions.value] = result;
  } catch (cause) { error.value = (cause as Error).message; }
  finally { loading.value = false; }
}
async function readCSV(event: Event) {
  const input = event.target as HTMLInputElement, file = input.files?.[0]; if (!file) return;
  error.value = ""; success.value = "";
  if (file.size > 512 * 1024) { error.value = "Выберите CSV до 512 КБ, не более 500 сотрудников."; input.value = ""; return; }
  csv.value = await file.text();
}
async function importPeople(dryRun: boolean) {
  if (busy.value || !csv.value) return;
  if (!dryRun && !confirm(`Создать ${report.value?.count || 0} учётных записей? Для доступа выдайте приглашения после импорта.`)) return;
  busy.value = true; error.value = ""; success.value = "";
  try {
    report.value = await request<Row>("/admin/onboarding/import", { method: "POST", body: { csv: csv.value, dry_run: dryRun, ...(!dryRun ? { confirmation: report.value?.confirmation } : {}) } });
    if (report.value.imported > 0) { success.value = `Создано учётных записей: ${report.value.imported}. Выдайте ссылки приглашений ниже.`; await load(); }
  } catch (cause) { error.value = (cause as Error).message; if (!dryRun) report.value = null; }
  finally { busy.value = false; }
}
async function invite() {
  if (busy.value || !userID.value) return;
  busy.value = true; error.value = ""; success.value = ""; link.value = "";
  try { showLink(await request<Row>("/admin/onboarding/invitations", { method: "POST", body: { user_id: userID.value } })); await load(); }
  catch (cause) { error.value = (cause as Error).message; }
  finally { busy.value = false; }
}
function showLink(result: Row) { invitationLogin.value = result.login || ""; link.value = new URL(result.accept_path, location.origin).href; linkExpires.value = new Date(result.expires_at).toLocaleString("ru-RU"); }
async function changeInvitation(item: Row, rotate: boolean) {
  if (busy.value || !confirm(rotate ? "Выдать новую ссылку? Предыдущая сразу перестанет действовать." : "Отозвать приглашение? Ссылка перестанет действовать.")) return;
  busy.value = true; error.value = ""; success.value = ""; link.value = "";
  try { const result = await request<Row>(`/admin/onboarding/invitations/${item.id}${rotate ? "/resend" : ""}`, { method: rotate ? "POST" : "DELETE" }); if (rotate) showLink(result); else success.value = "Приглашение отозвано."; await load(); }
  catch (cause) { error.value = (cause as Error).message; }
  finally { busy.value = false; }
}
async function copyLink() {
  try { await navigator.clipboard.writeText(link.value); success.value = "Ссылка скопирована. Передайте её сотруднику лично вместе с логином."; }
  catch { error.value = "Не удалось скопировать автоматически. Выделите ссылку и скопируйте её вручную."; }
}
onMounted(load);
</script>
<template>
  <div class="page-head"><div><h1>Подключение команды</h1><p>Импорт сотрудников и приглашения в {{ session.user?.organization_name || "организацию" }}</p></div><button class="button" :disabled="loading || busy" @click="load">Обновить</button></div>
  <div v-if="error" class="error-box" role="alert">{{ error }}</div><div v-if="success" class="notice-box success-box" role="status">{{ success }}</div>
  <section class="settings-row"><div class="settings-label"><h2>Готовность к обучению</h2><p v-if="checklist">Выполнено {{ checklist.completed }} из {{ checklist.total }} · {{ progress }}%</p><p>Показаны данные в пределах ваших подразделений.</p></div><div class="settings-panel"><p v-if="loading && !checklist" class="loading">Проверяем организацию…</p><template v-if="checklist"><progress class="setup-progress" :value="checklist.completed" :max="checklist.total" aria-label="Готовность организации" /><div class="setup-steps"><div v-for="step in checklist.steps" :key="step.id" class="setup-row"><span><strong>{{ step.title }}</strong><small class="muted">{{ step.done ? `Готово · ${step.count}` : "Ещё не настроено" }}</small></span><RouterLink class="text-button" :to="step.path">Открыть</RouterLink></div></div></template></div></section>
  <section class="settings-row"><div class="settings-label"><h2>Импорт из CSV</h2><p>До 500 сотрудников, файл UTF-8 до 512 КБ. Сначала проверьте строки, затем подтвердите создание всех записей.</p><p>Укажите код подразделения из списка под формой. Руководитель может добавить администраторов и сотрудников; администратор — сотрудников своих подразделений.</p><p>Импорт не создаёт доступных паролей. Для первого входа выдайте приглашение.</p><a class="text-button" href="/api/v1/admin/onboarding/import-template.csv" download>Скачать шаблон CSV</a><RouterLink class="text-button" to="/subdivisions">Подразделения</RouterLink></div><div class="settings-panel"><div class="field"><label for="people-csv-file">Файл сотрудников</label><input id="people-csv-file" class="input" type="file" accept=".csv,text/csv" :disabled="busy" @change="readCSV" /></div><details><summary>Проверить содержимое CSV</summary><label class="sr-only" for="people-csv">Содержимое CSV</label><textarea id="people-csv" v-model="csv" class="input csv-content" rows="6" :disabled="busy" spellcheck="false" /></details><details class="subdivision-reference"><summary>Коды подразделений для CSV</summary><ul><li v-for="sub in subdivisions" :key="sub.id"><strong>{{ sub.name }}</strong><input class="input" :value="sub.id" :aria-label="`Код ${sub.name}`" readonly @focus="($event.target as HTMLInputElement).select()" /></li></ul><p v-if="!subdivisions.length" class="muted">Сначала добавьте подразделение.</p></details><div class="form-actions"><button class="button" :disabled="busy || !csv" @click="importPeople(true)">{{ busy ? "Обрабатываем…" : "Проверить файл" }}</button><button v-if="report?.valid && report?.dry_run" class="button primary" :disabled="busy" @click="importPeople(false)">Импортировать {{ report.count }}</button></div><div v-if="report" class="import-report" role="status"><p><strong>{{ report.imported ? `Импортировано: ${report.imported}` : report.valid ? `Готово к импорту: ${report.count}` : "Исправьте ошибки и загрузите файл снова" }}</strong></p><ul v-if="report.errors?.length"><li v-for="(item, index) in report.errors" :key="index">{{ item.row ? `Строка ${item.row}: ` : "" }}{{ item.message }}</li></ul></div></div></section>
  <section class="settings-row"><div class="settings-label"><h2>Приглашение сотрудника</h2><p>Сотрудник задаст личный пароль по одноразовой ссылке. Ссылка действует 72 часа. Передайте её и логин лично.</p><p>Ссылку можно скопировать только при создании или обновлении. Для существующего аккаунта принятие приглашения заменит пароль и завершит прежние сеансы.</p></div><div class="settings-panel"><form @submit.prevent="invite"><div class="field"><label for="invite-person">Учётная запись</label><select id="invite-person" v-model="userID" class="input" :disabled="busy || loading" required><option value="">Выберите сотрудника</option><option v-for="person in eligiblePeople" :key="person.id" :value="person.id">{{ person.last_name }} {{ person.first_name }} · {{ person.email }}</option></select></div><div class="form-actions"><button class="button primary" :disabled="busy || !userID">Создать ссылку</button><RouterLink class="text-button" to="/people">Добавить сотрудника</RouterLink></div></form><div v-if="link" class="invitation-link" role="status"><p v-if="invitationLogin"><strong>Логин: {{ invitationLogin }}</strong></p><label for="invitation-link">Ссылка до {{ linkExpires }}</label><input id="invitation-link" class="input" :value="link" readonly @focus="($event.target as HTMLInputElement).select()" /><div class="form-actions"><button class="button" @click="copyLink">Скопировать ссылку</button><button class="text-button" @click="link = ''">Скрыть</button></div></div></div></section>
  <section><div class="page-head"><div><h2>Приглашения</h2><p>Последние {{ invitations.length }} записей в вашем доступе</p></div></div><div v-if="loading && !invitations.length" class="loading">Загружаем приглашения…</div><div v-else-if="!invitations.length" class="empty-state">Приглашений пока нет. Создайте ссылку для сотрудника выше.</div><div v-else class="table-wrap"><table><thead><tr><th>Сотрудник</th><th>Состояние</th><th>Действует до</th><th>Действия</th></tr></thead><tbody><tr v-for="item in invitations" :key="item.id"><td><strong>{{ item.last_name }} {{ item.first_name }}</strong><div class="muted">{{ item.email }}</div></td><td>{{ statusLabel(item.status) }}</td><td>{{ new Date(item.expires_at).toLocaleString("ru-RU") }}</td><td><div v-if="['pending', 'expired'].includes(item.status)" class="invitation-actions"><button class="text-button" :disabled="busy" @click="changeInvitation(item, true)">Новая ссылка</button><button class="text-button" :disabled="busy" @click="changeInvitation(item, false)">Отозвать</button></div><span v-else class="muted">—</span></td></tr></tbody></table></div></section>
</template>
<style scoped>
.setup-progress { width:100%; height:8px; accent-color:var(--text); margin-bottom:16px; }.setup-steps {display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap:8px 20px;}.setup-row { display:flex; justify-content:space-between; align-items:center; gap:16px; padding:8px 0; }.setup-row strong {font-size:13px;}.setup-row .text-button {flex-shrink:0;}.subdivision-reference {margin-top:12px;}.subdivision-reference ul {list-style:none;padding:0;}.subdivision-reference li+li {margin-top:12px;}.subdivision-reference input {margin-top:4px;font-size:12px;}.setup-row small { display:block; margin-top:4px; }.settings-label > .text-button { margin-right:16px; }.csv-content { margin-top:12px; overflow-wrap:anywhere; }.import-report,.invitation-link { margin-top:20px; }.import-report ul { padding-left:20px; }.import-report li { margin-top:8px; }.invitation-link label { display:block; margin-bottom:8px; }.invitation-actions { display:flex; flex-wrap:wrap; gap:12px; }.table-wrap table { min-width:640px; }summary { cursor:pointer; }@media(max-width:1100px) {.setup-steps {grid-template-columns:1fr;}}@media(max-width:640px) { .invitation-actions button,.setup-row a { min-height:44px; display:inline-flex; align-items:center; }.settings-label p { overflow-wrap:anywhere; } }
</style>
