<script setup lang="ts">
import { onMounted, ref } from "vue";
import { allRows, rows, type Row } from "../api";
const props = defineProps<{
  modelValue: {
    user_id: string;
    subdivision_id: string;
    course_id: string;
    from: string;
    to: string;
  };
}>();
const emit = defineEmits<{
  "update:modelValue": [
    value: {
      user_id: string;
      subdivision_id: string;
      course_id: string;
      from: string;
      to: string;
    },
  ];
  apply: [];
}>();
const users = ref<Row[]>([]),
  subdivisions = ref<Row[]>([]),
  courses = ref<Row[]>([]),
  loadError = ref("");
async function loadOptions() {
  loadError.value = "";
  try {
    const [u, s, c] = await Promise.all([
      allRows("/admin/users?role=employee"),
      allRows("/admin/subdivisions"),
      allRows("/admin/courses"),
    ]);
    users.value = rows(u);
    subdivisions.value = rows(s);
    courses.value = rows(c);
  } catch (cause) {
    loadError.value = (cause as Error).message;
  }
}
onMounted(loadOptions);
function change(key: string, value: string) {
  emit("update:modelValue", { ...props.modelValue, [key]: value });
}
</script>
<template>
  <form class="toolbar" @submit.prevent="emit('apply')">
    <div
      v-if="loadError"
      class="error-box"
      role="alert"
      style="flex-basis: 100%"
    >
      Не удалось загрузить варианты фильтров: {{ loadError }}
      <button class="link" type="button" @click="loadOptions">Повторить</button>
    </div>
    <select
      :value="modelValue.user_id"
      style="max-width: 195px"
      aria-label="Сотрудник"
      @change="change('user_id', ($event.target as HTMLSelectElement).value)"
    >
      <option value="">Все сотрудники</option>
      <option v-for="user in users" :key="user.id" :value="user.id">
        {{ user.last_name }} {{ user.first_name }}
      </option></select
    ><select
      :value="modelValue.subdivision_id"
      style="max-width: 195px"
      aria-label="Подразделение"
      @change="
        change('subdivision_id', ($event.target as HTMLSelectElement).value)
      "
    >
      <option value="">Все подразделения</option>
      <option v-for="sub in subdivisions" :key="sub.id" :value="sub.id">
        {{ sub.name }}
      </option></select
    ><select
      :value="modelValue.course_id"
      style="max-width: 195px"
      aria-label="Курс"
      @change="change('course_id', ($event.target as HTMLSelectElement).value)"
    >
      <option value="">Все курсы</option>
      <option v-for="course in courses" :key="course.id" :value="course.id">
        {{ course.title }}
      </option></select
    ><input
      :value="modelValue.from"
      class="input"
      type="date"
      style="max-width: 155px"
      aria-label="Дата с"
      @change="change('from', ($event.target as HTMLInputElement).value)"
    /><input
      :value="modelValue.to"
      class="input"
      type="date"
      style="max-width: 155px"
      aria-label="Дата по"
      @change="change('to', ($event.target as HTMLInputElement).value)"
    /><button class="button" type="submit">Применить</button>
  </form>
</template>
