<script setup lang="ts">
import { onMounted, reactive, ref } from "vue";
import { request, rows, session, type Row } from "../api";
import { validateForm } from "../forms";
import UploadField from "../components/UploadField.vue";
const form = reactive<Row>({
    name: "",
    email: "",
    phone_number: "",
    venue_type: "other",
    city: "",
    street: "",
    house_number: "",
    logo_url: "",
  }),
  id = ref(""),
  loading = ref(true),
  saving = ref(false),
  uploading = ref(false),
  error = ref(""),
  success = ref("");
async function load() {
  loading.value = true;
  error.value = "";
  try {
    const list = rows(await request<Row[]>("/admin/organizations"));
    const org =
      list.find((item) => item.id === session.user?.organization_id) || list[0];
    if (!org) throw new Error("Организация не найдена.");
    id.value = org.id;
    for (const key of Object.keys(form)) form[key] = org[key] || "";
  } catch (cause) {
    error.value = (cause as Error).message;
  } finally {
    loading.value = false;
  }
}
async function save() {
  if (!validateForm("#organization-form")) return;
  saving.value = true;
  error.value = "";
  success.value = "";
  try {
    await request(`/admin/organizations/${id.value}`, {
      method: "PATCH",
      body: {
        ...form,
        phone_number: form.phone_number?.trim() || null,
        logo_url: form.logo_url || null,
      },
    });
    if (session.user) session.user.organization_name = form.name;
    success.value = "Данные организации сохранены.";
  } catch (cause) {
    error.value = (cause as Error).message;
  } finally {
    saving.value = false;
  }
}
onMounted(load);
</script>
<template>
  <div class="page-head">
    <div>
      <h1>Организация</h1>
      <p>Название, контакты и адрес вашей площадки</p>
    </div>
  </div>
  <div v-if="error" class="error-box" role="alert">
    {{ error }} <button class="link" @click="load">Повторить</button>
  </div>
  <div v-if="success" class="notice-box success-box" role="status">
    {{ success }}
  </div>
  <div v-if="loading" class="loading">Загружаем организацию…</div>
  <form
    v-else-if="id"
    id="organization-form"
    class="panel"
    @submit.prevent="save"
  >
    <div class="field-grid">
      <div class="field span-2">
        <UploadField
          v-model="form.logo_url"
          kind="image"
          label="Логотип"
          @busy="uploading = $event"
        />
      </div>
      <div class="field">
        <label for="organization-name">Название</label
        ><input
          id="organization-name"
          v-model="form.name"
          class="input"
          required
          maxlength="100"
        />
      </div>
      <div class="field">
        <label for="organization-type">Тип площадки</label
        ><select id="organization-type" v-model="form.venue_type" required>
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
        <label for="organization-email">Эл. почта</label
        ><input
          id="organization-email"
          v-model="form.email"
          class="input"
          type="email"
          required
        />
      </div>
      <div class="field">
        <label for="organization-phone">Телефон</label
        ><input
          id="organization-phone"
          v-model="form.phone_number"
          class="input"
          type="tel"
        />
      </div>
      <div class="field">
        <label for="organization-city">Город</label
        ><input
          id="organization-city"
          v-model="form.city"
          class="input"
          required
        />
      </div>
      <div class="field">
        <label for="organization-street">Улица</label
        ><input
          id="organization-street"
          v-model="form.street"
          class="input"
          required
        />
      </div>
      <div class="field">
        <label for="organization-house">Дом</label
        ><input
          id="organization-house"
          v-model="form.house_number"
          class="input"
          required
        />
      </div>
    </div>
    <div class="form-actions">
      <button class="button primary" :disabled="saving || uploading">
        {{ saving ? "Сохраняем…" : "Сохранить изменения" }}
      </button>
    </div>
  </form>
</template>
