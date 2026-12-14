<script setup lang="ts">
import { computed, onMounted, reactive, ref } from "vue";
import { useRoute, useRouter } from "vue-router";
import {
  request,
  rows,
  allRows,
  query,
  session,
  type Row,
  type List,
} from "../api";
import { validateForm } from "../forms";
import { organizationTimestamp } from "../timezone";
import { date } from "../employee/helpers";
import { vModalFocus } from "../modalFocus";
const route = useRoute(),
  router = useRouter();
const items = ref<Row[]>([]),
  courses = ref<Row[]>([]),
  exams = ref<Row[]>([]),
  users = ref<Row[]>([]),
  subdivisions = ref<Row[]>([]),
  loading = ref(true),
  saving = ref(false),
  error = ref(""),
  actionError = ref(""),
  actingOn = ref(""),
  formError = ref(""),
  success = ref(""),
  open = ref(false),
  offset = ref(0),
  total = ref(0);
const form = reactive({
  course_id: "",
  exam_id: "",
  content_type: "course",
  target_type: session.user?.role === "owner" ? "organization" : "subdivision",
  subdivision_id: "",
  user_id: "",
  due_at: "",
});
const timeZone = computed(() => session.user?.timezone || "UTC");
let formBaseline = "";
function openAssignment() {
  formBaseline = JSON.stringify(form);
  formError.value = "";
  open.value = true;
}
function closeAssignment() {
  if (saving.value) return;
  if (formBaseline !== JSON.stringify(form) && !confirm("Закрыть форму и потерять изменения?")) return;
  Object.assign(form, JSON.parse(formBaseline));
  open.value = false;
}
async function load() {
  loading.value = true;
  error.value = "";
  try {
    const [assignmentData, courseData, userData, subData, examData] =
      await Promise.all([
        request<List>(
          `/admin/assignments${query({ limit: 50, offset: offset.value })}`,
        ),
        allRows("/admin/courses"),
        allRows("/admin/users?role=employee"),
        allRows("/admin/subdivisions"),
        allRows("/admin/exams"),
      ]);
    items.value = rows(assignmentData);
    total.value = assignmentData.total ?? items.value.length;
    courses.value = rows(courseData);
    exams.value = rows(examData).filter(
      (item) => !item.course_id && item.is_active,
    );
    users.value = rows(userData);
    subdivisions.value = rows(subData);
  } catch (cause) {
    error.value = (cause as Error).message;
  } finally {
    loading.value = false;
  }
}
onMounted(() => {
  if (route.query.new === "1" || typeof route.query.course_id === "string") {
    if (typeof route.query.course_id === "string") {
      form.course_id = route.query.course_id;
      form.content_type = "course";
    }
    openAssignment();
    router.replace("/assignments");
  }
  load();
});
function targetName(item: Row) {
  return item.target_type === "organization"
    ? "Вся организация"
    : item.target_type === "subdivision"
      ? subdivisions.value.find((sub) => sub.id === item.subdivision_id)
          ?.name || "Подразделение"
      : users.value.find((user) => user.id === item.user_id)
        ? `${users.value.find((user) => user.id === item.user_id)?.last_name} ${users.value.find((user) => user.id === item.user_id)?.first_name}`
        : "Сотрудник";
}
function assignmentStatus(value: string) {
  return (
    (
      {
        assigned: "Назначено",
        active: "Назначено",
        in_progress: "В процессе",
        completed: "Завершено",
        overdue: "Просрочено",
        cancelled: "Отменено",
      } as Record<string, string>
    )[value] || value
  );
}
function canCancel(value: string) {
  return ["assigned", "in_progress", "overdue", "active"].includes(value);
}
async function save() {
  formError.value = "";
  if (saving.value || !validateForm("#assignment-form")) return;
  const body: Row = {
    content_type: form.content_type,
    ...(form.content_type === "course"
      ? { course_id: form.course_id }
      : { exam_id: form.exam_id }),
    target_type: form.target_type,
  };
  if (form.target_type === "subdivision")
    body.subdivision_id = form.subdivision_id;
  if (form.target_type === "user") body.user_id = form.user_id;
  saving.value = true;
  try {
    if (form.due_at) body.due_at = organizationTimestamp(form.due_at, timeZone.value);
    await request("/admin/assignments", { method: "POST", body });
    open.value = false;
    success.value =
      form.content_type === "course"
        ? "Курс назначен."
        : "Тест назначен.";
    await load();
  } catch (cause) {
    formError.value = (cause as Error).message;
  } finally {
    saving.value = false;
  }
}
async function changeAssignment(item: Row) {
  if (actingOn.value) return;
  const removing = item.status === "cancelled";
  const action = removing ? "Удалить" : "Отменить";
  if (!confirm(`${action} назначение «${item.course_title || item.exam_title}»?`)) return;
  actingOn.value = item.id;
  actionError.value = "";
  success.value = "";
  try {
    await request(`/admin/assignments/${item.id}${removing ? "" : "/cancel"}`, {
      method: removing ? "DELETE" : "POST",
    });
    if (removing && items.value.length === 1 && offset.value > 0) {
      offset.value = Math.max(0, offset.value - 50);
    }
    success.value = removing ? "Назначение удалено." : "Назначение отменено.";
    await load();
  } catch (cause) {
    actionError.value = (cause as Error).message;
  } finally {
    actingOn.value = "";
  }
}
function changePage(direction: number) {
  offset.value = Math.max(0, offset.value + direction * 50);
  load();
}
</script>
<template>
  <div class="page-head">
    <div>
      <h1>Назначения</h1>
      <p>Кому и когда предстоит пройти обучение</p>
    </div>
    <button
      class="button primary"
      @click="openAssignment"
    >
      Назначить обучение
    </button>
  </div>
  <div v-if="success" class="notice-box success-box" role="status">
    {{ success }}
  </div>
  <div v-if="actionError" class="error-box" role="alert">{{ actionError }}</div>
  <div v-if="error" class="error-box" role="alert">
    {{ error }} <button class="link" @click="load">Повторить</button>
  </div>
  <div v-if="loading" class="loading">Загружаем назначения…</div>
  <div v-else-if="!error && !items.length" class="empty">
    Назначений пока нет. Опубликуйте курс или включите тест и назначьте его
    команде.
  </div>
  <div v-else-if="!error" class="table-wrap">
    <table class="data-table">
      <thead>
        <tr>
          <th>Курс / тест</th>
          <th>Кому</th>
          <th>Срок</th>
          <th>Состояние</th>
          <th class="align-right">Действия</th>
        </tr>
      </thead>
      <tbody>
        <tr v-for="item in items" :key="item.id">
          <td>
            <div class="row-title">
              {{ item.course_title || item.exam_title || "Обучение" }}
            </div>
            <div class="row-subtitle">
              {{ item.content_type === "exam" ? "Тест" : "Курс" }} ·
              {{ date(item.assigned_at, true) }}
              <span v-if="item.linked_exam_ids?.length">
                · тестов: {{ item.linked_exam_ids.length }}</span
              >
            </div>
          </td>
          <td>{{ targetName(item) }}</td>
          <td>{{ item.due_at ? date(item.due_at, true) : "—" }}</td>
          <td>
            <span
              class="badge"
              :class="
                item.status === 'assigned' ||
                item.status === 'active' ||
                item.status === 'completed'
                  ? 'positive'
                  : item.status === 'cancelled' || item.status === 'overdue'
                    ? 'negative'
                    : item.status === 'in_progress'
                      ? 'warning'
                      : ''
              "
              >{{ assignmentStatus(item.status) }}</span
            >
          </td>
          <td class="align-right">
            <button
              v-if="item.status === 'cancelled' || canCancel(item.status)"
              class="link small"
              style="color: var(--negative)"
              :disabled="!!actingOn"
              @click="changeAssignment(item)"
            >
              {{ item.status === "cancelled" ? "Удалить" : "Отменить" }}
            </button>
          </td>
        </tr>
      </tbody>
    </table>
  </div>
  <div v-if="!loading && !error && total > 50" class="pagination">
    <span>{{ offset + 1 }}–{{ offset + items.length }} из {{ total }}</span
    ><button class="button small" :disabled="!offset" @click="changePage(-1)">
      Назад</button
    ><button
      class="button small"
      :disabled="offset + 50 >= total"
      @click="changePage(1)"
    >
      Далее
    </button>
  </div>
  <div v-if="open" class="side-panel" @click.self="closeAssignment">
    <section
      v-modal-focus="closeAssignment"
      class="side-panel-content"
      role="dialog"
      aria-modal="true"
      aria-label="Назначить обучение"
    >
      <div class="side-panel-head">
        <div>
          <h1>Назначить обучение</h1>
          <p class="muted">
            Выберите курс или отдельный тест, получателей и срок.
          </p>
        </div>
        <button class="icon-button" aria-label="Закрыть" @click="closeAssignment">
          ×
        </button>
      </div>
      <div v-if="formError" class="error-box" role="alert">{{ formError }}</div>
      <form id="assignment-form" @submit.prevent="save">
        <div class="stack">
          <div class="field">
            <label for="assign-type">Тип обучения</label
            ><select id="assign-type" v-model="form.content_type" required>
              <option value="course">Курс</option>
              <option value="exam">Тест</option>
            </select>
          </div>
          <div v-if="form.content_type === 'course'" class="field">
            <label for="assign-course">Курс</label
            ><select id="assign-course" v-model="form.course_id" required>
              <option value="">Выберите опубликованный курс</option>
              <option
                v-for="course in courses.filter(
                  (item) => item.status === 'published',
                )"
                :key="course.id"
                :value="course.id"
              >
                {{ course.title }}
              </option>
            </select>
          </div>
          <div v-else class="field">
            <label for="assign-exam">Тест</label
            ><select id="assign-exam" v-model="form.exam_id" required>
              <option value="">Выберите активный тест без курса</option>
              <option v-for="exam in exams" :key="exam.id" :value="exam.id">
                {{ exam.title }}
              </option></select
            ><small class="muted"
              >Тесты, привязанные к курсу, назначаются вместе с курсом.</small
            >
          </div>
          <div class="field">
            <label for="assign-target">Получатели</label
            ><select id="assign-target" v-model="form.target_type" required>
              <option
                v-if="session.user?.role === 'owner'"
                value="organization"
              >
                Вся организация
              </option>
              <option value="subdivision">Подразделение</option>
              <option value="user">Сотрудник</option>
            </select>
          </div>
          <div v-if="form.target_type === 'subdivision'" class="field">
            <label for="assign-subdivision">Подразделение</label
            ><select
              id="assign-subdivision"
              v-model="form.subdivision_id"
              required
            >
              <option value="">Выберите подразделение</option>
              <option v-for="sub in subdivisions" :key="sub.id" :value="sub.id">
                {{ sub.name }}
              </option>
            </select>
          </div>
          <div v-if="form.target_type === 'user'" class="field">
            <label for="assign-user">Сотрудник</label
            ><select id="assign-user" v-model="form.user_id" required>
              <option value="">Выберите сотрудника</option>
              <option v-for="user in users" :key="user.id" :value="user.id">
                {{ user.last_name }} {{ user.first_name }}
              </option>
            </select>
          </div>
          <div class="field">
            <label for="assign-due">Срок завершения</label
            ><input
              id="assign-due"
              v-model="form.due_at"
              class="input"
              type="datetime-local"
            /><small class="muted"
              >Необязательно. Время организации · {{ timeZone }}</small
            >
          </div>
        </div>
        <div class="form-actions">
          <button class="button primary" :disabled="saving">
            {{ saving ? "Назначаем…" : "Назначить" }}</button
          ><button class="button" type="button" @click="closeAssignment">
            Отмена
          </button>
        </div>
      </form>
    </section>
  </div>
</template>
