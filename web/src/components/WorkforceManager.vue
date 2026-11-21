<script setup lang="ts">
import { computed, onMounted, reactive, ref } from "vue";
import { useRoute } from "vue-router";
import { request, rows, session, type Row, type List } from "../api";
import {
  workforceOptions,
  workforceLabel,
  workforceDate,
  personName,
} from "../workforce";
const route = useRoute();
const props = defineProps<{
  kind: "positions" | "programs" | "competencies" | "practice-templates";
}>();
const names: Record<string, string> = {
  positions: "Должности",
  programs: "Программы обучения",
  competencies: "Требования к навыкам",
  "practice-templates": "Практические чеклисты",
};
const title = computed(() => names[props.kind]);
const items = ref<Row[]>([]),
  options = ref<Record<string, Row[]>>({
    positions: [],
    subdivisions: [],
    courses: [],
    exams: [],
    templates: [],
    users: [],
  }),
  loading = ref(true),
  saving = ref(false),
  error = ref(""),
  notice = ref(""),
  formError = ref(""),
  open = ref(false),
  editing = ref(""),
  offset = ref(0),
  total = ref(0),
  enrollItem = ref<Row | null>(null),
  enrollUser = ref("");
const form = reactive<Row>({});
function reset(item?: Row) {
  editing.value = item?.id || "";
  Object.keys(form).forEach((key) => delete form[key]);
  Object.assign(
    form,
    {
      title: "",
      name: "",
      description: "",
      subdivision_id:
        session.user?.role === "admin"
          ? session.user?.subdivision_ids?.[0] || ""
          : "",
      is_active: true,
      kind: "onboarding",
      base_date: "enrollment",
      recurrence_days: null,
      position_ids: [],
      position_id: "",
      course_id: "",
      exam_id: "",
      practice_template_id: "",
      validity_days: null,
      steps:
        props.kind === "programs"
          ? [
              {
                title: "",
                content_type: "course",
                course_id: "",
                exam_id: "",
                offset_days: 0,
                due_days: 7,
              },
            ]
          : [{ id: crypto.randomUUID(), text: "", required: true }],
    },
    item ? JSON.parse(JSON.stringify(item)) : {},
  );
  if (props.kind === "programs")
    form.steps.forEach(
      (s: Row) => (s.content_type = s.exam_id ? "exam" : "course"),
    );
  formError.value = "";
  open.value = true;
}
async function load() {
  loading.value = true;
  error.value = "";
  try {
    const [data, opts] = await Promise.all([
      request<List>(`/admin/${props.kind}?limit=50&offset=${offset.value}`),
      workforceOptions(),
    ]);
    items.value = rows(data);
    total.value = data.total ?? items.value.length;
    options.value = opts;
  } catch (cause) {
    error.value = (cause as Error).message;
  } finally {
    loading.value = false;
  }
}
async function save() {
  formError.value = "";
  if (
    props.kind === "competencies" &&
    !form.course_id &&
    !form.exam_id &&
    !form.practice_template_id
  ) {
    formError.value =
      "Укажите курс, тест или практический чеклист для подтверждения навыка.";
    return;
  }
  if (
    props.kind === "practice-templates" &&
    !form.steps.some((step: Row) => step.required)
  ) {
    formError.value =
      "Хотя бы один критерий должен быть обязательным для зачёта.";
    return;
  }
  saving.value = true;
  formError.value = "";
  try {
    let body: Row = {};
    if (props.kind === "positions")
      body = {
        name: form.name.trim(),
        description: form.description,
        is_active: form.is_active,
      };
    else if (props.kind === "practice-templates")
      body = {
        title: form.title.trim(),
        subdivision_id: form.subdivision_id || null,
        is_active: form.is_active,
        steps: form.steps.map((s: Row) => ({
          id: s.id,
          text: s.text.trim(),
          required: s.required,
        })),
      };
    else if (props.kind === "programs")
      body = {
        title: form.title.trim(),
        description: form.description,
        subdivision_id: form.subdivision_id || null,
        is_active: form.is_active,
        kind: form.kind,
        base_date: form.base_date,
        recurrence_days: form.recurrence_days
          ? Number(form.recurrence_days)
          : null,
        position_ids: form.position_ids,
        steps: form.steps.map((s: Row) => ({
          title: s.title.trim(),
          course_id: s.content_type === "course" ? s.course_id : null,
          exam_id: s.content_type === "exam" ? s.exam_id : null,
          offset_days: Number(s.offset_days),
          due_days: Number(s.due_days),
        })),
      };
    else
      body = {
        title: form.title.trim(),
        subdivision_id: form.subdivision_id || null,
        position_id: form.position_id,
        course_id: form.course_id || null,
        exam_id: form.exam_id || null,
        practice_template_id: form.practice_template_id || null,
        validity_days: form.validity_days ? Number(form.validity_days) : null,
        is_active: form.is_active,
      };
    await request(
      `/admin/${props.kind}${editing.value ? "/" + editing.value : ""}`,
      { method: editing.value ? "PUT" : "POST", body },
    );
    open.value = false;
    notice.value =
      "Изменения сохранены. Ранее выданные программы и оценки сохранены в истории.";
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
    notice.value = "Правила обработаны. Подходящим сотрудникам выданы этапы.";
    await load();
  } catch (cause) {
    error.value = (cause as Error).message;
  } finally {
    saving.value = false;
  }
}
async function enroll() {
  if (!enrollItem.value || !enrollUser.value) return;
  saving.value = true;
  formError.value = "";
  try {
    await request(`/admin/programs/${enrollItem.value.id}/enroll`, {
      method: "POST",
      body: { user_id: enrollUser.value },
    });
    notice.value =
      "Программа назначена. Повторный запрос сохраняет текущий цикл.";
    enrollItem.value = null;
    await load();
  } catch (cause) {
    formError.value = (cause as Error).message;
  } finally {
    saving.value = false;
  }
}
function addStep() {
  form.steps.push(
    props.kind === "programs"
      ? {
          title: "",
          content_type: "course",
          course_id: "",
          exam_id: "",
          offset_days: 0,
          due_days: 7,
        }
      : { id: crypto.randomUUID(), text: "", required: true },
  );
}
onMounted(async () => {
  await load();
  if (props.kind === "programs" && route.query.renew) {
    reset();
    form.title = String(route.query.title || "Переаттестация");
    form.kind = "recertification";
    form.position_ids = route.query.position
      ? [String(route.query.position)]
      : [];
    form.subdivision_id = String(route.query.subdivision || "");
    form.steps = [];
    for (const type of ["course", "exam"]) {
      const id = route.query[type];
      if (id)
        form.steps.push({
          title:
            type === "course"
              ? "Повторное изучение курса"
              : "Повторная проверка знаний",
          content_type: type,
          course_id: type === "course" ? String(id) : "",
          exam_id: type === "exam" ? String(id) : "",
          offset_days: 0,
          due_days: 7,
        });
    }
    if (!form.steps.length) addStep();
  }
});
</script>
<template>
  <div class="page-head">
    <div>
      <h1>{{ title }}</h1>
      <p>
        {{
          kind === "positions"
            ? "Рабочая должность определяет программы и требования к навыкам."
            : kind === "programs"
              ? "Сроки, повторные циклы и точные версии учебных материалов."
              : kind === "competencies"
                ? "Подтверждения теории и практики для допуска к работе."
                : "Единые критерии наблюдения и оценки работы."
        }}
      </p>
    </div>
    <button
      v-if="kind !== 'positions' || session.user?.role === 'owner'"
      class="button primary"
      @click="reset()"
    >
      Создать
    </button>
  </div>
  <div v-if="notice" class="notice-box success-box" role="status">
    {{ notice }}
  </div>
  <div v-if="error" class="error-box" role="alert">
    {{ error }} <button class="link" @click="load">Повторить</button>
  </div>
  <div v-if="loading" class="loading">Загружаем…</div>
  <div v-else-if="!items.length && !error" class="empty">
    {{ title }} пока не настроены. Создайте первую запись, чтобы назначать
    обучение по рабочей должности.
  </div>
  <div v-else-if="!error" class="table-wrap">
    <table class="data-table">
      <thead>
        <tr>
          <th>Название</th>
          <th>
            {{
              kind === "programs"
                ? "Этапы и циклы"
                : kind === "competencies"
                  ? "Подтверждения"
                  : "Состояние"
            }}
          </th>
          <th class="align-right">Действия</th>
        </tr>
      </thead>
      <tbody>
        <tr v-for="item in items" :key="item.id">
          <td>
            <div class="row-title">{{ item.title || item.name }}</div>
            <div class="row-subtitle">
              {{
                item.position_name ||
                item.description ||
                (item.subdivision_id ? "Подразделение" : "Вся организация")
              }}
            </div>
          </td>
          <td>
            <template v-if="kind === 'programs'"
              >{{ item.steps?.length || 0 }} этапов ·
              {{
                item.recurrence_days
                  ? `каждые ${item.recurrence_days} дн.`
                  : "один цикл"
              }}
              <div class="row-subtitle">
                Участников / циклов: {{ item.enrollment_count || 0 }}
              </div></template
            ><template v-else-if="kind === 'competencies'"
              >{{
                [
                  item.course_id ? "Курс" : "",
                  item.exam_id ? "Тест" : "",
                  item.practice_template_id ? "Практика" : "",
                ]
                  .filter(Boolean)
                  .join(" + ")
              }}
              <div class="row-subtitle">
                {{
                  item.validity_days
                    ? `Срок ${item.validity_days} дн.`
                    : "Без ограничения срока"
                }}
              </div></template
            ><template v-else
              >{{ item.is_active ? "Действует" : "Выключено" }}
              <div v-if="item.version" class="row-subtitle">
                Версия {{ item.version }} · {{ item.steps.length }} критериев
              </div></template
            >
          </td>
          <td class="align-right">
            <div class="workforce-actions">
              <button
                v-if="kind !== 'positions' || session.user?.role === 'owner'"
                class="link small"
                @click="reset(item)"
              >
                Изменить</button
              ><template v-if="kind === 'programs'"
                ><button
                  class="link small"
                  :disabled="saving"
                  @click="run(item)"
                >
                  Обработать правила</button
                ><button
                  class="link small"
                  @click="
                    enrollItem = item;
                    enrollUser = '';
                    formError = '';
                  "
                >
                  Назначить
                </button></template
              >
            </div>
          </td>
        </tr>
      </tbody>
    </table>
  </div>
  <div v-if="total > 50" class="pagination">
    <span>{{ offset + 1 }}–{{ offset + items.length }} из {{ total }}</span
    ><button
      class="button small"
      :disabled="!offset"
      @click="
        offset -= 50;
        load();
      "
    >
      Назад</button
    ><button
      class="button small"
      :disabled="offset + 50 >= total"
      @click="
        offset += 50;
        load();
      "
    >
      Далее
    </button>
  </div>
  <div v-if="open" class="side-panel" @click.self="open = false">
    <section
      class="side-panel-content"
      role="dialog"
      aria-modal="true"
      :aria-label="title"
    >
      <div class="side-panel-head">
        <h1>
          {{ editing ? "Изменить" : "Создать" }}: {{ title.toLowerCase() }}
        </h1>
        <button class="icon-button" aria-label="Закрыть" @click="open = false">
          ×
        </button>
      </div>
      <div v-if="formError" class="error-box" role="alert">{{ formError }}</div>
      <form class="stack" @submit.prevent="save">
        <div class="field">
          <label :for="`${kind}-name`">Название</label
          ><input
            class="input"
            v-if="kind === 'positions'"
            :id="`${kind}-name`"
            v-model="form.name"
            required
            maxlength="50"
          /><input
            class="input"
            v-else
            :id="`${kind}-name`"
            v-model="form.title"
            required
            maxlength="200"
          />
        </div>
        <div v-if="['positions', 'programs'].includes(kind)" class="field">
          <label for="wf-description">Описание</label
          ><textarea
            id="wf-description"
            v-model="form.description"
            maxlength="10000"
            rows="3"
          />
        </div>
        <div v-if="kind !== 'positions'" class="field">
          <label for="wf-subdivision">Область действия</label
          ><select
            id="wf-subdivision"
            v-model="form.subdivision_id"
            :required="session.user?.role === 'admin'"
          >
            <option v-if="session.user?.role === 'owner'" value="">
              Вся организация
            </option>
            <option
              v-for="sub in options.subdivisions"
              :key="sub.id"
              :value="sub.id"
            >
              {{ sub.name }}
            </option>
          </select>
        </div>
        <template v-if="kind === 'programs'"
          ><div class="field">
            <label for="wf-kind">Тип программы</label
            ><select id="wf-kind" v-model="form.kind">
              <option value="onboarding">Ввод в должность</option>
              <option value="recertification">Переаттестация</option>
            </select>
          </div>
          <div class="field">
            <label for="wf-base">Отсчитывать сроки от</label
            ><select id="wf-base" v-model="form.base_date">
              <option value="enrollment">Назначения программы</option>
              <option value="hire">Даты приёма на работу</option>
            </select>
          </div>
          <div class="field">
            <label for="wf-recurrence">Повторять каждые, дней</label
            ><input
              class="input"
              id="wf-recurrence"
              v-model="form.recurrence_days"
              type="number"
              min="1"
              max="3650"
              placeholder="Один цикл"
            />
          </div>
          <div class="field">
            <label for="wf-positions">Должности</label
            ><select id="wf-positions" v-model="form.position_ids" multiple>
              <option
                v-for="position in options.positions.filter((x) => x.is_active)"
                :key="position.id"
                :value="position.id"
              >
                {{ position.name }}
              </option></select
            ><small class="muted"
              >Без выбора — все сотрудники указанной области.</small
            >
          </div></template
        >
        <template v-if="kind === 'competencies'"
          ><div class="field">
            <label for="wf-position">Должность</label
            ><select id="wf-position" v-model="form.position_id" required>
              <option value="">Выберите должность</option>
              <option
                v-for="position in options.positions.filter((x) => x.is_active)"
                :key="position.id"
                :value="position.id"
              >
                {{ position.name }}
              </option>
            </select>
          </div>
          <div class="field">
            <label for="wf-course">Курс</label
            ><select id="wf-course" v-model="form.course_id">
              <option value="">Не требуется</option>
              <option
                v-for="course in options.courses"
                :key="course.id"
                :value="course.id"
              >
                {{ course.title }} · v{{ course.version || 1 }}
              </option>
            </select>
          </div>
          <div class="field">
            <label for="wf-exam">Тест</label
            ><select id="wf-exam" v-model="form.exam_id">
              <option value="">Не требуется</option>
              <option
                v-for="exam in options.exams"
                :key="exam.id"
                :value="exam.id"
              >
                {{ exam.title }}
              </option>
            </select>
          </div>
          <div class="field">
            <label for="wf-template">Практический чеклист</label
            ><select id="wf-template" v-model="form.practice_template_id">
              <option value="">Не требуется</option>
              <option
                v-for="template in options.templates"
                :key="template.id"
                :value="template.id"
              >
                {{ template.title }}
              </option>
            </select>
          </div>
          <p class="muted">
            Укажите хотя бы одно подтверждение. Для продления используется новая
            программа переаттестации и новая оценка практики.
          </p>
          <div class="field">
            <label for="wf-validity">Срок действия, дней</label
            ><input
              class="input"
              id="wf-validity"
              v-model="form.validity_days"
              type="number"
              min="1"
              max="3650"
              placeholder="Без ограничения"
            /></div
        ></template>
        <template v-if="kind === 'programs' || kind === 'practice-templates'"
          ><h2>
            {{ kind === "programs" ? "Этапы программы" : "Критерии оценки" }}
          </h2>
          <fieldset
            v-for="(step, index) in form.steps"
            :key="step.id || index"
            class="stack editor-fieldset"
          >
            <legend>
              {{ Number(index) + 1 }}.
              {{ kind === "programs" ? "Этап" : "Критерий" }}
            </legend>
            <template v-if="kind === 'programs'"
              ><label :for="`step-title-${index}`">Название этапа</label
              ><input
                class="input"
                :id="`step-title-${index}`"
                v-model="step.title"
                required
                maxlength="200" /><label :for="`step-type-${index}`"
                >Обучение</label
              ><select :id="`step-type-${index}`" v-model="step.content_type">
                <option value="course">Курс и привязанные тесты</option>
                <option value="exam">Тест</option></select
              ><select
                v-if="step.content_type === 'course'"
                v-model="step.course_id"
                aria-label="Курс этапа"
                required
              >
                <option value="">Выберите курс</option>
                <option
                  v-for="course in options.courses"
                  :key="course.id"
                  :value="course.id"
                >
                  {{ course.title }} · v{{ course.version || 1 }}
                </option></select
              ><select
                v-else
                v-model="step.exam_id"
                aria-label="Тест этапа"
                required
              >
                <option value="">Выберите тест</option>
                <option
                  v-for="exam in options.exams"
                  :key="exam.id"
                  :value="exam.id"
                >
                  {{ exam.title }}
                </option></select
              ><label :for="`step-offset-${index}`">Открыть через, дней</label
              ><input
                class="input"
                :id="`step-offset-${index}`"
                v-model="step.offset_days"
                type="number"
                min="0"
                max="3650"
                required /><label :for="`step-due-${index}`"
                >Дней на выполнение</label
              ><input
                class="input"
                :id="`step-due-${index}`"
                v-model="step.due_days"
                type="number"
                min="1"
                max="3650"
                required /></template
            ><template v-else
              ><label :for="`rubric-${index}`">Наблюдаемый результат</label
              ><textarea
                :id="`rubric-${index}`"
                v-model="step.text"
                required
                maxlength="500"
              /><label class="inline-check"
                ><input v-model="step.required" type="checkbox" />Обязателен для
                зачёта</label
              ></template
            ><button
              v-if="form.steps.length > 1"
              class="link small"
              type="button"
              @click="form.steps.splice(index, 1)"
            >
              Удалить
            </button>
          </fieldset>
          <button
            class="button"
            type="button"
            :disabled="form.steps.length >= 100"
            @click="addStep"
          >
            Добавить {{ kind === "programs" ? "этап" : "критерий" }}
          </button></template
        ><label class="inline-check"
          ><input v-model="form.is_active" type="checkbox" />Действует</label
        >
        <div class="form-actions">
          <button class="button primary" :disabled="saving">
            {{ saving ? "Сохраняем…" : "Сохранить" }}</button
          ><button class="button" type="button" @click="open = false">
            Отмена
          </button>
        </div>
      </form>
    </section>
  </div>
  <div v-if="enrollItem" class="side-panel" @click.self="enrollItem = null">
    <section
      class="side-panel-content"
      role="dialog"
      aria-modal="true"
      aria-label="Назначить программу"
    >
      <div class="side-panel-head">
        <h1>Назначить программу</h1>
        <button
          class="icon-button"
          aria-label="Закрыть"
          @click="enrollItem = null"
        >
          ×
        </button>
      </div>
      <p>{{ enrollItem.title }}</p>
      <div v-if="formError" class="error-box" role="alert">{{ formError }}</div>
      <form class="stack" @submit.prevent="enroll">
        <label for="enroll-user">Сотрудник</label
        ><select id="enroll-user" v-model="enrollUser" required>
          <option value="">Выберите сотрудника</option>
          <option
            v-for="user in options.users.filter((x) => x.role === 'employee')"
            :key="user.id"
            :value="user.id"
          >
            {{ personName(user) }}
          </option>
        </select>
        <p class="muted">
          Сотрудник должен подходить под должность и подразделение программы.
        </p>
        <button class="button primary" :disabled="saving">
          {{ saving ? "Назначаем…" : "Назначить" }}
        </button>
      </form>
    </section>
  </div>
</template>

<style scoped>
.inline-check {
  min-height: 38px;
}
.workforce-actions {
  display: flex;
  justify-content: flex-end;
  align-items: center;
  flex-wrap: wrap;
  gap: 4px 16px;
}
.workforce-actions .link {
  font-size: 13px;
  min-height: 32px;
}
@media (max-width: 600px) {
  .workforce-actions {
    justify-content: flex-start;
  }
  .workforce-actions .link {
    min-height: 40px;
  }
}
</style>
