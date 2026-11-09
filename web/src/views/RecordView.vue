<script setup lang="ts">
import { computed, onMounted, reactive, ref, watch } from "vue";
import { RouterLink } from "vue-router";
import {
  request,
  rows,
  allRows,
  query,
  session,
  type Row,
  type List,
} from "../api";

type Kind = "users" | "subdivisions" | "organizations" | "media";
type Field = {
  name: string;
  label: string;
  type?: string;
  required?: boolean;
  createOnly?: boolean;
  options?: { value: string; label: string }[];
  placeholder?: string;
};
const props = defineProps<{ kind: Kind }>();
const role = computed(() => String(session.user?.role || ""));
const isAdmin = computed(
  () => role.value === "admin" || role.value === "super_admin",
);
const isSuper = computed(() => role.value === "super_admin");
const resource: Record<
  Kind,
  { title: string; subtitle: string; singular: string; fields: Field[] }
> = {
  users: {
    title: "Сотрудники",
    subtitle: "Люди, роли и доступ в рабочем пространстве",
    singular: "сотрудника",
    fields: [
      { name: "last_name", label: "Фамилия", required: true },
      { name: "first_name", label: "Имя", required: true },
      { name: "middle_name", label: "Отчество" },
      { name: "email", label: "Эл. почта", type: "email", required: true },
      {
        name: "phone_number",
        label: "Телефон",
        type: "tel",
        placeholder: "+79990000000",
      },
      { name: "position", label: "Должность", required: true },
      {
        name: "subdivision_id",
        label: "Подразделение",
        type: "subdivision",
        required: true,
      },
      { name: "role", label: "Роль", type: "role", required: true },
      {
        name: "status",
        label: "Статус",
        type: "select",
        required: true,
        options: [
          { value: "active", label: "Активен" },
          { value: "training", label: "Обучается" },
          { value: "vacation", label: "Отпуск" },
          { value: "blocked", label: "Заблокирован" },
        ],
      },
      { name: "hired_at", label: "Дата найма", type: "date" },
      { name: "avatar_url", label: "HTTPS-ссылка на фото", type: "url" },
      { name: "login", label: "Логин", required: true, createOnly: true },
      {
        name: "password",
        label: "Начальный пароль (от 12 символов)",
        type: "password",
        required: true,
        createOnly: true,
      },
    ],
  },
  subdivisions: {
    title: "Подразделения",
    subtitle: "Команды и зоны внутри организации",
    singular: "подразделение",
    fields: [
      { name: "name", label: "Название", required: true },
      { name: "description", label: "Описание" },
    ],
  },
  organizations: {
    title: "Организации",
    subtitle: "Площадки и их администраторы",
    singular: "организацию",
    fields: [
      { name: "name", label: "Название", required: true },
      {
        name: "venue_type",
        label: "Тип площадки",
        required: true,
        placeholder: "cafe, club, coworking…",
      },
      { name: "email", label: "Эл. почта", type: "email", required: true },
      {
        name: "phone_number",
        label: "Телефон",
        type: "tel",
        placeholder: "+79990000000",
      },
      { name: "city", label: "Город", required: true },
      { name: "street", label: "Улица", required: true },
      { name: "house_number", label: "Дом", required: true },
      { name: "logo_url", label: "HTTPS-ссылка на логотип", type: "url" },
    ],
  },
  media: {
    title: "Медиа",
    subtitle: "Реестр файлов из вашего защищённого хранилища",
    singular: "медиафайл",
    fields: [
      { name: "title", label: "Название", required: true },
      {
        name: "kind",
        label: "Тип",
        type: "select",
        required: true,
        options: [
          { value: "image", label: "Изображение" },
          { value: "video", label: "Видео" },
          { value: "audio", label: "Аудио" },
          { value: "file", label: "Файл" },
        ],
      },
      { name: "url", label: "HTTPS-ссылка", type: "url", required: true },
      { name: "mime_type", label: "MIME-тип", placeholder: "image/png" },
      { name: "size_bytes", label: "Размер в байтах", type: "number" },
    ],
  },
};
const config = computed(() => resource[props.kind]);
const list = ref<Row[]>([]),
  subdivisions = ref<Row[]>([]),
  loading = ref(true),
  saving = ref(false),
  error = ref(""),
  formError = ref(""),
  success = ref("");
const drawer = ref<"create" | "edit" | "credentials" | "initial-admin" | null>(
  null,
);
const selected = ref<Row | null>(null);
const form = reactive<Row>({}),
  offset = ref(0),
  search = ref(""),
  roleFilter = ref(""),
  statusFilter = ref(""),
  subdivisionFilter = ref("");
const initialAdmin = reactive<Row>({
  first_name: "",
  last_name: "",
  email: "",
  login: "",
  password: "",
  subdivision_name: "Основное",
});
const credentials = reactive<Row>({ login: "", password: "" });
const canCreate = computed(() =>
  props.kind === "organizations"
    ? isSuper.value
    : props.kind === "subdivisions"
      ? isAdmin.value
      : true,
);
const canEdit = computed(() =>
  props.kind === "media"
    ? false
    : props.kind === "organizations" || props.kind === "subdivisions"
      ? isAdmin.value
      : true,
);
const pageSize = 50;
const roleOptions = computed(() =>
  (role.value === "super_admin"
    ? [{ value: "admin", label: "Администратор" }]
    : []
  ).concat(
    role.value === "manager" ? [] : [{ value: "manager", label: "Менеджер" }],
    [{ value: "employee", label: "Сотрудник" }],
  ),
);
function displayStatus(value: string) {
  return (
    (
      {
        active: "Активен",
        training: "Обучается",
        vacation: "Отпуск",
        blocked: "Заблокирован",
        archived: "Архив",
        draft: "Черновик",
      } as Record<string, string>
    )[value] ||
    value ||
    "—"
  );
}
function badgeClass(value: string) {
  return value === "active"
    ? "positive"
    : value === "blocked" || value === "archived"
      ? "negative"
      : value === "training" || value === "vacation"
        ? "warning"
        : "";
}
function subdivisionName(id: string) {
  return subdivisions.value.find((item) => item.id === id)?.name || "—";
}
function name(item: Row) {
  return props.kind === "users"
    ? `${item.last_name || ""} ${item.first_name || ""}`.trim()
    : item.name || item.title || "Без названия";
}
async function load() {
  loading.value = true;
  error.value = "";
  try {
    const params = {
      limit: pageSize,
      offset: offset.value,
      ...(props.kind === "users"
        ? {
            q: search.value,
            role: roleFilter.value,
            status: statusFilter.value,
            subdivision_id: subdivisionFilter.value,
          }
        : {}),
    };
    const [data, subData] = await Promise.all([
      request<Row[] | List>(`/admin/${props.kind}${query(params)}`),
      props.kind === "users"
        ? allRows("/admin/subdivisions")
        : Promise.resolve([]),
    ]);
    list.value = rows(data);
    subdivisions.value = rows(subData);
  } catch (cause) {
    error.value = (cause as Error).message;
  } finally {
    loading.value = false;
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
    load();
  },
);
onMounted(load);
function create() {
  selected.value = null;
  formError.value = "";
  for (const key of Object.keys(form)) delete form[key];
  if (props.kind === "users") {
    form.role = "employee";
    form.status = "training";
  }
  if (props.kind === "media") form.kind = "image";
  drawer.value = "create";
}
function edit(item: Row) {
  selected.value = item;
  formError.value = "";
  for (const key of Object.keys(form)) delete form[key];
  for (const field of config.value.fields)
    if (!field.createOnly)
      form[field.name] =
        field.type === "date" && item[field.name]
          ? String(item[field.name]).slice(0, 10)
          : (item[field.name] ?? "");
  drawer.value = "edit";
}
async function save() {
  saving.value = true;
  formError.value = "";
  try {
    const body: Row = {};
    for (const field of config.value.fields) {
      if (drawer.value === "edit" && field.createOnly) continue;
      const value = form[field.name];
      if (value === "" || value === null || value === undefined) continue;
      body[field.name] =
        field.type === "number"
          ? Number(value)
          : typeof value === "string"
            ? value.trim()
            : value;
    }
    if (drawer.value === "edit" && !Object.keys(body).length) {
      formError.value = "Заполните хотя бы одно поле.";
      return;
    }
    await request(
      `/admin/${props.kind}${drawer.value === "edit" ? `/${selected.value?.id}` : ""}`,
      { method: drawer.value === "edit" ? "PATCH" : "POST", body },
    );
    drawer.value = null;
    success.value = "Изменения сохранены.";
    await load();
  } catch (cause) {
    formError.value = (cause as Error).message;
  } finally {
    saving.value = false;
  }
}
async function archive(item: Row) {
  if (!confirm(`Архивировать «${name(item)}»?`)) return;
  try {
    await request(`/admin/${props.kind}/${item.id}`, { method: "DELETE" });
    success.value = "Запись архивирована.";
    await load();
  } catch (cause) {
    error.value = (cause as Error).message;
  }
}
async function activate(item: Row) {
  try {
    await request(`/admin/organizations/${item.id}/activate`, {
      method: "POST",
    });
    success.value = "Организация активирована.";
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
}
async function saveCredentials() {
  const body: Row = {};
  if (credentials.login) body.login = credentials.login.trim();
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
    drawer.value = null;
    success.value = "Учётные данные обновлены.";
  } catch (cause) {
    formError.value = (cause as Error).message;
  } finally {
    saving.value = false;
  }
}
async function saveInitialAdmin() {
  saving.value = true;
  formError.value = "";
  try {
    await request(`/admin/organizations/${selected.value?.id}/initial-admin`, {
      method: "POST",
      body: { ...initialAdmin },
    });
    drawer.value = null;
    success.value = "Первый администратор создан.";
  } catch (cause) {
    formError.value = (cause as Error).message;
  } finally {
    saving.value = false;
    initialAdmin.password = "";
  }
}
function nextPage(direction: number) {
  offset.value = Math.max(0, offset.value + direction * pageSize);
  load();
}
</script>

<template>
  <div class="page-head">
    <div>
      <h1>{{ config.title }}</h1>
      <p>{{ config.subtitle }}</p>
    </div>
    <button
      v-if="canCreate"
      class="button primary"
      type="button"
      @click="create"
    >
      Добавить {{ config.singular }}
    </button>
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
      placeholder="Поиск по имени, почте или должности"
      aria-label="Поиск сотрудников"
    /><select
      v-model="roleFilter"
      style="max-width: 170px"
      aria-label="Фильтр роли"
    >
      <option value="">Все роли</option>
      <option value="employee">Сотрудники</option>
      <option value="manager">Менеджеры</option>
      <option value="admin">Администраторы</option></select
    ><select
      v-model="statusFilter"
      style="max-width: 170px"
      aria-label="Фильтр статуса"
    >
      <option value="">Все статусы</option>
      <option value="active">Активные</option>
      <option value="training">Обучаются</option>
      <option value="vacation">В отпуске</option>
      <option value="blocked">Заблокированы</option>
      <option value="archived">Архив</option></select
    ><select
      v-model="subdivisionFilter"
      style="max-width: 190px"
      aria-label="Фильтр подразделения"
    >
      <option value="">Все подразделения</option>
      <option v-for="sub in subdivisions" :key="sub.id" :value="sub.id">
        {{ sub.name }}
      </option>
    </select>
  </div>
  <div v-if="loading" class="loading">Загружаем список…</div>
  <div v-else-if="!error && list.length === 0" class="empty">
    {{
      kind === "users" && (search || roleFilter || statusFilter)
        ? "Ничего не найдено. Измените фильтры."
        : "Записей пока нет."
    }}
  </div>
  <div v-else-if="!error" class="table-wrap">
    <table class="data-table">
      <thead>
        <tr>
          <th>
            {{
              kind === "users"
                ? "Сотрудник"
                : kind === "organizations"
                  ? "Организация"
                  : "Название"
            }}
          </th>
          <th>
            {{
              kind === "users"
                ? "Должность / подразделение"
                : kind === "organizations"
                  ? "Адрес"
                  : kind === "media"
                    ? "Тип / размер"
                    : "Описание"
            }}
          </th>
          <th>
            {{
              kind === "users" || kind === "organizations"
                ? "Почта"
                : kind === "media"
                  ? "Ссылка"
                  : "Состояние"
            }}
          </th>
          <th>Статус</th>
          <th class="align-right">Действия</th>
        </tr>
      </thead>
      <tbody>
        <tr v-for="item in list" :key="item.id">
          <td>
            <div class="row-title">{{ name(item) }}</div>
            <div v-if="kind === 'users'" class="row-subtitle">
              {{ item.role }}
            </div>
          </td>
          <td>
            <template v-if="kind === 'users'"
              >{{ item.position }}
              <div class="row-subtitle">
                {{ subdivisionName(item.subdivision_id) }}
              </div></template
            ><template v-else-if="kind === 'organizations'"
              >{{ item.city }}, {{ item.street }}
              {{ item.house_number }}</template
            ><template v-else-if="kind === 'media'"
              >{{ item.kind }} ·
              {{
                item.size_bytes
                  ? `${Math.round(item.size_bytes / 1024)} КБ`
                  : "—"
              }}</template
            ><template v-else>{{ item.description || "—" }}</template>
          </td>
          <td>
            <template v-if="kind === 'users' || kind === 'organizations'">{{
              item.email
            }}</template
            ><a
              v-else-if="kind === 'media'"
              class="link truncate"
              style="display: block; max-width: 220px"
              :href="item.url"
              target="_blank"
              rel="noopener noreferrer"
              >Открыть файл ↗</a
            ><template v-else>{{
              item.is_active ? "Действует" : "Архив"
            }}</template>
          </td>
          <td>
            <span
              class="badge"
              :class="
                badgeClass(
                  kind === 'users'
                    ? item.status
                    : item.is_active === false || item.archived_at
                      ? 'archived'
                      : 'active',
                )
              "
              >{{
                displayStatus(
                  kind === "users"
                    ? item.status
                    : item.is_active === false || item.archived_at
                      ? "archived"
                      : "active",
                )
              }}</span
            >
          </td>
          <td class="align-right">
            <div class="page-actions" style="justify-content: flex-end">
              <RouterLink
                v-if="kind === 'users' && item.role === 'employee'"
                :to="`/people/${item.id}/progress`"
                class="link small"
                >Прогресс</RouterLink
              ><button v-if="canEdit" class="link small" @click="edit(item)">
                Изменить</button
              ><button
                v-if="kind === 'users' && item.id !== session.user?.id"
                class="link small"
                @click="openCredentials(item)"
              >
                Доступ</button
              ><button
                v-if="kind === 'organizations' && isSuper && item.is_active"
                class="link small"
                @click="
                  selected = item;
                  drawer = 'initial-admin';
                  formError = '';
                "
              >
                Первый админ</button
              ><button
                v-if="kind === 'organizations' && isSuper && !item.is_active"
                class="link small"
                @click="activate(item)"
              >
                Активировать</button
              ><button
                v-if="
                  kind === 'media' ||
                  (kind === 'users' && item.id !== session.user?.id) ||
                  (kind === 'subdivisions' && isAdmin) ||
                  (kind === 'organizations' && isSuper && item.is_active)
                "
                class="link small"
                style="color: var(--negative)"
                @click="archive(item)"
              >
                {{ kind === "media" ? "Удалить" : "Архив" }}
              </button>
            </div>
          </td>
        </tr>
      </tbody>
    </table>
  </div>
  <div
    v-if="!loading && !error && (offset || list.length === pageSize)"
    class="pagination"
  >
    <span>{{ offset + 1 }}–{{ offset + list.length }}</span
    ><button
      class="button small"
      :disabled="offset === 0"
      @click="nextPage(-1)"
    >
      Назад</button
    ><button
      class="button small"
      :disabled="list.length < pageSize"
      @click="nextPage(1)"
    >
      Далее
    </button>
  </div>
  <div v-if="drawer" class="side-panel" @click.self="drawer = null">
    <section
      class="side-panel-content"
      role="dialog"
      aria-modal="true"
      :aria-label="
        drawer === 'credentials'
          ? 'Изменить доступ'
          : drawer === 'initial-admin'
            ? 'Первый администратор'
            : config.title
      "
    >
      <div class="side-panel-head">
        <div>
          <h1>
            {{
              drawer === "create"
                ? `Новый: ${config.singular}`
                : drawer === "edit"
                  ? `Изменить: ${name(selected || {})}`
                  : drawer === "credentials"
                    ? "Учётные данные"
                    : "Первый администратор"
            }}
          </h1>
          <p class="muted">
            {{
              drawer === "initial-admin"
                ? `Организация «${name(selected || {})}»`
                : drawer === "credentials"
                  ? "Новый пароль сразу отменит действующие сеансы."
                  : "Заполните поля и сохраните изменения."
            }}
          </p>
        </div>
        <button class="icon-button" aria-label="Закрыть" @click="drawer = null">
          ×
        </button>
      </div>
      <div v-if="formError" class="error-box" role="alert">{{ formError }}</div>
      <form
        v-if="drawer === 'create' || drawer === 'edit'"
        @submit.prevent="save"
      >
        <div class="field-grid">
          <div
            v-for="field in config.fields.filter(
              (item) => drawer === 'create' || !item.createOnly,
            )"
            :key="field.name"
            class="field"
          >
            <label :for="`form-${field.name}`">{{ field.label }}</label
            ><select
              v-if="
                field.type === 'select' ||
                field.type === 'role' ||
                field.type === 'subdivision'
              "
              :id="`form-${field.name}`"
              v-model="form[field.name]"
              :required="field.required"
            >
              <option value="" disabled>Выберите</option>
              <template v-if="field.type === 'role'"
                ><option
                  v-for="option in roleOptions"
                  :key="option.value"
                  :value="option.value"
                >
                  {{ option.label }}
                </option></template
              ><template v-else-if="field.type === 'subdivision'"
                ><option
                  v-for="option in subdivisions"
                  :key="option.id"
                  :value="option.id"
                >
                  {{ option.name }}
                </option></template
              ><template v-else
                ><option
                  v-for="option in field.options"
                  :key="option.value"
                  :value="option.value"
                >
                  {{ option.label }}
                </option></template
              ></select
            ><input
              v-else
              :id="`form-${field.name}`"
              v-model="form[field.name]"
              class="input"
              :type="field.type || 'text'"
              :required="field.required"
              :placeholder="field.placeholder"
              :min="field.type === 'number' ? 0 : undefined"
              :minlength="field.type === 'password' ? 12 : undefined"
              :autocomplete="
                field.type === 'password' ? 'new-password' : undefined
              "
            />
          </div>
        </div>
        <div class="form-actions">
          <button class="button primary" type="submit" :disabled="saving">
            {{ saving ? "Сохраняем…" : "Сохранить" }}</button
          ><button class="button" type="button" @click="drawer = null">
            Отмена
          </button>
        </div>
      </form>
      <form
        v-else-if="drawer === 'credentials'"
        @submit.prevent="saveCredentials"
      >
        <div class="field-grid">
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
            <label for="new-password">Новый пароль (от 12 символов)</label
            ><input
              id="new-password"
              v-model="credentials.password"
              class="input"
              type="password"
              minlength="12"
              autocomplete="new-password"
            />
          </div>
        </div>
        <div class="form-actions">
          <button class="button primary" :disabled="saving">
            Сохранить доступ
          </button>
        </div>
      </form>
      <form v-else @submit.prevent="saveInitialAdmin">
        <div class="field-grid">
          <div class="field">
            <label
              >Имя<input
                v-model="initialAdmin.first_name"
                class="input"
                required
            /></label>
          </div>
          <div class="field">
            <label
              >Фамилия<input
                v-model="initialAdmin.last_name"
                class="input"
                required
            /></label>
          </div>
          <div class="field">
            <label
              >Эл. почта<input
                v-model="initialAdmin.email"
                class="input"
                type="email"
                required
            /></label>
          </div>
          <div class="field">
            <label
              >Логин<input v-model="initialAdmin.login" class="input" required
            /></label>
          </div>
          <div class="field">
            <label
              >Пароль<input
                v-model="initialAdmin.password"
                class="input"
                type="password"
                minlength="12"
                autocomplete="new-password"
                required
            /></label>
          </div>
          <div class="field">
            <label
              >Первое подразделение<input
                v-model="initialAdmin.subdivision_name"
                class="input"
                required
            /></label>
          </div>
        </div>
        <div class="form-actions">
          <button class="button primary" :disabled="saving">
            Создать администратора
          </button>
        </div>
      </form>
    </section>
  </div>
</template>
