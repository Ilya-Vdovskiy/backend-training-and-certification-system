// Run only against a disposable local QA database/API. Creates its own tenants;
// never resets or deletes existing users. See docs/learning-verification.md.
import assert from "node:assert/strict";
import { randomBytes, randomUUID } from "node:crypto";
import { mkdir, readFile, writeFile } from "node:fs/promises";

const base = new URL(process.env.QA_BASE_URL || "http://127.0.0.1:15062");
if (
  !["127.0.0.1", "localhost", "[::1]"].includes(base.hostname) ||
  process.env.QA_ALLOW_WRITES !== "isolated"
)
  throw new Error(
    "Set QA_ALLOW_WRITES=isolated and use a disposable local API.",
  );
const out = process.env.QA_OUT_DIR || "out/qa-learning";
await mkdir(out, { recursive: true, mode: 0o700 });
const results = [];
const cookieName = base.protocol === "https:" ? "__Host-lms_session" : "lms_session";
const state = {
  base: base.origin,
  stamp: Date.now().toString(36),
  accounts: {},
  resources: {},
};
const password = () => randomBytes(18).toString("base64url");
const items = (value) => (Array.isArray(value) ? value : value.items);
function check(value, message) {
  assert.ok(value, message);
}

class Client {
  token = "";
  cookies = new Map();
  constructor(name, cookie = false) {
    this.name = name;
    this.cookie = cookie;
  }
  async call(method, path, body, expected = 200, extra = {}) {
    const headers = {
      ...(this.token ? { Authorization: `Bearer ${this.token}` } : {}),
      ...extra.headers,
    };
    if (this.cookie) {
      headers.Cookie = [...this.cookies]
        .map(([key, value]) => `${key}=${value}`)
        .join("; ");
      headers.Origin = base.origin;
      if (!["GET", "HEAD"].includes(method)) headers["X-CSRF-Guard"] = "1";
    }
    const form = body instanceof FormData;
    if (body !== undefined && !form)
      headers["Content-Type"] = "application/json";
    Object.assign(headers, extra.headers || {});
    for (const key of extra.omitHeaders || []) delete headers[key];
    const response = await fetch(new URL(`/api/v1${path}`, base), {
      method,
      headers,
      body: body === undefined ? undefined : form ? body : JSON.stringify(body),
      signal: AbortSignal.timeout(25000),
    });
    for (const cookie of response.headers.getSetCookie()) {
      const first = cookie.split(";", 1)[0];
      const index = first.indexOf("=");
      this.cookies.set(first.slice(0, index), first.slice(index + 1));
    }
    const bytes = extra.bytes ? new Uint8Array(await response.arrayBuffer()) : undefined;
    const raw = bytes ? new TextDecoder().decode(bytes) : await response.text();
    const ok = (Array.isArray(expected) ? expected : [expected]).includes(
      response.status,
    );
    results.push({
      actor: this.name,
      method,
      path,
      status: response.status,
      expected,
      pass: ok,
    });
    assert.ok(
      ok,
      `${this.name} ${method} ${path}: expected ${expected}, got ${response.status}: ${raw.slice(0, 400)}`,
    );
    if (extra.response) return { response, raw, bytes };
    return raw && response.headers.get("Content-Type")?.includes("json")
      ? JSON.parse(raw)
      : raw;
  }
  get(path, expected = 200) {
    return this.call("GET", path, undefined, expected);
  }
  post(path, body, expected = 200, extra) {
    return this.call("POST", path, body, expected, extra);
  }
  async login(account, expected = 200, nextPassword = undefined) {
    const data = await this.post(
      "/auth/login",
      { login: account.login, password: account.password },
      expected,
    );
    if (expected === 200 && !this.cookie) {
      check(data.access_token, "Missing bearer token");
      this.token = data.access_token;
    }
    if (expected === 200 && this.cookie)
      check(
        !data.access_token && this.cookies.get(cookieName),
        "Browser token must be HttpOnly cookie only",
      );
    if (expected === 200) {
      const me = await this.get("/auth/me");
      if (me.must_change_password) {
        const restricted = me.role === "employee" ? "/employee/profile" : me.role === "super_admin" ? "/platform/organizations" : "/admin/subdivisions";
        await this.get(restricted, 403);
        const newPassword = nextPassword || password();
        await this.post("/auth/change-password", {current_password: account.password, new_password: newPassword}, 204);
        account.password = newPassword;
        this.token = "";
        await this.login(account);
      }
    }
    return this;
  }
}

const superClient = new Client("super");
const clients = {};
async function createOrganization(slug) {
  const account = {
    login: `qa.${state.stamp}.${slug}.owner`,
    password: password(),
  };
  const org = await superClient.post(
    "/platform/organizations",
    {
      organization: {
        name: `QA ${state.stamp} ${slug}`,
        email: `${account.login}@example.test`,
        city: "Москва",
        street: "Учебная",
        house_number: "1",
        venue_type: "other",
      },
      owner: {
        first_name: "Руководитель",
        last_name: "Проверка",
        email: `${account.login}@example.test`,
        ...account,
      },
    },
    201,
  );
  account.id = org.owner.id;
  account.organization_id = org.id;
  state.accounts[`${slug}Owner`] = account;
  const client = await new Client(`${slug}Owner`).login(account);
  const departments = [];
  for (let i = 0; i < (slug === "alpha" ? 3 : 1); i++)
    departments.push(
      await client.post(
        "/admin/subdivisions",
        {
          name: `Отдел ${i + 1}`,
          description: "Отдел для проверки области доступа",
        },
        201,
      ),
    );
  state.resources[`${slug}Departments`] = departments;
  clients[`${slug}Owner`] = client;
  return { org, client, departments };
}

async function createUser(
  owner,
  key,
  department,
  role = "employee",
  status = "active",
  managed = [],
) {
  const account = { login: `qa.${state.stamp}.${key}`, password: password() };
  const user = await owner.post(
    "/admin/users",
    {
      subdivision_id: department.id,
      first_name: "Тест",
      last_name: key,
      role,
      status,
      position: "Специалист",
      email: `${account.login}@example.test`,
      phone_number: "+79001234567",
      telegram: "@qa_contact",
      whatsapp: "+79001234567",
      vk: "qa_contact",
      ...(managed.length
        ? { subdivision_ids: managed.map((value) => value.id) }
        : {}),
      ...account,
    },
    201,
  );
  Object.assign(account, {
    id: user.id,
    subdivision_id: department.id,
    organization_id: user.organization_id,
  });
  state.accounts[key] = account;
  if (["active", "training"].includes(status))
    clients[key] = await new Client(key, role === "employee").login(account);
  return account;
}

function courseInput(title, scope = [], modules = true) {
  return {
    title,
    description: "**Учебный** материал для проверки.",
    category: "mandatory",
    duration: 15,
    subdivision_ids: scope,
    modules: modules
      ? [
          {
            title: "Первый модуль",
            description: "Вводная часть",
            position: 1,
            blocks: [
              {
                type: "text",
                position: 1,
                content: {
                  text: "## Добро пожаловать\n\nПервый абзац.\n\n**Важная информация**.",
                },
              },
              {
                type: "list",
                position: 2,
                content: {
                  items: ["Проверить рабочее место", "Помочь посетителю"],
                },
              },
              {
                type: "checklist",
                position: 3,
                content: {
                  items: [
                    { text: "Готово", checked: false },
                    { text: "Безопасно", checked: false },
                  ],
                },
              },
              {
                type: "quote",
                position: 4,
                content: { text: "Уважайте посетителей.", author: "Команда" },
              },
              {
                type: "warning",
                position: 5,
                content: {
                  title: "Безопасность",
                  text: "Не оставляйте выходы загромождёнными.",
                },
              },
            ],
          },
          {
            title: "Второй модуль",
            position: 2,
            blocks: [
              {
                type: "text",
                position: 1,
                content: { text: "Завершение обучения." },
              },
            ],
          },
        ]
      : [],
  };
}
function examInput(title, scope = [], free = false) {
  return {
    title,
    subdivision_ids: scope,
    course_id: null,
    description: "Проверка знаний",
    passing_score_percent: 70,
    max_attempts: 2,
    time_limit_minutes: 1,
    shuffle_questions: true,
    questions: [
      {
        type: "single_choice",
        question_text: "Что важнее?",
        explanation: "Безопасность посетителей.",
        position: 1,
        points: 2,
        options: [
          { option_text: "Безопасность", position: 1, is_correct: true },
          {
            option_text: "Скорость любой ценой",
            position: 2,
            is_correct: false,
          },
        ],
      },
      {
        type: "multiple_choice",
        question_text: "Выберите правила общения",
        explanation: "Вежливость и точность.",
        position: 2,
        points: 3,
        options: [
          { option_text: "Вежливость", position: 1, is_correct: true },
          { option_text: "Точность", position: 2, is_correct: true },
          { option_text: "Грубость", position: 3, is_correct: false },
        ],
      },
      ...(free
        ? [
            {
              type: "free_text",
              question_text: "Опишите решение конфликта",
              position: 3,
              points: 5,
              options: [],
            },
          ]
        : []),
    ],
  };
}
async function publish(owner, input) {
  const course = await owner.post("/admin/courses", input, 201);
  return owner.post(`/admin/courses/${course.id}/publish`);
}
async function assign(owner, content, target = "organization", id, due) {
  return owner.post(
    "/admin/assignments",
    {
      content_type: content.course ? "course" : "exam",
      [content.course ? "course_id" : "exam_id"]: content.id,
      target_type: target,
      ...(target === "user"
        ? { user_id: id }
        : target === "subdivision"
          ? { subdivision_id: id }
          : {}),
      ...(due ? { due_at: due } : {}),
    },
    201,
  );
}

async function fixtures() {
  state.platform = {
    login: process.env.BOOTSTRAP_ADMIN_EMAIL,
    password: process.env.BOOTSTRAP_ADMIN_PASSWORD,
  };
  await superClient.login(state.platform, 200, process.env.QA_BOOTSTRAP_NEXT_PASSWORD);
  const alpha = await createOrganization("alpha");
  const beta = await createOrganization("beta");
  const [a, b, c] = alpha.departments;
  await createUser(alpha.client, "employeeA", a);
  await createUser(alpha.client, "employeeB", b);
  await createUser(alpha.client, "employeeC", c);
  await createUser(alpha.client, "trainee", a, "employee", "training");
  await createUser(alpha.client, "vacation", a, "employee", "vacation");
  await createUser(alpha.client, "blocked", a, "employee", "blocked");
  await createUser(alpha.client, "adminA", a, "admin", "active", [a]);
  await createUser(alpha.client, "adminAB", a, "admin", "active", [a, b]);
  await createUser(beta.client, "foreign", beta.departments[0]);
  const owner = alpha.client;
  const allDraft = await owner.post("/admin/courses", courseInput("Общий курс"), 201);
  const scoped = await publish(
    owner,
    courseInput("Курс первого отдела", [a.id]),
  );
  const personal = await publish(owner, courseInput("Индивидуальный курс"));
  const hidden = await publish(owner, courseInput("Без назначения"));
  const draft = await owner.post(
    "/admin/courses",
    courseInput("Черновик"),
    201,
  );
  const foreign = await publish(beta.client, courseInput("Чужой курс"));
  const auto = await owner.post(
    "/admin/exams",
    examInput("Автоматический тест"),
    201,
  );
  const manual = await owner.post(
    "/admin/exams",
    examInput("Письменный ответ", [a.id], true),
    201,
  );
  const linked = await owner.post(
    "/admin/exams",
    { ...examInput("Проверка курса"), course_id: allDraft.id },
    201,
  );
  const all = await owner.post(`/admin/courses/${allDraft.id}/publish`);
  const timed = await owner.post(
    "/admin/exams",
    { ...examInput("Истечение времени"), max_attempts: 1 },
    201,
  );
  const limit = await owner.post(
    "/admin/exams",
    {
      ...examInput("Лимит попыток"),
      max_attempts: 1,
      time_limit_minutes: null,
    },
    201,
  );
  const globalKnowledge = await owner.post(
    "/admin/collections",
    {
      title: "Общий справочник",
      subtitle: "Стандарты работы",
      subdivision_ids: [],
    },
    201,
  );
  const scopedKnowledge = await owner.post(
    "/admin/collections",
    { title: "Справочник первого отдела", subdivision_ids: [a.id] },
    201,
  );
  const material = await owner.post(
    `/admin/collections/${globalKnowledge.id}/items`,
    {
      type: "information",
      name: "Встреча посетителя",
      description: "Общие правила",
      instructions: "Поздоровайтесь и предложите помощь.",
      content: {
        text: "**Вежливость** и внимание.",
        steps: ["Поздоровайтесь", "Уточните вопрос"],
      },
      position: 1,
    },
    201,
  );
  const assignments = [
    await assign(owner, { id: all.id, course: true }),
    await assign(
      owner,
      { id: all.id, course: true },
      "subdivision",
      a.id,
      new Date(Date.now() + 86400000).toISOString(),
    ),
    await assign(
      owner,
      { id: all.id, course: true },
      "user",
      state.accounts.employeeA.id,
    ),
    await assign(owner, { id: scoped.id, course: true }, "subdivision", a.id),
    await assign(
      owner,
      { id: personal.id, course: true },
      "user",
      state.accounts.employeeB.id,
    ),
    await assign(owner, { id: auto.id }),
    await assign(owner, { id: manual.id }, "subdivision", a.id),
    await assign(owner, { id: timed.id }, "user", state.accounts.employeeA.id),
    await assign(owner, { id: limit.id }, "user", state.accounts.employeeA.id),
  ];
  Object.assign(state.resources, {
    alpha: alpha.org,
    beta: beta.org,
    all,
    scoped,
    personal,
    hidden,
    draft,
    foreign,
    auto,
    manual,
    linked,
    timed,
    limit,
    globalKnowledge,
    scopedKnowledge,
    material,
    assignments,
  });
  await saveState();
}

async function saveState() {
  await writeFile(`${out}/state.json`, JSON.stringify(state, null, 2), {
    mode: 0o600,
  });
}

// Scenario checks are appended below; every request records expected/actual
// status in the report, and business invariants use assertions.
async function verify() {
  if (process.env.QA_REUSE_STATE === "1") {
    Object.assign(
      state,
      JSON.parse(await readFile(`${out}/state.json`, "utf8")),
    );
    await superClient.login(state.platform || {
      login: process.env.BOOTSTRAP_ADMIN_EMAIL,
      password: process.env.BOOTSTRAP_ADMIN_PASSWORD,
    });
    for (const [name, account] of Object.entries(state.accounts)) {
      if (["vacation", "blocked"].includes(name)) continue;
      clients[name] = await new Client(
        name,
        !name.includes("Owner") && !name.startsWith("admin"),
      ).login(account);
    }
    await additionalScenarios();
    return;
  }
  await fixtures();
  if (process.env.QA_FIXTURES_ONLY === "1") {
    await mediaAndKnowledge();
    return;
  }
  await permissionsAndParameters();
  await mediaAndKnowledge();
  await learningScenarios();
  await additionalScenarios();
}

async function additionalScenarios() {
  const {
    alphaOwner: owner,
    employeeA: employee,
    employeeB,
    adminA,
    adminAB,
    betaOwner,
  } = clients;
  const r = state.resources,
    stamp = Date.now().toString(36);
  await owner.post(
    `/admin/collections/${r.globalKnowledge.id}/items`,
    {
      name: "Переполнение позиции",
      position: 2147483648,
      content: { text: "Текст" },
    },
    400,
  );
  for (const body of [
    { duration: 2147483648 },
    { duration: Number.MAX_SAFE_INTEGER },
  ])
    await owner.post(
      "/admin/courses",
      { ...courseInput("Числовая граница"), ...body },
      400,
    );
  for (const body of [
    { max_attempts: 2147483648 },
    { time_limit_minutes: 153722868 },
    { max_attempts: Number.MAX_SAFE_INTEGER },
  ])
    await owner.post(
      "/admin/exams",
      { ...examInput("Числовая граница"), ...body },
      400,
    );
  const hugePoints = examInput("Переполнение баллов");
  hugePoints.questions[0].points = 2147483648;
  await owner.post("/admin/exams", hugePoints, 400);
  await employee.get("/employee/notifications?unread=invalid", 400);
  await employee.get("/employee/notifications?unread=false");
  await employee.post(
    "/employee/notifications/not-an-owned-notification/read",
    undefined,
    403,
  );
  await employee.get(
    `/employee/collections/${r.globalKnowledge.id}/items?page_size=101`,
    400,
  );
  await employee.get(
    `/employee/collections/${r.globalKnowledge.id}/items?q=${"x".repeat(101)}`,
    400,
  );
  const hiddenExam = await owner.post(
    "/admin/exams",
    examInput(`Не назначен ${stamp}`),
    201,
  );
  await employee.get(`/employee/exams/${hiddenExam.id}`, 404);
  await employee.post(
    `/employee/exams/${hiddenExam.id}/attempts`,
    undefined,
    404,
  );
  await betaOwner.get(`/admin/exams/${hiddenExam.id}`, 404);

  // One remaining grant keeps the same attempt; removing the last grant cancels it.
  const cancelExam = await owner.post(
    "/admin/exams",
    {
      ...examInput(`Отмена ${stamp}`),
      time_limit_minutes: null,
      max_attempts: 1,
    },
    201,
  );
  const global = await assign(owner, { id: cancelExam.id });
  const personal = await assign(
    owner,
    { id: cancelExam.id },
    "user",
    state.accounts.employeeA.id,
  );
  const active = await employee.post(
    `/employee/exams/${cancelExam.id}/attempts`,
    undefined,
    201,
  );
  await employee.call("PUT", `/employee/attempts/${active.id}/answers`, {
    answers: correctAnswers(cancelExam),
  });
  await owner.post(`/admin/assignments/${global.id}/cancel`);
  check(
    (await employee.get(`/employee/attempts/${active.id}`)).status ===
      "in_progress",
    "Cancelling one overlapping grant cancelled the attempt",
  );
  await owner.post(`/admin/assignments/${personal.id}/cancel`);
  const cancelled = await employee.get(`/employee/attempts/${active.id}`);
  check(
    cancelled.status === "cancelled" &&
      cancelled.score_percent == null &&
      cancelled.questions.length === 0 &&
      cancelled.answers.length === 0,
    "Revoked attempt leaked answers or remained in progress",
  );
  await employee.post(`/employee/attempts/${active.id}/submit`, undefined, 409);
  await employee.call(
    "PUT",
    `/employee/attempts/${active.id}/answers`,
    { answers: [] },
    409,
  );
  check(
    (await employee.get("/employee/results?page_size=100")).items.some(
      (value) => value.id === active.id,
    ),
    "Cancelled attempt absent from history",
  );
  await assign(
    owner,
    { id: cancelExam.id },
    "user",
    state.accounts.employeeA.id,
  );
  const replacement = await employee.post(
    `/employee/exams/${cancelExam.id}/attempts`,
    undefined,
    201,
  );
  check(
    replacement.attempt_number > active.attempt_number &&
      replacement.id !== active.id,
    "Reassignment did not provide a clean replacement attempt",
  );
  await saveAndSubmit(employee, replacement, correctAnswers(cancelExam));

  const addedLinked = await owner.post("/admin/exams", {
    ...examInput(`Связанный тест ${stamp}`),
    course_id: r.hidden.id,
  }, 201);
  check(addedLinked.course_id === r.hidden.id, "A test could not be linked to a published course");

  // An administrator reviews employees only in their managed subdivisions.
  const reviewExam = await owner.post(
    "/admin/exams",
    {
      ...examInput(`Проверка отдела ${stamp}`, [], true),
      time_limit_minutes: null,
    },
    201,
  );
  await assign(
    owner,
    { id: reviewExam.id },
    "user",
    state.accounts.employeeB.id,
  );
  const reviewAttempt = await employeeB.post(
    `/employee/exams/${reviewExam.id}/attempts`,
    undefined,
    201,
  );
  await saveAndSubmit(employeeB, reviewAttempt, wrongAnswers(reviewExam));
  const free = reviewExam.questions.find((value) => value.type === "free_text");
  await adminA.get(`/admin/learning/attempts/${reviewAttempt.id}`, 404);
  await adminA.post(
    `/admin/learning/attempts/${reviewAttempt.id}/grade`,
    { scores: [{ question_id: free.id, points_awarded: 0 }] },
    404,
  );
  const graded = await adminAB.post(
    `/admin/learning/attempts/${reviewAttempt.id}/grade`,
    { scores: [{ question_id: free.id, points_awarded: 0 }] },
  );
  check(
    graded.status === "failed" && graded.score_percent === 0,
    "Scoped manual failure was graded incorrectly",
  );

  const unlimited = await owner.post(
    "/admin/exams",
    {
      ...examInput(`Без лимита ${stamp}`),
      max_attempts: null,
      time_limit_minutes: null,
    },
    201,
  );
  await assign(
    owner,
    { id: unlimited.id },
    "user",
    state.accounts.employeeA.id,
  );
  for (let number = 1; number <= 2; number++) {
    const next = await employee.post(
      `/employee/exams/${unlimited.id}/attempts`,
      undefined,
      201,
    );
    check(
      next.attempt_number === number && next.deadline_at == null,
      "Unlimited attempts/time policy not preserved",
    );
    await saveAndSubmit(employee, next, wrongAnswers(unlimited));
  }
  const available = await employee.get(`/employee/exams/${unlimited.id}`);
  check(
    available.can_start && available.remaining_attempts == null,
    "Unlimited test was exhausted",
  );

  const target = state.accounts.employeeC,
    person = clients.employeeC;
  for (const status of ["blocked", "vacation"]) {
    await owner.call("PATCH", `/admin/users/${target.id}`, { status });
    await person.get("/auth/me", 401);
    await new Client(status).login(target, 401);
    await owner.call("PATCH", `/admin/users/${target.id}`, {
      status: "active",
    });
    await person.login(target);
  }
  await owner.call("PATCH", `/admin/users/${target.id}`, {
    status: "training",
  });
  await person.login(target);
  await person.get("/employee/dashboard");
  await owner.call("PATCH", `/admin/users/${target.id}`, { status: "active" });
  await person.login(target);
  await owner.call("DELETE", `/admin/users/${target.id}`, undefined, 204);
  await person.get("/employee/dashboard", 401);
  await new Client("archived").login(target, 401);
  await owner.post(`/admin/users/${target.id}/restore`);
  await person.login(target);
  await person.get("/employee/dashboard");

  // Organizational notification preference is enforced, then restored.
  const settings = await owner.get("/admin/settings");
  await owner.call("PATCH", "/admin/settings", { in_app_notifications: false });
  check(
    (await employee.get("/employee/notifications")).total === 0,
    "Disabled in-app notifications remained visible",
  );
  await owner.call("PATCH", "/admin/settings", {
    in_app_notifications: settings.in_app_notifications,
  });
  await owner.call("PATCH", "/admin/settings", { timezone: "Europe/Moscow" });
  check((await owner.get("/admin/settings")).timezone === "Europe/Moscow", "Organization timezone was not saved");
  await owner.get("/admin/onboarding/checklist", 404);

  const archiveSource = await owner.post("/admin/subdivisions", { name: `Архив ${stamp}` }, 201);
  const archiveTarget = await owner.post("/admin/subdivisions", { name: `Перевод ${stamp}` }, 201);
  const template = await owner.get("/admin/onboarding/import-template.csv");
  check(template.trim() === "Фамилия;Имя;Должность;Подразделения;Телефон;Почта;ТГ;Ватсап;ВК;Дата найма", "Import template no longer uses the expected Russian columns");
  const importPath = "/admin/onboarding/import";
  const employeeCSV = `${template.trim()}\nИванов;Иван;Кассир;${archiveTarget.name};+79990001122;;@qa_test;+79990001122;qa_contact;10.11.2026\nИванов;Иван;Старший кассир;${archiveTarget.name};;;;;;\n`;
  const rejected = await adminA.post(importPath, { csv: employeeCSV, dry_run: true });
  check(!rejected.valid && rejected.imported === 0, "Import accepted a subdivision outside the administrator scope");
  const preview = await owner.post(importPath, { csv: employeeCSV, dry_run: true });
  check(preview.valid && preview.count === 2 && preview.imported === 0 && preview.confirmation, "Valid employee import preview failed");
  const confirmation = { csv: employeeCSV, dry_run: false, confirmation: preview.confirmation };
  const imported = await owner.post(importPath, confirmation, 201);
  const repeated = await owner.post(importPath, confirmation, 201);
  assert.deepEqual(repeated.invitations, imported.invitations, "Retry regenerated invitation links");
  assert.deepEqual(repeated.user_ids, imported.user_ids, "Retry created duplicate employees");
  check(imported.imported === 2 && imported.invitations.length === 2 && imported.invitations[0].login !== imported.invitations[1].login, "Import did not create unique credentials");
  const importedUser = await owner.get(`/admin/users/${imported.user_ids[0]}`);
  check(importedUser.status === "active" && importedUser.role === "employee" && importedUser.position === "Кассир" && importedUser.subdivision_id === archiveTarget.id, "Imported employee has incorrect role, status or employment details");
  check(!importedUser.email && importedUser.phone_number === "+79990001122" && importedUser.telegram === "@qa_test" && importedUser.whatsapp === "+79990001122" && importedUser.vk === "qa_contact" && importedUser.hired_at?.startsWith("2026-11-10"), "Import lost optional contacts or hire date");
  const invitation = imported.invitations[0];
  const token = new URLSearchParams(new URL(invitation.accept_path, base).hash.slice(1)).get("token");
  const invited = new Client("imported-employee");
  const importedPassword = password();
  await invited.post("/auth/invitations/inspect", { token });
  await invited.post("/auth/invitations/accept", { token, new_password: importedPassword });
  await invited.post("/auth/invitations/inspect", { token }, 410);
  await invited.login({ login: invitation.login, password: importedPassword });

  const noEmail = { login: `qa.${stamp}.no-email`, password: password() };
  const employeeWithoutEmail = await owner.post("/admin/users", {
    ...noEmail,
    subdivision_id: archiveSource.id,
    first_name: "Сотрудник",
    last_name: "Без почты",
    position: "Специалист",
    role: "employee",
    status: "active",
  }, 201);
  check(!employeeWithoutEmail.email, "Creating an employee required an email");
  const cookieClient = await new Client("no-email", true).login(noEmail);
  const persistent = await cookieClient.post("/auth/login", noEmail, 200, { response: true });
  check(
    persistent.response.headers.getSetCookie().some((cookie) => /Max-Age=2592000(?:;|$)/i.test(cookie) && /; HttpOnly/i.test(cookie)),
    "Browser login did not issue a persistent 30-day HttpOnly session",
  );
  await owner.call("DELETE", `/admin/subdivisions/${archiveSource.id}`, undefined, 409);
  await owner.call("DELETE", `/admin/subdivisions/${archiveSource.id}?move_to=${archiveTarget.id}`, undefined, 204);
  const moved = await owner.get(`/admin/users/${employeeWithoutEmail.id}`);
  check(moved.subdivision_id === archiveTarget.id, "Employee was not moved before archiving the subdivision");

  await cookieClient.login(noEmail);
  const login = `${noEmail.login}.renamed`;
  await cookieClient.post("/auth/change-login", { login, current_password: noEmail.password }, 204);
  await cookieClient.get("/auth/me", 401);
  await new Client("old-login").login(noEmail, 401);
  await cookieClient.login({ ...noEmail, login });
  check((await cookieClient.get("/auth/me")).login === login, "Employee could not sign in with the updated login");
  await saveState();
}

async function permissionsAndParameters() {
  const {
    alphaOwner: owner,
    employeeA: employee,
    employeeB,
    adminA,
    adminAB,
    foreign,
  } = clients;
  const r = state.resources,
    a = r.alphaDepartments[0],
    b = r.alphaDepartments[1];
  const anonymous = new Client("anonymous");
  await anonymous.get("/employee/dashboard", 401);
  for (const client of [superClient, owner, adminA])
    await client.get("/employee/dashboard", 403);
  await superClient.get("/admin/courses", 403);
  for (const path of [
    "/admin/users",
    "/admin/courses",
    "/admin/assignments",
    "/admin/learning/reviews",
    "/platform/organizations",
  ])
    await employee.get(path, 403);
  for (const name of ["vacation", "blocked"])
    await new Client(name).login(state.accounts[name], 401);
  await new Client("wrong-password").login(
    { ...state.accounts.employeeA, password: "incorrect-password" },
    401,
  );
  const me = await employee.get("/auth/me");
  check(
    me.role === "employee" && me.subdivision_id === a.id,
    "Incorrect employee session scope",
  );
  check(
    (await clients.trainee.get("/auth/me")).status === "training",
    "Trainee cannot learn",
  );
  await employee.post("/employee/notifications/read-all", undefined, 403, {
    omitHeaders: ["X-CSRF-Guard"],
  });
  await employee.post("/employee/notifications/read-all", undefined, 403, {
    headers: { Origin: "https://attacker.example" },
  });
  const list = await employee.get("/employee/courses");
  check(
    list.items.length === 2 &&
      new Set(list.items.map((value) => value.id)).size === 2,
    "Overlapping assignments were not deduplicated",
  );
  check(
    list.items.some((value) => value.id === r.all.id) &&
      list.items.some((value) => value.id === r.scoped.id),
    "Missing effective course assignment",
  );
  const otherList = await employeeB.get("/employee/courses");
  check(
    otherList.items.some((value) => value.id === r.personal.id) &&
      !otherList.items.some((value) => value.id === r.scoped.id),
    "Incorrect department/personal course access",
  );
  await employee.get(`/employee/courses/${r.personal.id}`, 404);
  await employeeB.get(`/employee/courses/${r.scoped.id}`, 404);
  for (const course of [r.hidden, r.draft, r.foreign]) {
    await employee.get(`/employee/courses/${course.id}`, 404);
    await employee.post(`/employee/courses/${course.id}/start`, undefined, 404);
  }
  await foreign.get(`/employee/courses/${r.all.id}`, 404);
  for (const path of [
    "courses",
    "exams",
    "collections",
    "results",
    "notifications",
  ]) {
    for (const suffix of [
      "page=0",
      "page=-1",
      "page=50001",
      "page=abc",
      "page_size=0",
      "page_size=101",
      "page_size=abc",
    ])
      await employee.get(`/employee/${path}?${suffix}`, 400);
    await employee.get(`/employee/${path}?page=1&page_size=1`);
    await employee.get(`/employee/${path}?page=50000&page_size=100`);
  }
  for (const path of ["courses", "exams", "collections"])
    await employee.get(`/employee/${path}?q=${"x".repeat(101)}`, 400);
  for (const status of ["all", "not_started", "in_progress", "completed"])
    await employee.get(`/employee/courses?status=${status}`);
  for (const category of ["mandatory", "urgent", "additional"])
    await employee.get(`/employee/courses?category=${category}`);
  await employee.get("/employee/courses?status=published", 400);
  await employee.get("/employee/courses?category=restaurant", 400);
  for (const status of [
    "all",
    "available",
    "in_progress",
    "passed",
    "failed",
    "pending_review",
  ])
    await employee.get(`/employee/exams?status=${status}`);
  await employee.get("/employee/exams?status=invalid", 400);
  await employee.get("/employee/exams?course_id=invalid", 400);
  await employee.get(`/employee/exams?course_id=${r.all.id}`);
  for (const path of ["courses", "exams", "attempts", "collections"])
    await employee.get(`/employee/${path}/not-a-uuid`, 400);

  const validAssignment = {
    content_type: "course",
    course_id: r.hidden.id,
    target_type: "organization",
  };
  for (const mutation of [
    { target_type: "invalid" },
    { course_id: "bad" },
    { course_id: randomUUID(), exam_id: r.auto.id },
    { target_type: "organization", user_id: state.accounts.employeeA.id },
    { target_type: "subdivision" },
    { target_type: "user", user_id: "bad" },
    { due_at: new Date(Date.now() - 86400000).toISOString() },
    { due_at: "not-a-date" },
    { content_type: "exam" },
    { unknown: true },
  ])
    await owner.post(
      "/admin/assignments",
      { ...validAssignment, ...mutation },
      400,
    );
  await owner.post(
    "/admin/assignments",
    { ...validAssignment, course_id: r.all.id },
    409,
  );
  await owner.post(
    "/admin/assignments",
    { ...validAssignment, course_id: r.draft.id },
    404,
  );
  await owner.post(
    "/admin/assignments",
    { ...validAssignment, course_id: r.foreign.id },
    404,
  );
  await owner.post(
    "/admin/assignments",
    {
      ...validAssignment,
      target_type: "user",
      user_id: state.accounts.foreign.id,
    },
    404,
  );
  await adminA.post("/admin/assignments", validAssignment, 403);
  await adminA.post(
    "/admin/assignments",
    { ...validAssignment, target_type: "subdivision", subdivision_id: b.id },
    403,
  );
  await adminA.post(
    "/admin/assignments",
    {
      ...validAssignment,
      target_type: "user",
      user_id: state.accounts.employeeB.id,
    },
    404,
  );
  await owner.post(
    "/admin/assignments",
    {
      ...validAssignment,
      course_id: r.scoped.id,
      target_type: "subdivision",
      subdivision_id: b.id,
    },
    404,
  );

  const course = courseInput("Проверка входных полей");
  for (const mutation of [
    { title: "" },
    { title: "x".repeat(101) },
    { category: "invalid" },
    { duration: 0 },
    { duration: -1 },
    { subdivision_ids: [a.id, a.id] },
    { unknown: true },
  ])
    await owner.post("/admin/courses", { ...course, ...mutation }, 400);
  for (const mutation of [
    { title: "" },
    { passing_score_percent: 0 },
    { passing_score_percent: 101 },
    { max_attempts: 0 },
    { time_limit_minutes: 0 },
    { questions: [] },
    { unknown: true },
  ])
    await owner.post(
      "/admin/exams",
      { ...examInput("Неверный тест"), ...mutation },
      400,
    );
  await adminA.post(
    "/admin/courses",
    courseInput("Чужая область", [b.id]),
    403,
  );
  const ownScoped = await publish(
    adminA,
    courseInput("Материал администратора", [a.id]),
  );
  r.adminScoped = ownScoped;
  r.adminAssignment = await assign(
    adminA,
    { id: ownScoped.id, course: true },
    "subdivision",
    a.id,
  );
  const multi = await publish(
    adminAB,
    courseInput("Два подразделения", [a.id, b.id]),
  );
  r.multiScoped = multi;
  await assign(adminAB, { id: multi.id, course: true }, "subdivision", b.id);
  check(
    (await employeeB.get("/employee/courses")).items.some(
      (value) => value.id === multi.id,
    ),
    "Multi-department admin assignment missing",
  );
  const archived = await owner.post(`/admin/courses/${r.all.id}/archive`);
  check(archived.status === "archived", "A published course with assignments could not be archived");
  await employee.get(`/employee/courses/${r.all.id}`, 404);
  const restored = await owner.post(`/admin/courses/${r.all.id}/restore`);
  check(restored.status === "published", "Archived published course lost its publication status on restore");
  await owner.call("DELETE", `/admin/courses/${r.all.id}`, undefined, 409);
}

async function mediaAndKnowledge() {
  const {
    alphaOwner: owner,
    employeeA: employee,
    employeeB,
    foreign,
  } = clients;
  const r = state.resources;
  const data = new FormData();
  data.append(
    "file",
    new Blob(
      [
        Buffer.from(
          "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+cX6sAAAAASUVORK5CYII=",
          "base64",
        ),
      ],
      { type: "image/png" },
    ),
    "qa.png",
  );
  data.append("kind", "image");
  data.append("title", "Пример вложения");
  data.append("subdivision_ids", "[]");
  const asset = await owner.post("/admin/media/upload", data, 201);
  r.asset = asset;
  // An unreferenced file is private even if the employee guesses its UUID.
  await employee.get(`/employee/media/${asset.id}/content`, 404);
  await owner.post(
    `/admin/collections/${r.scopedKnowledge.id}/items`,
    {
      name: "Схема рабочего места",
      type: "information",
      position: 1,
      content: {
        text: "Используйте утверждённую схему.",
        attachments: [
          {
            media_asset_id: asset.id,
            kind: "image",
            url: asset.url,
            title: "Схема",
          },
        ],
      },
    },
    201,
  );
  await employee.get(`/employee/media/${asset.id}/content`);
  await employeeB.get(`/employee/media/${asset.id}/content`, 404);
  await foreign.get(`/employee/media/${asset.id}/content`, 404);
  const collections = await employee.get("/employee/collections");
  check(
    collections.items.length === 2,
    "Missing accessible knowledge collections",
  );
  check(
    (await employeeB.get("/employee/collections")).items.length === 1,
    "Private department knowledge leaked",
  );
  await employee.get(`/employee/collections/${r.globalKnowledge.id}`);
  await employee.get(`/employee/collections/${r.globalKnowledge.id}/items`);
  const livePath = `/admin/collections/${r.globalKnowledge.id}/items`;
  const liveEmployeePath = `/employee/collections/${r.globalKnowledge.id}/items`;
  const live = await owner.post(livePath, {
    type: "information",
    name: "Порядок открытия смены",
    content: { blocks: [{ type: "text", position: 1, content: { text: "**Подготовьте** рабочее место." } }] },
    position: 2,
  }, 201);
  check((await employee.get(`${liveEmployeePath}/${live.id}`)).content.blocks.length === 1, "New block material was not visible without an assignment");
  await owner.call("PUT", `${livePath}/${live.id}`, {
    type: "information",
    name: live.name,
    content: { blocks: [{ type: "list", position: 1, content: { items: ["Сверьте расписание"] } }] },
    position: 2,
  });
  check((await employee.get(`${liveEmployeePath}/${live.id}`)).content.blocks[0].type === "list", "Material edit was not visible immediately");
  await owner.call("DELETE", `${livePath}/${live.id}`, undefined, 204);
  await employee.get(`${liveEmployeePath}/${live.id}`, 404);
  await employee.get(
    `/employee/collections/${r.globalKnowledge.id}/items/${r.material.id}`,
  );
  await employeeB.get(`/employee/collections/${r.scopedKnowledge.id}`, 404);
  await foreign.get(`/employee/collections/${r.globalKnowledge.id}`, 404);
  await owner.post(`/admin/collections/${r.scopedKnowledge.id}/archive`);
  await employee.get(`/employee/collections/${r.scopedKnowledge.id}`, 404);
  await employee.get(`/employee/media/${asset.id}/content`, 404);
  await owner.post(`/admin/collections/${r.scopedKnowledge.id}/restore`);
  await employee.get(`/employee/collections/${r.scopedKnowledge.id}`);
  await employee.get(`/employee/media/${asset.id}/content`);
}

async function learningScenarios() {
  const {
    alphaOwner: owner,
    betaOwner,
    employeeA: employee,
    employeeB,
    employeeC,
    adminA,
    adminAB,
    foreign,
  } = clients;
  const r = state.resources;
  const timed = await employee.post(
    `/employee/exams/${r.timed.id}/attempts`,
    undefined,
    201,
  );
  r.timedAttempt = timed;
  let course = await employee.get(`/employee/courses/${r.all.id}`);
  check(
    course.progress_percent === 0 && course.progress_status === "not_started",
    "New course already has progress",
  );
  await employee.post(
    `/employee/exams/${r.linked.id}/attempts`,
    undefined,
    409,
  );
  course = await employee.post(`/employee/courses/${r.all.id}/start`);
  check(
    course.progress_status === "in_progress" && course.progress_percent > 0,
    "Starting a course did not persist progress",
  );
  const block = course.modules[0].blocks[0];
  const scoped = await employee.get(`/employee/courses/${r.scoped.id}`);
  await employee.post(
    `/employee/courses/${r.all.id}/blocks/${scoped.modules[0].blocks[0].id}/complete`,
    undefined,
    404,
  );
  await employee.post(
    `/employee/courses/${r.all.id}/blocks/${randomUUID()}/complete`,
    undefined,
    404,
  );
  const once = await employee.post(
    `/employee/courses/${r.all.id}/blocks/${block.id}/complete`,
  );
  const twice = await employee.post(
    `/employee/courses/${r.all.id}/blocks/${block.id}/complete`,
  );
  check(
    once.completed_blocks === 1 &&
      twice.completed_blocks === 1 &&
      once.progress_percent === twice.progress_percent,
    "Completing a block twice changed progress",
  );
  const allBlocks = course.modules.flatMap((module) => module.blocks);
  for (const next of allBlocks.slice(1))
    course = await employee.post(
      `/employee/courses/${r.all.id}/blocks/${next.id}/complete`,
    );
  check(
    course.materials_completed &&
      course.progress_status === "in_progress" &&
      course.progress_percent < 100,
    "Course completed before its linked test",
  );
  check(
    (await employee.get(`/employee/exams/${r.linked.id}`)).can_start,
    "Completed materials did not unlock linked test",
  );
  const linked = await employee.post(
    `/employee/exams/${r.linked.id}/attempts`,
    undefined,
    201,
  );
  assertNoAnswerLeak(linked);
  await saveAndSubmit(employee, linked, correctAnswers(r.linked));
  course = await employee.get(`/employee/courses/${r.all.id}`);
  check(
    course.progress_status === "completed" &&
      course.progress_percent === 100 &&
      course.completed_exams === 1,
    "Passing linked test did not finish the course",
  );
  await employee.post(
    `/employee/exams/${r.linked.id}/attempts`,
    undefined,
    409,
  );

  // A double click or concurrent tab resumes the same immutable attempt.
  const parallel = await Promise.all([
    employee.post(
      `/employee/exams/${r.auto.id}/attempts`,
      undefined,
      [200, 201],
    ),
    employee.post(
      `/employee/exams/${r.auto.id}/attempts`,
      undefined,
      [200, 201],
    ),
  ]);
  check(
    parallel[0].id === parallel[1].id,
    "Concurrent starts created multiple attempts",
  );
  const attempt = parallel[0];
  assertNoAnswerLeak(attempt);
  const q = r.auto.questions[0],
    otherQ = r.auto.questions[1];
  const answer = { question_id: q.id, selected_option_ids: [q.options[0].id] };
  for (const answers of [
    [{ ...answer, question_id: randomUUID() }],
    [answer, answer],
    [{ ...answer, selected_option_ids: [otherQ.options[0].id] }],
    [{ ...answer, selected_option_ids: [q.options[0].id, q.options[0].id] }],
    [{ ...answer, selected_option_ids: q.options.map((value) => value.id) }],
    [{ ...answer, text_answer: "injected choice text" }],
    [{ ...answer, is_correct: true }],
    [{ ...answer, points_awarded: 100 }],
  ])
    await employee.call(
      "PUT",
      `/employee/attempts/${attempt.id}/answers`,
      { answers },
      400,
    );
  await employee.call(
    "PUT",
    `/employee/attempts/${attempt.id}/answers`,
    { answers: [answer], unknown: true },
    400,
  );
  const saved = await employee.call(
    "PUT",
    `/employee/attempts/${attempt.id}/answers`,
    { answers: correctAnswers(r.auto) },
  );
  assertNoAnswerLeak(saved);
  const resumed = await employee.get(`/employee/attempts/${attempt.id}`);
  check(
    JSON.stringify(resumed.answers) === JSON.stringify(saved.answers),
    "Saved answers were lost",
  );
  check(
    resumed.questions.map((value) => value.id).join() ===
      attempt.questions.map((value) => value.id).join(),
    "Question order changed while resuming",
  );
  await employeeB.get(`/employee/attempts/${attempt.id}`, 404);
  await foreign.get(`/employee/attempts/${attempt.id}`, 404);
  const passed = await employee.post(`/employee/attempts/${attempt.id}/submit`);
  check(
    passed.status === "passed" && passed.score_percent === 100,
    "Correct choice answers not graded as passed",
  );
  check(
    passed.questions.some((value) =>
      value.options.some((option) => "is_correct" in option),
    ),
    "Finished result lacks answer review",
  );
  await employee.post(
    `/employee/attempts/${attempt.id}/submit`,
    undefined,
    409,
  );
  await employee.call(
    "PUT",
    `/employee/attempts/${attempt.id}/answers`,
    { answers: [] },
    409,
  );
  const examEdit = examInput(r.linked.title);
  examEdit.course_id = r.linked.course_id;
  examEdit.description = "Обновлено после сдачи";
  examEdit.questions.forEach((question, index) => {
    question.id = r.linked.questions[index].id;
    question.options.forEach((option, optionIndex) => {
      option.id = r.linked.questions[index].options[optionIndex].id;
    });
  });
  const editedExam = await owner.call(
    "PUT",
    `/admin/exams/${r.linked.id}`,
    examEdit,
  );
  check(
    editedExam.id === r.linked.id && editedExam.course_id === r.all.id && editedExam.is_active,
    "A linked exam edit changed its ID, link or availability",
  );
  check(
    (await employee.get(`/employee/attempts/${linked.id}`)).score_percent === 100,
    "A linked exam edit changed an existing result",
  );

  const limited = await employee.post(
    `/employee/exams/${r.limit.id}/attempts`,
    undefined,
    201,
  );
  const failed = await saveAndSubmit(employee, limited, wrongAnswers(r.limit));
  check(
    failed.status === "failed" && failed.score_percent === 0,
    "Wrong answers were not failed",
  );
  await employee.post(`/employee/exams/${r.limit.id}/attempts`, undefined, 409);
  const limitSummary = await employee.get(`/employee/exams/${r.limit.id}`);
  check(
    limitSummary.remaining_attempts === 0 && !limitSummary.can_start,
    "Attempt limit not reflected in exam summary",
  );

  const manual = await employee.post(
    `/employee/exams/${r.manual.id}/attempts`,
    undefined,
    201,
  );
  const free = r.manual.questions.find((value) => value.type === "free_text");
  await employee.call(
    "PUT",
    `/employee/attempts/${manual.id}/answers`,
    {
      answers: [
        { question_id: free.id, selected_option_ids: [q.options[0].id] },
      ],
    },
    400,
  );
  await employee.call(
    "PUT",
    `/employee/attempts/${manual.id}/answers`,
    { answers: [{ question_id: free.id, text_answer: "x".repeat(10001) }] },
    400,
  );
  const pending = await saveAndSubmit(
    employee,
    manual,
    correctAnswers(r.manual),
  );
  check(
    pending.status === "pending_review" && pending.score_percent == null,
    "Free text was graded without a reviewer",
  );
  assertNoAnswerLeak(pending);
  await employee.post(
    `/employee/exams/${r.manual.id}/attempts`,
    undefined,
    409,
  );
  const queue = await adminA.get("/admin/learning/reviews");
  check(
    items(queue).some((value) => value.id === manual.id),
    "Scoped reviewer cannot find pending answer",
  );
  await adminA.get(`/admin/learning/attempts/${manual.id}`);
  await betaOwner.get(`/admin/learning/attempts/${manual.id}`, 404);
  await employee.post(
    `/admin/learning/attempts/${manual.id}/grade`,
    { scores: [] },
    403,
  );
  await owner.post(`/admin/exams/${r.manual.id}/archive`, undefined, 409);
  for (const scores of [
    [],
    [{ question_id: free.id, points_awarded: -1 }],
    [{ question_id: free.id, points_awarded: free.points + 1 }],
    [
      { question_id: free.id, points_awarded: 3 },
      { question_id: free.id, points_awarded: 3 },
    ],
    [{ question_id: q.id, points_awarded: 1 }],
  ])
    await owner.post(
      `/admin/learning/attempts/${manual.id}/grade`,
      { scores },
      400,
    );
  const graded = await adminA.post(
    `/admin/learning/attempts/${manual.id}/grade`,
    { scores: [{ question_id: free.id, points_awarded: 3 }] },
  );
  check(
    graded.status === "passed" &&
      graded.score_percent === 80 &&
      graded.reviewer_id === state.accounts.adminA.id &&
      graded.reviewed_at,
    "Manual points/reviewer/result were not persisted",
  );
  await owner.post(
    `/admin/learning/attempts/${manual.id}/grade`,
    { scores: [{ question_id: free.id, points_awarded: 3 }] },
    409,
  );
  check(
    (await employee.get(`/employee/attempts/${manual.id}`)).score_percent ===
      80,
    "Employee did not receive manual grade",
  );

  // Cancelling the final effective assignment revokes further course access.
  const revoked = await publish(owner, courseInput("Отозванный курс"));
  const revokedAssignment = await assign(
    owner,
    { id: revoked.id, course: true },
    "user",
    state.accounts.employeeA.id,
  );
  await owner.call("DELETE", `/admin/assignments/${revokedAssignment.id}`, undefined, 409);
  await betaOwner.call("DELETE", `/admin/assignments/${revokedAssignment.id}`, undefined, 404);
  await employee.post(`/employee/courses/${revoked.id}/start`);
  await owner.post(`/admin/assignments/${revokedAssignment.id}/cancel`);
  await owner.post(
    `/admin/assignments/${revokedAssignment.id}/cancel`,
    undefined,
    409,
  );
  await employee.get(`/employee/courses/${revoked.id}`, 404);
  await employee.post(
    `/employee/courses/${revoked.id}/blocks/${revoked.modules[0].blocks[0].id}/complete`,
    undefined,
    404,
  );
  await owner.call("DELETE", `/admin/assignments/${revokedAssignment.id}`, undefined, 204);
  await owner.call("DELETE", `/admin/assignments/${revokedAssignment.id}`, undefined, 404);
  check(
    !items(await owner.get("/admin/assignments")).some((item) => item.id === revokedAssignment.id),
    "Deleted assignment still appears in the list",
  );
  await owner.post(`/admin/courses/${revoked.id}/archive`);
  await owner.post(`/admin/courses/${revoked.id}/restore`);
  await owner.call("DELETE", `/admin/courses/${revoked.id}`, undefined, 409);
  await owner.post(`/admin/courses/${revoked.id}/publish`, undefined, 409);
  await assign(
    owner,
    { id: revoked.id, course: true },
    "user",
    state.accounts.employeeA.id,
  );
  check(
    (await employee.get(`/employee/courses/${revoked.id}`)).progress_status ===
      "in_progress",
    "Reassignment lost existing learning progress",
  );

  // Profile accepts contacts only; account and organizational fields are managed by administrators.
  const profile = await employeeC.get("/employee/profile");
  check(
    profile.organization_id === r.alpha.id &&
      profile.subdivision_id === r.alphaDepartments[2].id,
    "Incorrect employee profile",
  );
  for (const body of [
    { role: "owner" },
    { subdivision_id: r.alphaDepartments[0].id },
    {},
    { phone_number: "123" },
    { telegram: "" },
    { vk: "line\nbreak" },
    { whatsapp: "x".repeat(256) },
  ])
    await employeeC.call("PATCH", "/employee/profile", body, 400);
  const changed = await employeeC.call("PATCH", "/employee/profile", {
    phone_number: "+79005554433",
    telegram: "@updated",
    whatsapp: null,
    vk: "updated",
  });
  check(
    !changed.requires_reauth &&
      changed.telegram === "@updated" &&
      changed.whatsapp == null,
    "Contact changes not saved",
  );
  await employeeC.get("/auth/me");
  await employeeC.post(
    "/auth/change-password",
    {
      current_password: state.accounts.employeeC.password,
      new_password: "short",
    },
    400,
  );
  await employeeC.post(
    "/auth/change-password",
    { current_password: "incorrect-password", new_password: password() },
    401,
  );
  const nextPassword = password();
  await employeeC.post(
    "/auth/change-password",
    {
      current_password: state.accounts.employeeC.password,
      new_password: nextPassword,
    },
    204,
  );
  await employeeC.get("/auth/me", 401);
  await new Client("old-password").login(state.accounts.employeeC, 401);
  state.accounts.employeeC.password = nextPassword;
  await employeeC.login(state.accounts.employeeC);

  // Notifications derive from real assignments/results and preserve read state.
  const notifications = await employee.get("/employee/notifications");
  check(
    notifications.items.length > 0,
    "Assignments/results did not create notifications",
  );
  const notice = notifications.items[0];
  await employee.post(
    `/employee/notifications/${encodeURIComponent(notice.id)}/read`,
    undefined,
    204,
  );
  await employee.post(
    `/employee/notifications/${encodeURIComponent(notice.id)}/read`,
    undefined,
    204,
  );
  check(
    (await employee.get("/employee/notifications")).items.find(
      (value) => value.id === notice.id,
    )?.read_at,
    "Notification read state not saved",
  );
  await employee.post("/employee/notifications/read-all", undefined, 204);
  const dashboard = await employee.get("/employee/dashboard");
  check(
    dashboard.completed_courses >= 1 &&
      dashboard.passed_exams >= 3 &&
      dashboard.unread_notifications === 0,
    "Dashboard disagrees with completed learning/read notifications",
  );
  const resultsList = await employee.get("/employee/results");
  check(
    resultsList.items.some((value) => value.id === passed.id) &&
      resultsList.items.some((value) => value.id === manual.id),
    "Result history lost attempts",
  );
  const report = await owner.get(
    `/admin/reports?user_id=${state.accounts.employeeA.id}`,
  );
  check(
    items(report).some(
      (value) =>
        value.course_id === r.all.id &&
        value.progress_status === "completed" &&
        value.progress_percent === 100,
    ),
    "Admin report did not receive real course completion",
  );
  await adminA.get("/admin/dashboard/summary");
  await adminAB.get("/admin/analytics/results");
  await owner.get(`/admin/users/${state.accounts.employeeA.id}/progress`);
  const csv = await owner.call(
    "GET",
    `/admin/reports/export.csv?user_id=${state.accounts.employeeA.id}`,
    undefined,
    200,
    { response: true, bytes: true },
  );
  check(
    csv.raw.includes("100") && csv.raw.includes("Общий курс"),
    "CSV export omitted real completion",
  );
  // Response.text() removes the BOM, so inspect the exported bytes separately.
  const csvBytes = csv.bytes;
  check(csvBytes[0] === 0xef && csvBytes[1] === 0xbb && csvBytes[2] === 0xbf, "CSV has no UTF-8 BOM");

  const courseEdit = courseInput(r.all.title);
  courseEdit.description = "Дополнение к общему курсу";
  courseEdit.modules.forEach((module, index) => {
    module.id = r.all.modules[index].id;
    module.blocks.forEach((block, blockIndex) => {
      block.id = r.all.modules[index].blocks[blockIndex].id;
    });
  });
  const editedCourse = await owner.call("PUT", `/admin/courses/${r.all.id}`, courseEdit);
  check(editedCourse.id === r.all.id && editedCourse.status === "published", "Course edit changed publication or ID");
  check(editedCourse.modules[0].blocks[0].id === courseEdit.modules[0].blocks[0].id, "Course edit changed an unchanged block ID");
  const employeeCourse = await employee.get(`/employee/courses/${r.all.id}`);
  check(employeeCourse.progress_percent === 100 && employeeCourse.description === courseEdit.description, "Employee did not retain progress on the updated course");

  // Let a real one-minute deadline pass; no database clock edits or fake timers.
  const remaining = Date.parse(timed.deadline_at) - Date.now() + 1200;
  if (remaining > 0)
    await new Promise((resolve) => setTimeout(resolve, remaining));
  await employee.call(
    "PUT",
    `/employee/attempts/${timed.id}/answers`,
    { answers: correctAnswers(r.timed) },
    [200, 409],
  );
  const expired = await employee.get(`/employee/attempts/${timed.id}`);
  check(
    expired.status === "failed" &&
      expired.score_percent === 0 &&
      expired.timed_out,
    "Late answers changed an expired attempt",
  );
  await employee.post(`/employee/exams/${r.timed.id}/attempts`, undefined, 409);
  await employee.call(
    "PUT",
    `/employee/attempts/${timed.id}/answers`,
    { answers: [] },
    409,
  );
  await employee.post("/auth/logout", undefined, 204);
  await employee.get("/employee/dashboard", 401);
  await employee.login(state.accounts.employeeA);
  await saveState();
}

function assertNoAnswerLeak(attempt) {
  check(
    attempt.score_percent == null && attempt.score_points == null,
    "Premature grade leak",
  );
  for (const question of attempt.questions) {
    check(!("explanation" in question), "Explanation revealed before grading");
    for (const option of question.options)
      check(
        !("is_correct" in option),
        "Correct option revealed before grading",
      );
  }
  for (const answer of attempt.answers)
    check(
      !("is_correct" in answer) && !("points_awarded" in answer),
      "Answer grading revealed before submission",
    );
}
function correctAnswers(exam) {
  return exam.questions.map((question) => ({
    question_id: question.id,
    selected_option_ids: question.options
      .filter((value) => value.is_correct)
      .map((value) => value.id),
    text_answer:
      question.type === "free_text"
        ? "Выслушать посетителя, уточнить проблему и предложить решение."
        : "",
  }));
}
function wrongAnswers(exam) {
  return exam.questions.map((question) => ({
    question_id: question.id,
    selected_option_ids: question.options
      .filter((value) => !value.is_correct)
      .map((value) => value.id),
  }));
}
async function saveAndSubmit(client, attempt, answers) {
  await client.call("PUT", `/employee/attempts/${attempt.id}/answers`, {
    answers,
  });
  return client.post(`/employee/attempts/${attempt.id}/submit`);
}

try {
  await verify();
  console.log(`PASS ${results.length} API checks`);
} catch (error) {
  console.error(error.stack);
  process.exitCode = 1;
} finally {
  await saveState();
  await writeFile(
    `${out}/${process.env.QA_REUSE_STATE === "1" ? "api-sequences" : "api-results"}.json`,
    JSON.stringify(
      {
        success: process.exitCode !== 1,
        created_at: new Date().toISOString(),
        passed: results.filter((value) => value.pass).length,
        failed: results.filter((value) => !value.pass).length,
        checks: results,
      },
      null,
      2,
    ),
    { mode: 0o600 },
  );
}
