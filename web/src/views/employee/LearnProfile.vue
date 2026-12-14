<script setup lang="ts">
import { onMounted, reactive, ref } from "vue";
import { RouterLink, useRouter } from "vue-router";
import { request, changeAccountPassword, clearSession, logout, type Row } from "../../api";
import { validateForm } from "../../forms";
import { date } from "../../employee/helpers";
import { theme, toggleTheme } from "../../theme";
import { canInstall, installApp, standalone } from "../../install";
import EmployeeState from "../../employee/EmployeeState.vue";
const router = useRouter(),
  profile = ref<Row>({}),
  loading = ref(true),
  saving = ref(false),
  error = ref(""),
  formError = ref(""),
  contactSuccess = ref(""),
  passwordError = ref(""),
  passwordSaving = ref(false);
const contacts = reactive({
    phone_number: "",
    telegram: "",
    whatsapp: "",
    vk: "",
  }),
  password = reactive({
    current_password: "",
    new_password: "",
    confirmation: "",
  });
async function load() {
  loading.value = true;
  error.value = "";
  try {
    updateProfile(await request<Row>("/employee/profile"));
  } catch (cause) {
    error.value = (cause as Error).message;
  } finally {
    loading.value = false;
  }
}
function updateProfile(value: Row) {
  profile.value = value;
  for (const key of Object.keys(contacts) as (keyof typeof contacts)[])
    contacts[key] = value[key] || "";
}
async function save() {
  if (!validateForm("#learn-profile-form") || saving.value) return;
  saving.value = true;
  formError.value = "";
  contactSuccess.value = "";
  try {
    const updated = await request<Row>("/employee/profile", {
      method: "PATCH",
      body: Object.fromEntries(
        Object.entries(contacts).map(([key, value]) => [
          key,
          value.trim() || null,
        ]),
      ),
    });
    if (updated.requires_reauth) {
      clearSession();
      await router.replace({
        path: "/login",
        query: { reason: "profile-updated", next: "/learn/profile" },
      });
      return;
    }
    updateProfile(updated);
    contactSuccess.value = "Контакты сохранены.";
  } catch (cause) {
    formError.value = (cause as Error).message;
  } finally {
    saving.value = false;
  }
}
async function changePassword() {
  if (!validateForm("#learn-password-form") || passwordSaving.value) return;
  if (password.new_password !== password.confirmation) {
    passwordError.value = "Новый пароль и подтверждение не совпадают.";
    return;
  }
  passwordSaving.value = true;
  passwordError.value = "";
  try {
    await changeAccountPassword(password.current_password, password.new_password);
    await router.replace({
      path: "/login",
      query: { reason: "password-updated", next: "/learn/profile" },
    });
  } catch (cause) {
    passwordError.value = (cause as Error).message;
  } finally {
    passwordSaving.value = false;
    password.current_password = "";
    password.new_password = "";
    password.confirmation = "";
  }
}
async function exit() {
  formError.value = "";
  try {
    await logout();
    await router.replace("/login");
  } catch (cause) {
    formError.value = (cause as Error).message;
  }
}
onMounted(load);
</script>
<template>
  <div class="page-head">
    <div>
      <h1>Мой профиль</h1>
      <p>Личные данные, контакты и настройки приложения</p>
    </div>
    <button class="button" type="button" @click="exit">Выйти</button>
  </div>
  <EmployeeState :loading="loading" :error="error" @retry="load"
    ><div class="learn-profile-head">
      <span class="learn-profile-placeholder" aria-hidden="true"
        >{{ String(profile.first_name || "").slice(0, 1)
        }}{{ String(profile.last_name || "").slice(0, 1) }}</span
      >
      <div>
        <h2>
          {{
            [profile.last_name, profile.first_name, profile.middle_name]
              .filter(Boolean)
              .join(" ")
          }}
        </h2>
        <span class="muted">{{ profile.position || "Сотрудник" }}</span>
      </div>
    </div>
    <dl class="learn-profile-meta">
      <div>
        <dt>Организация</dt>
        <dd>{{ profile.organization_name || "—" }}</dd>
      </div>
      <div>
        <dt>Подразделение</dt>
        <dd>{{ profile.subdivision_name || "—" }}</dd>
      </div>
      <div>
        <dt>Эл. почта</dt>
        <dd>{{ profile.email || "—" }}</dd>
      </div>
      <div>
        <dt>Дата найма</dt>
        <dd>{{ profile.hired_at ? date(String(profile.hired_at).slice(0, 10)) : "—" }}</dd>
      </div>
    </dl>
    <div class="page-actions">
      <RouterLink to="/learn/results" class="button">Мои результаты</RouterLink
      ><RouterLink to="/settings" class="button"
        >Сеансы и вход</RouterLink
      >
    </div>
    <section class="settings-row">
      <div class="settings-label">
        <h2>Контакты</h2>
        <p>Команда использует эти данные для связи с вами.</p>
      </div>
      <form
        id="learn-profile-form"
        class="settings-panel"
        @submit.prevent="save"
      >
        <div v-if="formError" class="error-box" role="alert">
          {{ formError }}
        </div>
        <div v-if="contactSuccess" class="notice-box success-box" role="status">
          {{ contactSuccess }}
        </div>
        <div class="field-grid">
          <div class="field">
            <label for="learn-phone">Телефон</label
            ><input
              id="learn-phone"
              v-model="contacts.phone_number"
              class="input"
              type="tel"
              placeholder="+79990000000"
            />
          </div>
          <div class="field">
            <label for="learn-telegram">Telegram</label
            ><input
              id="learn-telegram"
              v-model="contacts.telegram"
              class="input"
              placeholder="@username"
              maxlength="255"
            />
          </div>
          <div class="field">
            <label for="learn-whatsapp">WhatsApp</label
            ><input
              id="learn-whatsapp"
              v-model="contacts.whatsapp"
              class="input"
              type="tel"
              placeholder="+79990000000"
              maxlength="255"
            />
          </div>
          <div class="field">
            <label for="learn-vk">ВКонтакте</label
            ><input
              id="learn-vk"
              v-model="contacts.vk"
              class="input"
              maxlength="255"
            />
          </div>
        </div>
        <div class="form-actions">
          <button class="button primary" :disabled="saving">
            {{ saving ? "Сохраняем…" : "Сохранить контакты" }}
          </button>
        </div>
      </form>
    </section>
    <section class="settings-row">
      <div class="settings-label">
        <h2>Пароль</h2>
        <p>После смены пароля действующие сеансы завершатся.</p>
      </div>
      <form
        id="learn-password-form"
        class="settings-panel"
        @submit.prevent="changePassword"
      >
        <div v-if="passwordError" class="error-box" role="alert">
          {{ passwordError }}
        </div>
        <div class="field">
          <label for="learn-current-password">Текущий пароль</label
          ><input
            id="learn-current-password"
            v-model="password.current_password"
            class="input"
            type="password"
            autocomplete="current-password"
            required
          />
        </div>
        <div class="field">
          <label for="learn-new-password">Новый пароль</label
          ><input
            id="learn-new-password"
            v-model="password.new_password"
            class="input"
            type="password"
            autocomplete="new-password"
            minlength="12"
            required
          /><small class="muted"
            >12–72 байта; для латиницы и цифр — 12–72 символа.</small
          >
        </div>
        <div class="field">
          <label for="learn-password-confirmation">Подтверждение пароля</label
          ><input
            id="learn-password-confirmation"
            v-model="password.confirmation"
            class="input"
            type="password"
            autocomplete="new-password"
            minlength="12"
            required
          />
        </div>
        <div class="form-actions">
          <button class="button" :disabled="passwordSaving">
            {{ passwordSaving ? "Меняем…" : "Изменить пароль" }}
          </button>
        </div>
      </form>
    </section>
    <section class="settings-row">
      <div class="settings-label">
        <h2>Внешний вид и установка</h2>
        <p>Один интерфейс на компьютере и телефоне.</p>
      </div>
      <div class="settings-panel">
        <div class="switch-row">
          <span
            ><strong>Тема интерфейса</strong
            ><small>{{ theme === "light" ? "Светлая" : "Тёмная" }}</small></span
          ><button class="button small" type="button" @click="toggleTheme">
            Переключить
          </button>
        </div>
        <div class="switch-row">
          <span
            ><strong>Приложение на устройстве</strong
            ><small>{{
              standalone
                ? "Установлено"
                : "Установите через меню браузера «Добавить на главный экран»"
            }}</small></span
          ><button
            v-if="canInstall"
            class="button small"
            type="button"
            @click="installApp"
          >
            Установить
          </button>
        </div>
      </div>
    </section></EmployeeState
  >
</template>
