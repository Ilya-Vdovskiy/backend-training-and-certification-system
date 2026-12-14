<script setup lang="ts">
import { computed, onMounted, reactive, ref } from "vue";
import { allRows, request, session, type List, type Row } from "../api";
import { vModalFocus } from "../modalFocus";

type Step = {
  title: string;
  content_type: "course" | "exam";
  course_id: string;
  exam_id: string;
  offset_days: number | "";
  due_days: number | "";
};

const items = ref<Row[]>([]);
const options = reactive({ subdivisions: [] as Row[], courses: [] as Row[], exams: [] as Row[], users: [] as Row[] });
const loading = ref(true);
const saving = ref(false);
const error = ref("");
const formError = ref("");
const notice = ref("");
const editing = ref("");
const open = ref(false);
const enrollItem = ref<Row | null>(null);
const enrollUser = ref("");
const total = ref(0);
const offset = ref(0);
const position = ref("");
const form = reactive({
  title: "",
  description: "",
  subdivision_id: "",
  kind: "onboarding",
  base_date: "enrollment",
  recurrence_days: "" as number | "",
  is_active: true,
  position_names: [] as string[],
  steps: [] as Step[],
});

const positionSuggestions = computed(() => {
  const names = new Map<string, string>();
  for (const user of options.users) {
    if (form.subdivision_id && user.subdivision_id !== form.subdivision_id) continue;
    const name = user.position?.trim();
    if (name) names.set(name.toLowerCase(), name);
  }
  return [...names.values()].sort((a, b) => a.localeCompare(b, "ru"));
});
const enrollOptions = computed(() => options.users.filter((user) =>
  ["active", "training"].includes(user.status) &&
  (!enrollItem.value?.subdivision_id || user.subdivision_id === enrollItem.value.subdivision_id),
));

async function load() {
  loading.value = true;
  error.value = "";
  try {
    const data = await request<List>(`/admin/programs?limit=50&offset=${offset.value}`);
    items.value = data.items || [];
    total.value = data.total ?? items.value.length;
  } catch (cause) {
    error.value = (cause as Error).message;
  } finally {
    loading.value = false;
  }
}

async function loadOptions() {
  const [subdivisions, courses, exams, users] = await Promise.all([
    allRows("/admin/subdivisions"),
    allRows("/admin/courses"),
    allRows("/admin/exams"),
    allRows("/admin/users?role=employee"),
  ]);
  options.subdivisions = subdivisions.filter((row) => row.is_active && !row.archived_at);
  options.courses = courses.filter((row) => row.status === "published");
  options.exams = exams.filter((row) => row.is_active);
  options.users = users;
}

let baseline = "";
function addStep() {
  form.steps.push({ title: "", content_type: "course", course_id: "", exam_id: "", offset_days: 0, due_days: 7 });
}

async function edit(item?: Row) {
  editing.value = item?.id || "";
  formError.value = "";
  position.value = "";
  Object.assign(form, {
    title: item?.title || "",
    description: item?.description || "",
    subdivision_id: item?.subdivision_id || "",
    kind: item?.kind || "onboarding",
    base_date: item?.base_date || "enrollment",
    recurrence_days: item?.recurrence_days ?? "",
    is_active: item?.is_active ?? true,
    position_names: [...(item?.position_names || [])],
    steps: (item?.steps || []).map((step: Row) => ({
      title: step.title,
      content_type: step.exam_id ? "exam" : "course",
      course_id: step.course_id || "",
      exam_id: step.exam_id || "",
      offset_days: step.offset_days,
      due_days: step.due_days,
    })),
  });
  if (!form.steps.length) addStep();
  baseline = JSON.stringify(form);
  open.value = true;
  try {
    await loadOptions();
    if (!item && session.user?.role === "admin" && options.subdivisions.length === 1 && !form.subdivision_id) {
      form.subdivision_id = options.subdivisions[0]!.id;
      baseline = JSON.stringify(form);
    }
  } catch (cause) {
    formError.value = (cause as Error).message;
  }
}

function closeEditor() {
  if (saving.value) return;
  if ((position.value.trim() || JSON.stringify(form) !== baseline) && !confirm("Закрыть форму и потерять изменения?")) return;
  open.value = false;
}

function addPosition() {
  const value = position.value.trim();
  if (value && !form.position_names.some((name) => name.toLowerCase() === value.toLowerCase())) {
    form.position_names.push(value);
  }
  position.value = "";
}

async function save() {
  if (saving.value || !form.steps.length) return;
  addPosition();
  formError.value = "";
  saving.value = true;
  try {
    await request(`/admin/programs${editing.value ? "/" + editing.value : ""}`, {
      method: editing.value ? "PUT" : "POST",
      body: {
        title: form.title.trim(),
        description: form.description,
        subdivision_id: form.subdivision_id || null,
        is_active: form.is_active,
        kind: form.kind,
        base_date: form.base_date,
        recurrence_days: form.recurrence_days === "" ? null : Number(form.recurrence_days),
        position_names: form.position_names,
        steps: form.steps.map((step) => ({
          title: step.title.trim(),
          course_id: step.content_type === "course" ? step.course_id : null,
          exam_id: step.content_type === "exam" ? step.exam_id : null,
          offset_days: Number(step.offset_days),
          due_days: Number(step.due_days),
        })),
      },
    });
    open.value = false;
    notice.value = "Программа сохранена.";
    await load();
  } catch (cause) {
    formError.value = (cause as Error).message;
  } finally {
    saving.value = false;
  }
}

async function run(item: Row) {
  saving.value = true;
  error.value = "";
  try {
    await request(`/admin/programs/${item.id}/run`, { method: "POST" });
    notice.value = "Правила программы обработаны.";
    await load();
  } catch (cause) {
    error.value = (cause as Error).message;
  } finally {
    saving.value = false;
  }
}

async function openEnrollment(item: Row) {
  enrollItem.value = item;
  enrollUser.value = "";
  formError.value = "";
  try {
    options.users = await allRows("/admin/users?role=employee");
  } catch (cause) {
    formError.value = (cause as Error).message;
  }
}

function closeEnrollment() {
  if (!saving.value) enrollItem.value = null;
}

async function enroll() {
  if (saving.value || !enrollItem.value || !enrollUser.value) return;
  saving.value = true;
  formError.value = "";
  try {
    await request(`/admin/programs/${enrollItem.value.id}/enroll`, {
      method: "POST",
      body: { user_id: enrollUser.value },
    });
    notice.value = "Программа назначена. Если цикл уже был выдан, он сохранён.";
    enrollItem.value = null;
    await load();
  } catch (cause) {
    formError.value = (cause as Error).message;
  } finally {
    saving.value = false;
  }
}

function changePage(direction: number) {
  offset.value = Math.max(0, offset.value + direction * 50);
  void load();
}

onMounted(load);
</script>

<template>
  <div class="page-head">
    <div><h1>Программы обучения</h1><p>Учебные этапы, сроки и повторные циклы для сотрудников</p></div>
    <button class="button primary" :disabled="saving" @click="edit()">Создать программу</button>
  </div>
  <div v-if="notice" class="notice-box success-box" role="status">{{ notice }}</div>
  <div v-if="error" class="error-box" role="alert">{{ error }} <button class="link" @click="load">Повторить</button></div>
  <div v-if="loading" class="loading">Загружаем программы…</div>
  <div v-else-if="!items.length && !error" class="empty">Программ пока нет.</div>
  <div v-else-if="!error" class="table-wrap">
    <table class="data-table">
      <thead><tr><th>Название</th><th>Этапы и циклы</th><th>Состояние</th><th class="align-right">Действия</th></tr></thead>
      <tbody>
        <tr v-for="item in items" :key="item.id">
          <td class="row-title">{{ item.title }}<div class="row-subtitle">{{ item.description || (item.kind === 'recertification' ? 'Переаттестация' : 'Ввод в должность') }}</div></td>
          <td>{{ item.steps?.length || 0 }} этапов · {{ item.recurrence_days ? `каждые ${item.recurrence_days} дн.` : 'один цикл' }}<div class="row-subtitle">Выдано циклов {{ item.enrollment_count || 0 }}</div></td>
          <td>{{ item.is_active ? 'Действует' : 'Выключена' }}</td>
          <td class="align-right">
            <div class="program-actions">
              <button class="link small" :disabled="saving" @click="edit(item)">Изменить</button>
              <button class="link small" :disabled="saving || !item.is_active" @click="run(item)">Обработать правила</button>
              <button class="link small" :disabled="saving || !item.is_active" @click="openEnrollment(item)">Назначить</button>
            </div>
          </td>
        </tr>
      </tbody>
    </table>
  </div>
  <div v-if="total > 50" class="pagination">
    <span>{{ offset + 1 }}–{{ offset + items.length }} из {{ total }}</span>
    <button class="button small" :disabled="!offset" @click="changePage(-1)">Назад</button>
    <button class="button small" :disabled="offset + 50 >= total" @click="changePage(1)">Далее</button>
  </div>

  <div v-if="open" class="side-panel" @click.self="closeEditor">
    <section v-modal-focus="closeEditor" class="side-panel-content" role="dialog" aria-modal="true" aria-labelledby="program-editor-title">
      <div class="side-panel-head">
        <h2 id="program-editor-title">{{ editing ? 'Редактирование программы' : 'Новая программа' }}</h2>
        <button class="icon-button" type="button" aria-label="Закрыть" :disabled="saving" @click="closeEditor">×</button>
      </div>
      <div v-if="formError" class="error-box" role="alert">{{ formError }}</div>
      <form class="stack" @submit.prevent="save">
        <div class="field">
          <label for="program-title">Название</label>
          <input id="program-title" v-model="form.title" class="input" maxlength="200" required />
          <small class="muted">Это название сотрудник увидит в «Моих программах».</small>
        </div>
        <div class="field">
          <label for="program-description">Описание</label>
          <textarea id="program-description" v-model="form.description" class="input" rows="3" maxlength="10000" />
          <small class="muted">Краткая цель программы для тех, кто управляет обучением.</small>
        </div>
        <div class="field">
          <label for="program-kind">Тип программы</label>
          <select id="program-kind" v-model="form.kind">
            <option value="onboarding">Ввод в должность</option><option value="recertification">Переаттестация</option>
          </select>
          <small class="muted">«Ввод в должность» подходит для адаптации, «Переаттестация» — для повторной проверки знаний. Круг сотрудников и расписание задаются ниже.</small>
        </div>
        <fieldset class="stack editor-fieldset">
          <legend>Кому назначать</legend>
          <div class="field">
            <label for="program-subdivision">Подразделение</label>
            <select id="program-subdivision" v-model="form.subdivision_id" :required="session.user?.role !== 'owner'">
              <option value="">{{ session.user?.role === 'owner' ? 'Вся организация' : 'Выберите подразделение' }}</option>
              <option v-for="subdivision in options.subdivisions" :key="subdivision.id" :value="subdivision.id">{{ subdivision.name }}</option>
            </select>
            <small class="muted">При выборе подразделения программа назначается только его сотрудникам.</small>
          </div>
          <div class="field">
            <label for="program-position">Должности</label>
            <div class="program-actions">
              <input id="program-position" v-model="position" class="input" list="program-position-names" maxlength="50" @keydown.enter.prevent="addPosition" />
              <button type="button" class="button" :disabled="!position.trim()" @click="addPosition">Добавить</button>
            </div>
            <datalist id="program-position-names"><option v-for="name in positionSuggestions" :key="name" :value="name" /></datalist>
            <div v-if="form.position_names.length" class="program-actions position-list">
              <button v-for="(name, index) in form.position_names" :key="name" type="button" class="button small" :aria-label="`Удалить должность ${name}`" @click="form.position_names.splice(index, 1)">{{ name }} ×</button>
            </div>
            <small class="muted">Укажите должности так, как они записаны в карточках сотрудников. Пустой список подходит для всех сотрудников выбранной области.</small>
          </div>
        </fieldset>
        <fieldset class="stack editor-fieldset">
          <legend>Расписание</legend>
          <div class="field">
            <label for="program-base-date">Дата отсчёта</label>
            <select id="program-base-date" v-model="form.base_date">
              <option value="enrollment">Назначение программы</option><option value="hire">Приём на работу</option>
            </select>
            <small class="muted">Этапы открываются через указанное число дней после этой даты. Если дата найма в карточке пустая, отсчёт начнётся с назначения.</small>
          </div>
          <div class="field">
            <label for="program-recurrence">Повторять каждые, дней</label>
            <input id="program-recurrence" v-model="form.recurrence_days" class="input" type="number" min="1" max="3650" />
            <small class="muted">Например, 90 — новый цикл каждые 90 дней. Пустое поле оставляет один цикл.</small>
          </div>
        </fieldset>
        <div class="stack">
          <h3>Этапы обучения</h3>
          <fieldset v-for="(step, index) in form.steps" :key="index" class="stack editor-fieldset">
            <legend>Этап {{ index + 1 }}</legend>
            <div class="field"><label :for="`program-step-title-${index}`">Название этапа</label><input :id="`program-step-title-${index}`" v-model="step.title" class="input" maxlength="200" required /></div>
            <div class="field">
              <label :for="`program-step-type-${index}`">Тип обучения</label>
              <select :id="`program-step-type-${index}`" v-model="step.content_type"><option value="course">Курс</option><option value="exam">Тест</option></select>
              <small class="muted">Для курса сотрудник изучает материалы и сдаёт его тесты, если они есть. Для теста достаточно сдать выбранный тест.</small>
            </div>
            <div v-if="step.content_type === 'course'" class="field">
              <label :for="`program-step-course-${index}`">Курс</label>
              <select :id="`program-step-course-${index}`" v-model="step.course_id" required>
                <option value="">Выберите опубликованный курс</option>
                <option v-for="course in options.courses" :key="course.id" :value="course.id">{{ course.title }}</option>
              </select>
            </div>
            <div v-else class="field">
              <label :for="`program-step-exam-${index}`">Тест</label>
              <select :id="`program-step-exam-${index}`" v-model="step.exam_id" required>
                <option value="">Выберите активный тест</option>
                <option v-for="exam in options.exams" :key="exam.id" :value="exam.id">{{ exam.title }}</option>
              </select>
            </div>
            <div class="program-timing">
              <div class="field">
                <label :for="`program-step-offset-${index}`">Открыть через, дней</label>
                <input :id="`program-step-offset-${index}`" v-model="step.offset_days" class="input" type="number" min="0" max="3650" required />
                <small class="muted">0 открывает этап в день отсчёта.</small>
              </div>
              <div class="field">
                <label :for="`program-step-due-${index}`">Дней на выполнение</label>
                <input :id="`program-step-due-${index}`" v-model="step.due_days" class="input" type="number" min="1" max="3650" required />
                <small class="muted">Срок считается от запланированного открытия этапа.</small>
              </div>
            </div>
            <button v-if="form.steps.length > 1" class="link" type="button" @click="form.steps.splice(index, 1)">Удалить этап {{ index + 1 }}</button>
          </fieldset>
          <div><button class="button" type="button" :disabled="form.steps.length >= 100" @click="addStep">Добавить этап</button></div>
        </div>
        <div>
          <label class="inline-check"><input v-model="form.is_active" type="checkbox" /> Программа действует</label>
          <small class="muted">После сохранения действующая программа автоматически назначается подходящим сотрудникам.</small>
        </div>
        <div class="form-actions">
          <button class="button primary" :disabled="saving">{{ saving ? 'Сохраняем…' : 'Сохранить программу' }}</button>
          <button class="button" type="button" :disabled="saving" @click="closeEditor">Отмена</button>
        </div>
      </form>
    </section>
  </div>

  <div v-if="enrollItem" class="side-panel" @click.self="closeEnrollment">
    <section v-modal-focus="closeEnrollment" class="side-panel-content" role="dialog" aria-modal="true" aria-labelledby="program-enroll-title">
      <div class="side-panel-head">
        <div><h2 id="program-enroll-title">Назначить программу</h2><p>{{ enrollItem.title }}</p></div>
        <button class="icon-button" type="button" aria-label="Закрыть" :disabled="saving" @click="closeEnrollment">×</button>
      </div>
      <div v-if="formError" class="error-box" role="alert">{{ formError }}</div>
      <form @submit.prevent="enroll">
        <div class="field"><label for="program-employee">Сотрудник</label>
          <select id="program-employee" v-model="enrollUser" required>
            <option value="">Выберите сотрудника</option>
            <option v-for="user in enrollOptions" :key="user.id" :value="user.id">{{ user.last_name }} {{ user.first_name }}</option>
          </select>
          <small class="muted">При назначении учитываются должность и подразделение сотрудника.</small>
        </div>
        <div class="form-actions"><button class="button primary" :disabled="saving || !enrollUser">Назначить</button></div>
      </form>
    </section>
  </div>
</template>

<style scoped>
.program-actions { display: flex; flex-wrap: wrap; align-items: center; gap: 8px; }
td .program-actions { justify-content: flex-end; }
.program-actions .input { flex: 1 1 180px; }
.position-list { margin-top: 4px; }
.editor-fieldset > legend { font-weight: 600; margin-bottom: 6px; }
.program-timing { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 16px; }
@media (max-width: 640px) {
  .program-timing { grid-template-columns: 1fr; }
}
</style>
