<script setup lang="ts">
import { onMounted, reactive, ref } from "vue";
import { useRouter } from "vue-router";
import {
  enterOrganization,
  request,
  rows,
  query,
  type Row,
  type List,
} from "../api";
import { validateForm } from "../forms";
import { usePreferences } from "../preferences";
import { vModalFocus } from "../modalFocus";
const router = useRouter(),
  items = ref<Row[]>([]),
  loading = ref(true),
  error = ref(""),
  success = ref(""),
  saving = ref(false),
  entering = ref(""),
  open = ref(false),
  formError = ref(""),
  total = ref(0);
const { offset, search } = usePreferences("platform", {
  offset: 0,
  search: "",
});
const defaults = () => ({
  organization: {
    name: "",
    email: "",
    phone_number: "",
    venue_type: "other",
    city: "",
    street: "",
    house_number: "",
  },
  owner: { first_name: "", last_name: "", email: "", login: "", password: "" },
});
const form = reactive(defaults());
const appointing = ref<Row | null>(null);
async function load() {
  loading.value = true;
  error.value = "";
  try {
    const result = await request<List>(
      `/platform/organizations${query({ limit: 50, offset: offset.value, q: search.value })}`,
    );
    items.value = rows(result);
    total.value = result.total ?? items.value.length;
  } catch (cause) {
    error.value = (cause as Error).message;
  } finally {
    loading.value = false;
  }
}
function create() {
  appointing.value = null;
  Object.assign(form, defaults());
  formError.value = "";
  open.value = true;
}
function appoint(item: Row) {
  appointing.value = item;
  Object.assign(form, defaults());
  formError.value = "";
  open.value = true;
}
function closeCreate() {
  if (saving.value) return;
  if (JSON.stringify(form) !== JSON.stringify(defaults()) &&
      !confirm("Закрыть форму и потерять изменения?")) return;
  Object.assign(form, defaults());
  open.value = false;
}
async function save() {
  if (saving.value || !validateForm("#platform-create")) return;
  saving.value = true;
  formError.value = "";
  try {
    const organization = Object.fromEntries(
      Object.entries(form.organization).map(([key, value]) => [
        key,
        value.trim(),
      ]),
    );
    if (!organization.phone_number) delete organization.phone_number;
    const owner = {
      ...form.owner,
      first_name: form.owner.first_name.trim(),
      last_name: form.owner.last_name.trim(),
      email: form.owner.email.trim(),
      login: form.owner.login.trim(),
    };
    await request(
      appointing.value
        ? `/platform/organizations/${appointing.value.id}/owner`
        : "/platform/organizations",
      {
        method: "POST",
        body: appointing.value
          ? owner
          : {
              organization,
              owner,
            },
      },
    );
    open.value = false;
    form.owner.password = "";
    success.value = appointing.value
      ? "Руководитель назначен. Можно открыть рабочее пространство организации."
      : "Организация и руководитель созданы. Можно открыть её рабочее пространство.";
    offset.value = 0;
    await load();
  } catch (cause) {
    formError.value = (cause as Error).message;
  } finally {
    saving.value = false;
  }
}
async function enter(item: Row) {
  entering.value = item.id;
  error.value = "";
  try {
    await enterOrganization(item.id);
    await router.replace("/");
  } catch (cause) {
    error.value = (cause as Error).message;
  } finally {
    entering.value = "";
  }
}
async function restore(item: Row) {
  if (
    !confirm(
      `Восстановить организацию «${item.name}»? Архивные сотрудники и подразделения сохранят свои статусы.`,
    )
  )
    return;
  error.value = "";
  try {
    await request(`/platform/organizations/${item.id}/restore`, {
      method: "POST",
    });
    success.value = "Организация восстановлена.";
    await load();
  } catch (cause) {
    error.value = (cause as Error).message;
  }
}
function page(direction: number) {
  offset.value = Math.max(0, offset.value + direction * 50);
  load();
}
onMounted(load);
</script>
<template>
  <div class="page-head">
    <div>
      <h1>Организации</h1>
      <p>Площадки на платформе и их руководители</p>
    </div>
    <button class="button primary" type="button" @click="create">
      Добавить организацию
    </button>
  </div>
  <div v-if="success" class="notice-box success-box" role="status">
    {{ success }}
  </div>
  <div v-if="error" class="error-box" role="alert">
    {{ error }} <button class="link" @click="load">Повторить</button>
  </div>
  <form
    class="toolbar"
    @submit.prevent="
      offset = 0;
      load();
    "
  >
    <input
      v-model="search"
      class="input"
      style="max-width: 350px"
      placeholder="Название или почта организации"
      aria-label="Поиск организаций"
    /><button class="button">Найти</button
    ><span class="muted small push">Всего: {{ total }}</span>
  </form>
  <div v-if="loading" class="loading">Загружаем организации…</div>
  <div v-else-if="!error && !items.length" class="empty">
    {{
      search
        ? "Организации не найдены."
        : "Добавьте первую организацию и её руководителя."
    }}
  </div>
  <div v-else-if="!error" class="table-wrap">
    <table class="data-table">
      <thead>
        <tr>
          <th>Организация</th>
          <th>Контакты / адрес</th>
          <th>Руководитель</th>
          <th>Статус</th>
          <th class="align-right">Действия</th>
        </tr>
      </thead>
      <tbody>
        <tr v-for="item in items" :key="item.id">
          <td>
            <div class="row-title">{{ item.name }}</div>
            <div class="row-subtitle">{{ item.venue_type }}</div>
          </td>
          <td>
            {{ item.email }}
            <div class="row-subtitle">
              {{ item.city }}, {{ item.street }} {{ item.house_number }}
            </div>
          </td>
          <td>
            <template v-if="item.owner"
              >{{ item.owner.last_name }} {{ item.owner.first_name }}
              <div class="row-subtitle">{{ item.owner.email }}</div></template
            ><span v-else class="muted">Не назначен</span>
          </td>
          <td>
            <span
              class="badge"
              :class="item.is_active ? 'positive' : 'negative'"
              >{{ item.is_active ? "Активна" : "Архив" }}</span
            >
          </td>
          <td class="align-right">
            <button
              v-if="!item.is_active || item.archived_at"
              class="button small"
              @click="restore(item)"
            >
              Восстановить
            </button>
            <button
              v-else-if="!item.owner && item.is_active"
              class="button small"
              @click="appoint(item)"
            >
              Назначить руководителя</button
            ><button
              v-else
              class="button small"
              :disabled="!!entering || !item.owner || !item.is_active"
              @click="enter(item)"
            >
              {{
                entering === item.id ? "Открываем…" : "Войти как руководитель"
              }}
            </button>
          </td>
        </tr>
      </tbody>
    </table>
  </div>
  <div v-if="!loading && total > 50" class="pagination">
    <span>{{ offset + 1 }}–{{ offset + items.length }} из {{ total }}</span
    ><button class="button small" :disabled="!offset" @click="page(-1)">
      Назад</button
    ><button
      class="button small"
      :disabled="offset + 50 >= total"
      @click="page(1)"
    >
      Далее
    </button>
  </div>
  <div v-if="open" class="side-panel" @click.self="closeCreate">
    <section
      v-modal-focus="closeCreate"
      class="side-panel-content wide-panel"
      role="dialog"
      aria-modal="true"
      aria-label="Новая организация"
    >
      <div class="side-panel-head">
        <div>
          <h1>
            {{ appointing ? "Назначить руководителя" : "Новая организация" }}
          </h1>
          <p class="muted">
            {{
              appointing
                ? appointing.name
                : "Организация и руководитель создаются вместе."
            }}
          </p>
        </div>
        <button
          class="icon-button"
          type="button"
          aria-label="Закрыть"
          @click="closeCreate"
        >
          ×
        </button>
      </div>
      <div v-if="formError" class="error-box" role="alert">{{ formError }}</div>
      <form id="platform-create" @submit.prevent="save">
        <template v-if="!appointing"
          ><h2>Организация</h2>
          <div class="field-grid">
            <div class="field span-2">
              <label for="org-name">Название</label
              ><input
                id="org-name"
                v-model="form.organization.name"
                class="input"
                required
                maxlength="100"
              />
            </div>
            <div class="field">
              <label for="org-email">Эл. почта</label
              ><input
                id="org-email"
                v-model="form.organization.email"
                class="input"
                type="email"
                required
              />
            </div>
            <div class="field">
              <label for="org-phone">Телефон</label
              ><input
                id="org-phone"
                v-model="form.organization.phone_number"
                class="input"
                type="tel"
              />
            </div>
            <div class="field">
              <label for="org-type">Тип площадки</label
              ><select
                id="org-type"
                v-model="form.organization.venue_type"
                required
              >
                <option value="cafe">Кафе</option>
                <option value="bar">Бар</option>
                <option value="club">Клуб</option>
                <option value="hookah">Кальянная</option>
                <option value="restaurant">Ресторан</option>
                <option value="coworking">Коворкинг</option>
                <option value="other">Другая площадка</option>
              </select>
            </div>
            <div class="field">
              <label for="org-city">Город</label
              ><input
                id="org-city"
                v-model="form.organization.city"
                class="input"
                required
              />
            </div>
            <div class="field">
              <label for="org-street">Улица</label
              ><input
                id="org-street"
                v-model="form.organization.street"
                class="input"
                required
              />
            </div>
            <div class="field">
              <label for="org-house">Дом</label
              ><input
                id="org-house"
                v-model="form.organization.house_number"
                class="input"
                required
              />
            </div></div
        ></template>
        <h2 style="margin-top: 28px">Руководитель</h2>
        <div class="field-grid">
          <div class="field">
            <label for="owner-last">Фамилия</label
            ><input
              id="owner-last"
              v-model="form.owner.last_name"
              class="input"
              required
            />
          </div>
          <div class="field">
            <label for="owner-first">Имя</label
            ><input
              id="owner-first"
              v-model="form.owner.first_name"
              class="input"
              required
            />
          </div>
          <div class="field span-2">
            <label for="owner-email">Эл. почта</label
            ><input
              id="owner-email"
              v-model="form.owner.email"
              class="input"
              type="email"
              required
            />
          </div>
          <div class="field">
            <label for="owner-login">Логин</label
            ><input
              id="owner-login"
              v-model="form.owner.login"
              class="input"
              required
              autocomplete="off"
            />
          </div>
          <div class="field">
            <label for="owner-password">Начальный пароль</label
            ><input
              id="owner-password"
              v-model="form.owner.password"
              class="input"
              type="password"
              required
              minlength="12"
              autocomplete="new-password"
            /><small class="muted"
              >12–72 байта; для букв латиницы и цифр — 12–72 символа.</small
            >
          </div>
        </div>
        <div class="form-actions">
          <button class="button primary" :disabled="saving">
            {{
              saving
                ? "Создаём…"
                : appointing
                  ? "Назначить руководителя"
                  : "Создать организацию и руководителя"
            }}</button
          ><button class="button" type="button" @click="closeCreate">
            Отмена
          </button>
        </div>
      </form>
    </section>
  </div>
</template>
