<script setup lang="ts">
import { computed, onMounted, onUnmounted, reactive, ref, watch } from "vue";
import { RouterLink, useRouter } from "vue-router";
import {
  ApiError,
  request,
  rows,
  allRows,
  query,
  session,
  roleLabel,
  clearSession,
  returnToPlatform,
  type Row,
  type List,
} from "../api";
import { validateForm } from "../forms";
import ActionMenu from "../components/ActionMenu.vue";
import EmployeeImportDialog from "../components/EmployeeImportDialog.vue";
import { usePreferences } from "../preferences";
import { vModalFocus } from "../modalFocus";
import ScopeField from "../components/ScopeField.vue";
const router = useRouter();
const props = defineProps<{ kind: "users" | "subdivisions" }>();
const owner = computed(() => session.user?.role === "owner");
const list = ref<Row[]>([]),
  subdivisions = ref<Row[]>([]),
  loading = ref(true),
  saving = ref(false),
  error = ref(""),
  formError = ref(""),
  success = ref("");
const {
  offset,
  search,
  role: roleFilter,
  status: statusFilter,
  subdivision: subdivisionFilter,
} = usePreferences(`records:${props.kind}`, {
  offset: 0,
  search: "",
  role: "",
  status: props.kind === "users" ? "" : "active",
  subdivision: "",
});
const drawer = ref<"create" | "edit" | "credentials" | "archive" | null>(null),
  selected = ref<Row | null>(null),
  expanded = ref<string[]>([]),
  form = reactive<Row>({}),
  credentials = reactive({ login: "", password: "" });
const importOpen = ref(false);
const archiveDestination = ref(""), archiveNeedsDestination = ref(false);
const archiveDestinations = computed(() =>
  subdivisions.value.filter((sub) => sub.is_active && sub.id !== selected.value?.id),
);
let drawerBaseline = "";
function closeDrawer() {
  if (saving.value) return;
  if (drawer.value === "archive") {
    drawer.value = null;
    return;
  }
  const edited = JSON.stringify(drawer.value === "credentials" ? credentials : form);
  if (edited !== drawerBaseline && !confirm("Закрыть форму и потерять изменения?")) return;
  delete form.password;
  credentials.password = "";
  drawer.value = null;
}
const title = computed(() =>
  props.kind === "users" ? "Сотрудники" : "Подразделения",
);
const canCreate = computed(() => props.kind === "users" || owner.value);
const fields = [
  { name: "last_name", label: "Фамилия", required: true },
  { name: "first_name", label: "Имя", required: true },
  { name: "middle_name", label: "Отчество" },
  { name: "email", label: "Эл. почта", type: "email" },
  { name: "phone_number", label: "Телефон", type: "tel" },
  { name: "position", label: "Должность", required: true },
  { name: "telegram", label: "Telegram", placeholder: "@username" },
  { name: "whatsapp", label: "WhatsApp", placeholder: "+79990000000" },
  { name: "vk", label: "ВКонтакте", placeholder: "Имя профиля" },
  { name: "hired_at", label: "Дата найма", type: "date" },
];
function canManage(item: Row) {
  return (
    item.id !== session.user?.id && (owner.value || item.role === "employee")
  );
}
function name(item: Row) {
  return props.kind === "users"
    ? `${item.last_name || ""} ${item.first_name || ""}`.trim()
    : item.name;
}
function subName(id: string) {
  return subdivisions.value.find((item) => item.id === id)?.name || "—";
}
function status(value: string) {
  return (
    (
      {
        active: "Активен",
        training: "Обучается",
        vacation: "Отпуск",
        blocked: "Заблокирован",
        archived: "Архив",
      } as Record<string, string>
    )[value] || value
  );
}
function toggle(id: string) {
  expanded.value = expanded.value.includes(id)
    ? expanded.value.filter((value) => value !== id)
    : [...expanded.value, id];
}
let loadVersion = 0;
async function load() {
  const current = ++loadVersion;
  loading.value = true;
  error.value = "";
  try {
    const params =
      props.kind === "users"
        ? {
            limit: 50,
            offset: offset.value,
            q: search.value,
            role: roleFilter.value,
            status: statusFilter.value,
            subdivision_id: subdivisionFilter.value,
          }
        : {
            limit: 50,
            offset: offset.value,
            status: statusFilter.value || "active",
          };
    const [data, subs] = await Promise.all([
      request<List | Row[]>(`/admin/${props.kind}${query(params)}`),
      props.kind === "users" || owner.value
        ? allRows("/admin/subdivisions?status=all")
        : Promise.resolve([]),
    ]);
    if (current !== loadVersion) return;
    list.value = rows(data);
    subdivisions.value = subs;
  } catch (cause) {
    if (current === loadVersion) error.value = (cause as Error).message;
  } finally {
    if (current === loadVersion) loading.value = false;
  }
}
function reloadAfterImport(count: number) {
  success.value = `Добавлено сотрудников — ${count}.`;
  load();
}
function create() {
  selected.value = null;
  for (const key of Object.keys(form)) delete form[key];
  Object.assign(
    form,
    props.kind === "users"
      ? {
          role: "employee",
          status: "training",
          subdivision_id: "",
          subdivision_ids: [],
          login: "",
          password: "",
        }
      : { name: "", description: "" },
  );
  drawer.value = "create";
  drawerBaseline = JSON.stringify(form);
  formError.value = "";
}
function edit(item: Row) {
  selected.value = item;
  for (const key of Object.keys(form)) delete form[key];
  Object.assign(
    form,
    props.kind === "users"
      ? Object.fromEntries([
          ...fields.map((field) => [
            field.name,
            field.type === "date"
              ? String(item[field.name] || "").slice(0, 10)
              : item[field.name] || "",
          ]),
          ["role", item.role],
          ["status", item.status],
          ["subdivision_id", item.subdivision_id || ""],
          ["subdivision_ids", [...(item.subdivision_ids || [])]],
        ])
      : { name: item.name, description: item.description || "" },
  );
  drawer.value = "edit";
  drawerBaseline = JSON.stringify(form);
  formError.value = "";
}
async function save() {
  if (saving.value || !validateForm("#record-form")) return;
  if (
    props.kind === "users" &&
    form.role === "admin" &&
    !form.subdivision_ids?.includes(form.subdivision_id)
  ) {
    formError.value =
      "Добавьте основное подразделение в список подразделений администратора.";
    return;
  }
  const transfer =
    props.kind === "users" &&
    drawer.value === "edit" &&
    form.role === "owner" &&
    selected.value?.role !== "owner";
  if (
    transfer &&
    !confirm(
      `Передать руководство организацией сотруднику «${name(selected.value || {})}»? Ваш доступ изменится на администратора, и потребуется повторный вход.`,
    )
  )
    return;
  const wasImpersonating = Boolean(session.platform);
  saving.value = true;
  formError.value = "";
  try {
    const body: Row = {};
    if (props.kind === "users") {
      for (const field of fields) {
        const value = String(form[field.name] || "").trim();
        body[field.name] = value || null;
      }
      body.subdivision_id = form.subdivision_id;
      body.status = form.status;
      body.role = owner.value ? form.role : "employee";
      body.subdivision_ids = body.role === "admin" ? form.subdivision_ids : [];
      if (drawer.value === "create") {
        body.login = String(form.login).trim();
        body.password = form.password;
      }
    } else {
      body.name = form.name.trim();
      body.description = form.description.trim() || null;
    }
    await request(
      `/admin/${props.kind}${drawer.value === "edit" ? `/${selected.value?.id}` : ""}`,
      { method: drawer.value === "edit" ? "PATCH" : "POST", body },
    );
    delete form.password;
    drawer.value = null;
    if (transfer) {
      if (wasImpersonating) {
        await returnToPlatform();
        await router.replace("/platform");
      } else {
        clearSession();
        await router.replace("/login");
      }
      return;
    }
    success.value = "Изменения сохранены.";
    await load();
  } catch (cause) {
    formError.value = (cause as Error).message;
  } finally {
    saving.value = false;
  }
}
async function remove(item: Row) {
  if (props.kind === "subdivisions") {
    selected.value = item;
    archiveDestination.value = "";
    archiveNeedsDestination.value = false;
    formError.value = "";
    drawer.value = "archive";
    return;
  }
  if (
    !confirm(
      `Переместить сотрудника «${name(item)}» в архив?`,
    )
  )
    return;
  try {
    await request(`/admin/${props.kind}/${item.id}`, { method: "DELETE" });
    success.value = "Запись перемещена в архив.";
    await load();
  } catch (cause) {
    error.value = (cause as Error).message;
  }
}

async function archiveSubdivision() {
  if (!selected.value || saving.value) return;
  const destination = archiveDestination.value;
  const movingSelf = Boolean(destination && session.user?.subdivision_id === selected.value.id);
  saving.value = true;
  formError.value = "";
  try {
    await request(`/admin/subdivisions/${selected.value.id}${query({ move_to: destination })}`, { method: "DELETE" });
    drawer.value = null;
    if (movingSelf) {
      if (session.platform) {
        await returnToPlatform();
        await router.replace("/platform");
      } else {
        clearSession();
        await router.replace({
          path: "/login",
          query: { reason: "subdivision-archived", next: "/subdivisions" },
        });
      }
      return;
    }
    success.value = "Подразделение перемещено в архив.";
    await load();
  } catch (cause) {
    if (cause instanceof ApiError && cause.status === 409 && !destination) {
      archiveNeedsDestination.value = true;
      formError.value = archiveDestinations.value.length
        ? "В подразделении есть сотрудники или закреплённые администраторы. Выберите, куда перенести сотрудников и основных администраторов."
        : "В подразделении есть сотрудники или закреплённые администраторы. Сначала создайте ещё одно подразделение.";
    } else {
      formError.value = (cause as Error).message;
    }
  } finally {
    saving.value = false;
  }
}
async function restore(item: Row) {
  if (
    !confirm(
      `Восстановить ${props.kind === "users" ? "сотрудника" : "подразделение"} «${name(item)}»?`,
    )
  )
    return;
  try {
    await request(`/admin/${props.kind}/${item.id}/restore`, {
      method: "POST",
    });
    success.value = "Запись восстановлена.";
    await load();
  } catch (cause) {
    error.value = (cause as Error).message;
  }
}
function openCredentials(item: Row) {
  selected.value = item;
  credentials.login = "";
  credentials.password = "";
  formError.value = "";
  drawer.value = "credentials";
  drawerBaseline = JSON.stringify(credentials);
}
async function saveCredentials() {
  if (saving.value || !validateForm("#credentials-form")) return;
  const body: Row = {};
  if (credentials.login.trim()) body.login = credentials.login.trim();
  if (credentials.password) body.password = credentials.password;
  if (!Object.keys(body).length) {
    formError.value = "Укажите новый логин или пароль.";
    return;
  }
  saving.value = true;
  formError.value = "";
  try {
    await request(`/admin/users/${selected.value?.id}/credentials`, {
      method: "PATCH",
      body,
    });
    credentials.password = "";
    drawer.value = null;
    success.value = "Учётные данные обновлены.";
  } catch (cause) {
    formError.value = (cause as Error).message;
  } finally {
    saving.value = false;
    credentials.password = "";
  }
}
let timer: ReturnType<typeof setTimeout> | undefined;
watch([search, roleFilter, statusFilter, subdivisionFilter], () => {
  offset.value = 0;
  clearTimeout(timer);
  timer = setTimeout(load, 300);
});
watch(
  () => props.kind,
  () => {
    offset.value = 0;
    search.value = "";
    drawer.value = null;
    importOpen.value = false;
    load();
  },
);
onMounted(load);
onUnmounted(() => clearTimeout(timer));
function page(direction: number) {
  offset.value = Math.max(0, offset.value + direction * 50);
  load();
}
</script>
<template>
  <div class="page-head" :class="{ 'employee-list-head': kind === 'users' }">
    <div>
      <h1>{{ title }}</h1>
      <p>
        {{
          kind === "users"
            ? "Люди, контакты и доступ к обучению"
            : owner
              ? "Команды и зоны вашей организации"
              : "Подразделения, за которые вы отвечаете"
        }}
      </p>
    </div>
    <div v-if="canCreate" class="page-actions">
      <button v-if="kind === 'users'" class="button" @click="importOpen = true">
        Импорт из файла
      </button>
      <button class="button primary" @click="create">
        {{ kind === "users" ? "Добавить сотрудника" : "Добавить подразделение" }}
      </button>
    </div>
  </div>
  <div v-if="success" class="notice-box success-box" role="status">
    {{ success }}
  </div>
  <div v-if="error" class="error-box" role="alert">
    {{ error }} <button class="link" @click="load">Повторить</button>
  </div>
  <div v-if="kind === 'users'" class="toolbar">
    <input
      v-model="search"
      class="input"
      style="max-width: 300px"
      placeholder="Имя, контакты или должность"
      aria-label="Поиск сотрудников"
    /><select
      v-if="owner"
      v-model="roleFilter"
      style="max-width: 180px"
      aria-label="Роль"
    >
      <option value="">Все роли</option>
      <option value="owner">Руководитель</option>
      <option value="admin">Администратор</option>
      <option value="employee">Сотрудник</option></select
    ><select
      v-model="statusFilter"
      style="max-width: 170px"
      aria-label="Статус"
    >
      <option value="">Все статусы</option>
      <option value="active">Активные</option>
      <option value="training">Обучаются</option>
      <option value="vacation">В отпуске</option>
      <option value="blocked">Заблокированы</option>
      <option value="archived">Архив</option></select
    ><select
      v-model="subdivisionFilter"
      style="max-width: 200px"
      aria-label="Подразделение"
    >
      <option value="">Все подразделения</option>
      <option v-for="sub in subdivisions" :key="sub.id" :value="sub.id">
        {{ sub.name }}
      </option>
    </select>
  </div>
  <details v-if="kind === 'users'" class="status-explanation">
    <summary>О статусах сотрудников</summary>
    <p>
      «Обучается» и «Отпуск» помогают учитывать состояние сотрудника и
      фильтровать список. Роль определяет права доступа. Вход руководителей и
      администраторов разрешён только со статусом «Активен». Архив сохраняет
      историю и скрывает сотрудника из основного списка.
    </p>
  </details>
  <div v-else class="tabs" aria-label="Состояние подразделений">
    <button
      v-for="tab in [
        { key: 'active', label: 'Действующие' },
        { key: 'archived', label: 'Архив' },
        { key: 'all', label: 'Все' },
      ]"
      :key="tab.key"
      class="tab"
      :class="{ active: statusFilter === tab.key }"
      @click="statusFilter = tab.key"
    >
      {{ tab.label }}
    </button>
  </div>
  <div v-if="loading" class="loading">Загружаем список…</div>
  <div v-else-if="!error && !list.length" class="empty">
    {{
      search || roleFilter || statusFilter || subdivisionFilter
        ? "Ничего не найдено. Измените фильтры."
        : "Записей пока нет."
    }}
  </div>
  <div v-else-if="!error" class="table-wrap">
    <table class="data-table">
      <thead>
        <tr>
          <th>{{ kind === "users" ? "Сотрудник" : "Название" }}</th>
          <th>
            {{ kind === "users" ? "Должность / подразделение" : "Описание" }}
          </th>
          <th v-if="kind === 'users'">Контакты</th>
          <th>Статус</th>
          <th class="align-right">Действия</th>
        </tr>
      </thead>
      <tbody>
        <template v-for="item in list" :key="item.id"
          ><tr>
            <td>
              <button
                v-if="kind === 'users'"
                class="employee-expand"
                :aria-expanded="expanded.includes(item.id)"
                :aria-controls="`employee-${item.id}`"
                @click="toggle(item.id)"
              >
                <span aria-hidden="true">{{
                  expanded.includes(item.id) ? "−" : "+"
                }}</span
                ><span
                  ><span class="row-title">{{ name(item) }}</span
                  ><span class="row-subtitle">{{
                    roleLabel(item.role)
                  }}</span></span
                >
              </button>
              <div v-else class="row-title">{{ item.name }}</div>
            </td>
            <td>
              <template v-if="kind === 'users'"
                >{{ item.position || "—" }}
                <div class="row-subtitle">
                  {{ subName(item.subdivision_id) }}
                </div></template
              ><template v-else>{{ item.description || "—" }}</template>
            </td>
            <td v-if="kind === 'users'">
              <div>{{ item.phone_number || "Телефон не указан" }}</div>
              <div class="row-subtitle">
                {{ item.email || "Почта не указана" }}
              </div>
            </td>
            <td>
              <span
                class="badge"
                :class="
                  (kind === 'users' ? item.status === 'active' : item.is_active)
                    ? 'positive'
                    : item.status === 'blocked' || item.is_active === false
                      ? 'negative'
                      : ''
                "
                >{{
                  kind === "users"
                    ? status(item.status)
                    : item.is_active
                      ? "Действует"
                      : "Архив"
                }}</span
              >
            </td>
            <td class="align-right">
              <ActionMenu
                v-if="
                  kind === 'users'
                    ? canManage(item) || item.role === 'employee'
                    : owner
                "
                :label="`Действия: ${name(item)}`"
              >
                <RouterLink
                  v-if="kind === 'users' && item.role === 'employee'"
                  :to="`/people/${item.id}/progress`"
                  class="link small"
                  >Успеваемость</RouterLink
                ><button
                  v-if="
                    kind === 'users'
                      ? canManage(item) && item.status !== 'archived'
                      : owner && item.is_active
                  "
                  class="link small"
                  @click="edit(item)"
                >
                  Изменить</button
                ><button
                  v-if="
                    kind === 'users' &&
                    canManage(item) &&
                    item.status !== 'archived' &&
                    item.id !== session.user?.id
                  "
                  class="link small"
                  @click="openCredentials(item)"
                >
                  Доступ</button
                ><button
                  v-if="
                    kind === 'users'
                      ? canManage(item) &&
                        item.id !== session.user?.id &&
                        item.role !== 'owner' &&
                        item.status !== 'archived'
                      : owner && item.is_active
                  "
                  class="link small danger-text"
                  @click="remove(item)"
                >
                  В архив
                </button>
                <button
                  v-if="
                    kind === 'users'
                      ? canManage(item) && item.status === 'archived'
                      : owner && !item.is_active
                  "
                  type="button"
                  @click="restore(item)"
                >
                  Восстановить
                </button>
              </ActionMenu>
              <span v-else class="muted">—</span>
            </td>
          </tr>
          <tr
            v-if="kind === 'users' && expanded.includes(item.id)"
            :id="`employee-${item.id}`"
            class="detail-row"
          >
            <td colspan="5">
              <dl class="employee-details">
                <div>
                  <dt>Полное имя</dt>
                  <dd>
                    {{
                      [item.last_name, item.first_name, item.middle_name]
                        .filter(Boolean)
                        .join(" ")
                    }}
                  </dd>
                </div>
                <div>
                  <dt>Роль</dt>
                  <dd>{{ roleLabel(item.role) }}</dd>
                </div>
                <div>
                  <dt>Должность</dt>
                  <dd>{{ item.position || "—" }}</dd>
                </div>
                <div>
                  <dt>Подразделение</dt>
                  <dd>{{ subName(item.subdivision_id) }}</dd>
                </div>
                <div v-if="item.role === 'admin'">
                  <dt>Отвечает за подразделения</dt>
                  <dd>
                    {{
                      (item.subdivision_ids || []).map(subName).join(", ") ||
                      "Не назначены"
                    }}
                  </dd>
                </div>
                <div>
                  <dt>Телефон</dt>
                  <dd>{{ item.phone_number || "—" }}</dd>
                </div>
                <div>
                  <dt>Эл. почта</dt>
                  <dd>{{ item.email || "—" }}</dd>
                </div>
                <div>
                  <dt>Telegram</dt>
                  <dd>{{ item.telegram || "—" }}</dd>
                </div>
                <div>
                  <dt>WhatsApp</dt>
                  <dd>{{ item.whatsapp || "—" }}</dd>
                </div>
                <div>
                  <dt>ВКонтакте</dt>
                  <dd>{{ item.vk || "—" }}</dd>
                </div>
                <div>
                  <dt>Дата найма</dt>
                  <dd>
                    {{
                      item.hired_at
                        ? new Date(item.hired_at).toLocaleDateString("ru-RU")
                        : "—"
                    }}
                  </dd>
                </div>
                <div>
                  <dt>Статус</dt>
                  <dd>{{ status(item.status) }}</dd>
                </div>
                <div v-if="item.login">
                  <dt>Логин</dt>
                  <dd>{{ item.login }}</dd>
                </div>
              </dl>
            </td>
          </tr></template
        >
      </tbody>
    </table>
  </div>
  <div
    v-if="!loading && !error && (offset || list.length === 50)"
    class="pagination"
  >
    <span>{{ offset + 1 }}–{{ offset + list.length }}</span
    ><button class="button small" :disabled="!offset" @click="page(-1)">
      Назад</button
    ><button class="button small" :disabled="list.length < 50" @click="page(1)">
      Далее
    </button>
  </div>
  <EmployeeImportDialog
    v-if="kind === 'users' && importOpen"
    @close="importOpen = false"
    @imported="reloadAfterImport"
  />
  <div v-if="drawer" class="side-panel" @click.self="closeDrawer">
    <section
      v-modal-focus="closeDrawer"
      class="side-panel-content"
      role="dialog"
      aria-modal="true"
      :aria-label="drawer === 'archive' ? 'Архивирование подразделения' : drawer === 'credentials' ? 'Учётные данные' : title"
    >
      <div class="side-panel-head">
        <div>
          <h1>
            {{
              drawer === "credentials"
                ? "Учётные данные"
                : drawer === "archive"
                  ? "Переместить в архив"
                  : drawer === "create"
                  ? kind === "users"
                    ? "Новый сотрудник"
                    : "Новое подразделение"
                  : "Редактирование"
            }}
          </h1>
          <p class="muted">
            {{ selected ? name(selected) : "Заполните данные и сохраните." }}
          </p>
        </div>
        <button class="icon-button" aria-label="Закрыть" @click="closeDrawer">
          ×
        </button>
      </div>
      <div v-if="formError" class="error-box" role="alert">{{ formError }}</div>
      <form v-if="drawer === 'archive'" @submit.prevent="archiveSubdivision">
        <div v-if="archiveDestinations.length" class="field">
          <label for="archive-destination">Куда перенести сотрудников</label>
          <select id="archive-destination" v-model="archiveDestination" class="input" :required="archiveNeedsDestination" @change="formError = ''">
            <option value="">Не переносить</option>
            <option v-for="sub in archiveDestinations" :key="sub.id" :value="sub.id">{{ sub.name }}</option>
          </select>
          <small class="muted">История обучения сотрудников сохраняется. Администраторы с другим основным подразделением теряют доступ к архивному.</small>
          <small v-if="session.user?.subdivision_id === selected?.id" class="muted">
            Ваша учётная запись тоже будет перенесена. Потребуется войти снова.
          </small>
        </div>
        <div class="form-actions">
          <button class="button primary" :disabled="saving || (archiveNeedsDestination && !archiveDestination)">
            {{ saving ? "Перемещаем…" : archiveDestination ? "Перенести и архивировать" : "В архив" }}
          </button>
          <button class="button" type="button" @click="closeDrawer">Отмена</button>
        </div>
      </form>
      <form
        v-else-if="drawer !== 'credentials'"
        id="record-form"
        @submit.prevent="save"
      >
        <div class="field-grid">
          <template v-if="kind === 'users'">
            <div
              v-if="!subdivisions.some((sub) => sub.is_active)"
              class="notice-box span-2"
            >
              Сначала
              <RouterLink to="/subdivisions">создайте подразделение</RouterLink
              >, чтобы добавить сотрудника.
            </div>
            <div v-for="field in fields" :key="field.name" class="field">
              <label :for="`user-${field.name}`">{{ field.label }}
                <span v-if="field.name === 'email' && form.role === 'employee'" class="muted"> (необязательно)</span>
              </label
              ><input
                :id="`user-${field.name}`"
                v-model="form[field.name]"
                class="input"
                :type="field.type || 'text'"
                :required="field.required || (field.name === 'email' && form.role !== 'employee')"
                :placeholder="field.placeholder"
              />
            </div>
            <div class="field">
              <label for="user-subdivision">Основное подразделение</label
              ><select
                id="user-subdivision"
                v-model="form.subdivision_id"
                required
              >
                <option value="">Выберите</option>
                <option
                  v-for="sub in subdivisions.filter((sub) => sub.is_active)"
                  :key="sub.id"
                  :value="sub.id"
                >
                  {{ sub.name }}
                </option>
              </select>
            </div>
            <div v-if="owner" class="field">
              <label for="user-role">Роль</label
              ><select
                id="user-role"
                v-model="form.role"
                required
                :disabled="selected?.role === 'owner'"
              >
                <option v-if="drawer === 'edit'" value="owner">
                  Руководитель
                </option>
                <option value="admin">Администратор</option>
                <option value="employee">Сотрудник</option></select
              ><small v-if="selected?.role === 'owner'" class="muted"
                >В организации один руководитель.</small
              >
            </div>
            <div v-if="owner && form.role === 'admin'" class="field span-2">
              <ScopeField
                v-model="form.subdivision_ids"
                label="Подразделения администратора"
                required
                :allow-all="false"
              />
            </div>
            <div class="field">
              <label for="user-status">Статус</label
              ><select id="user-status" v-model="form.status" required>
                <option value="active">Активен</option>
                <option value="training">Обучается</option>
                <option value="vacation">Отпуск</option>
                <option value="blocked">Заблокирован</option>
                <option v-if="form.status === 'archived'" value="archived">
                  Архив
                </option>
              </select>
            </div>
            <template v-if="drawer === 'create'"
              ><div class="field">
                <label for="user-login">Логин</label
                ><input
                  id="user-login"
                  v-model="form.login"
                  class="input"
                  required
                  autocomplete="off"
                />
              </div>
              <div class="field">
                <label for="user-password">Начальный пароль</label
                ><input
                  id="user-password"
                  v-model="form.password"
                  class="input"
                  type="password"
                  minlength="12"
                  required
                  autocomplete="new-password"
                /><small class="muted">12–72 байта</small>
              </div></template
            ></template
          ><template v-else
            ><div class="field span-2">
              <label for="subdivision-name">Название</label
              ><input
                id="subdivision-name"
                v-model="form.name"
                class="input"
                required
              />
            </div>
            <div class="field span-2">
              <label for="subdivision-description">Описание</label
              ><textarea
                id="subdivision-description"
                v-model="form.description"
              ></textarea></div
          ></template>
        </div>
        <div class="form-actions">
          <button class="button primary" :disabled="saving">
            {{ saving ? "Сохраняем…" : "Сохранить" }}</button
          ><button class="button" type="button" @click="closeDrawer">
            Отмена
          </button>
        </div>
      </form>
      <form v-else id="credentials-form" @submit.prevent="saveCredentials">
        <div class="stack">
          <div class="field">
            <label for="new-login">Новый логин</label
            ><input
              id="new-login"
              v-model="credentials.login"
              class="input"
              autocomplete="off"
            />
          </div>
          <div class="field">
            <label for="new-password">Новый пароль</label
            ><input
              id="new-password"
              v-model="credentials.password"
              class="input"
              type="password"
              minlength="12"
              autocomplete="new-password"
            /><small class="muted"
              >12–72 байта. Смена пароля завершит действующие сеансы.</small
            >
          </div>
        </div>
        <div class="form-actions">
          <button class="button primary" :disabled="saving">
            Сохранить доступ
          </button>
        </div>
      </form>
    </section>
  </div>
</template>

<style scoped>
@media (max-width: 640px) {
  .employee-list-head {
    flex-wrap: wrap;
  }
  .employee-list-head .page-actions {
    justify-content: flex-start;
  }
  .employee-list-head .button {
    min-height: 44px;
  }
}
</style>
