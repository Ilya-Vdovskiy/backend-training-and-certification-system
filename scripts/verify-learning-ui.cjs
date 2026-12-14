/* Real browser checks against disposable fixtures from verify-learning.mjs.
 * QA_ALLOW_WRITES=isolated QA_UI_STATE=/tmp/private-state.json
 * PLAYWRIGHT_MODULE=playwright/test CHROME_PATH=/path/to/chrome node scripts/verify-learning-ui.cjs
 * No responses are mocked. Passwords, session cookies and answer bodies are not reported.
 */
const assert = require("node:assert/strict");
const { randomBytes } = require("node:crypto");
const fs = require("node:fs/promises");
const path = require("node:path");
const { chromium, expect } = require(
  process.env.PLAYWRIGHT_MODULE || "playwright/test",
);

const base = new URL(process.env.QA_UI_BASE || "http://127.0.0.1:15184");
const statePath = process.env.QA_UI_STATE;
if (
  process.env.QA_ALLOW_WRITES !== "isolated" ||
  !statePath ||
  !["127.0.0.1", "localhost", "[::1]"].includes(base.hostname)
)
  throw new Error(
    "Use QA_ALLOW_WRITES=isolated, QA_UI_STATE and a disposable localhost frontend/API.",
  );
const out = path.resolve(process.env.QA_UI_OUT || "out/qa-learning/ui");
const report = {
  started_at: new Date().toISOString(),
  base: base.origin,
  checks: [],
  screenshots: [],
  browser_errors: [],
  server_errors: [],
};
let browser,
  page,
  phase = "setup";
const check = (name) => {
  report.checks.push({ name, pass: true });
  console.log(`PASS ${name}`);
};
const step = (name) => {
  phase = name;
  console.log(`STEP ${name}`);
};
async function get(page, route) {
  const result = await page.evaluate(async (route) => {
    const response = await fetch(`/api/v1${route}`, {
      credentials: "same-origin",
    });
    return { status: response.status, data: await response.json() };
  }, route);
  assert.equal(result.status, 200, `GET ${route}: ${result.status}`);
  return result.data;
}
async function visit(route, target = page) {
  await target.goto(new URL(route, base).href);
  await expect(target.locator("main h1").first()).toBeVisible();
}
async function login(target, account) {
  await target.goto(new URL("/login", base).href);
  await target.locator("#login").fill(account.login);
  await target.locator("#password").fill(account.password);
  await target.getByRole("button", { name: "Войти", exact: true }).click();
  await expect(target).not.toHaveURL(/\/login/);
}
async function checkAccountsAndSettings(owner, student) {
  const suffix = Date.now().toString(36);
  const source = `Учебный отдел ${suffix}`, destination = `Новый отдел ${suffix}`;
  const studentName = `Сотрудник ${suffix}`;
  const startLogin = `ui.${suffix}`, newLogin = `ui.updated.${suffix}`;
  const [temporaryPassword, studentPassword, replacement] =
    Array.from({ length: 3 }, () => randomBytes(18).toString("base64url"));

  const cookie = (await owner.context().cookies()).find(({ name }) => name.endsWith("lms_session"));
  const secondsLeft = cookie.expires - Date.now() / 1000;
  assert.ok(cookie.httpOnly && secondsLeft > 29 * 86400 && secondsLeft <= 30 * 86400 + 1);
  await visit("/people", owner);
  await expect(owner.getByRole("button", { name: "Импорт из файла" })).toBeVisible();
  await expect(owner.getByRole("link", { name: "Импорт и приглашения" })).toHaveCount(0);

  await visit("/settings", owner);
  const timezone = owner.getByLabel("Часовой пояс");
  await expect(timezone).toBeVisible();
  await expect(timezone.locator('option[value="Europe/Moscow"]')).toHaveText(/Москва/);
  const originalTimezone = await timezone.inputValue();
  const nextTimezone = originalTimezone === "Europe/Moscow" ? "Asia/Yekaterinburg" : "Europe/Moscow";
  await timezone.selectOption(nextTimezone);
  await owner.getByRole("button", { name: "Сохранить", exact: true }).click();
  await expect(owner.getByRole("status")).toContainText("Настройки сохранены");
  await owner.reload();
  await expect(timezone).toHaveValue(nextTimezone);
  await expect(owner.getByRole("heading", { name: "Уведомления" })).toHaveCount(0);
  await expect(owner.getByRole("heading", { name: "Активные сеансы" })).toBeVisible();
  await expect(owner.getByText("Это устройство", { exact: true })).toBeVisible();
  await expect(owner.getByRole("button", { name: "Изменить логин" })).toBeVisible();
  await expect(owner.getByRole("button", { name: "Изменить пароль" })).toBeVisible();
  await shot("organization-settings", owner);
  const viewport = owner.viewportSize();
  await owner.setViewportSize({ width: 390, height: 844 });
  await shot("organization-settings-phone", owner);
  await owner.setViewportSize(viewport);
  await timezone.selectOption(originalTimezone);
  await owner.getByRole("button", { name: "Сохранить", exact: true }).click();
  await expect(owner.getByRole("status")).toContainText("Настройки сохранены");

  await visit("/subdivisions", owner);
  for (const name of [source, destination]) {
    await owner.getByRole("button", { name: "Добавить подразделение" }).click();
    await owner.getByLabel("Название", { exact: true }).fill(name);
    await owner.getByRole("dialog").getByRole("button", { name: "Сохранить" }).click();
    await expect(owner.getByText(name, { exact: true })).toBeVisible();
  }
  await visit("/people", owner);
  await owner.getByRole("button", { name: "Добавить сотрудника" }).click();
  await expect(owner.getByLabel(/Эл. почта/)).not.toHaveAttribute("required", "");
  await owner.getByLabel("Фамилия", { exact: true }).fill(studentName);
  await owner.getByLabel("Имя", { exact: true }).fill("Иван");
  await owner.getByLabel("Должность", { exact: true }).fill("Стажёр");
  await owner.getByLabel("Основное подразделение").selectOption({ label: source });
  await owner.getByLabel("Логин", { exact: true }).fill(startLogin);
  await owner.getByLabel("Начальный пароль").fill(temporaryPassword);
  await owner.getByRole("dialog").getByRole("button", { name: "Сохранить" }).click();
  await expect(owner.getByRole("dialog")).toHaveCount(0);
  await owner.getByRole("textbox", { name: "Поиск сотрудников" }).fill(studentName);
  const studentRow = owner.getByRole("row").filter({ hasText: studentName });
  await expect(studentRow).toContainText("Почта не указана");

  await visit("/subdivisions", owner);
  const sourceRow = owner.getByRole("row").filter({ hasText: source });
  await sourceRow.evaluate((row) => row.scrollIntoView({ block: "center" }));
  await sourceRow.getByRole("button", { name: `Действия: ${source}` }).click();
  await owner.getByRole("button", { name: "В архив", exact: true }).click();
  const archive = owner.getByRole("dialog", { name: "Архивирование подразделения" });
  await archive.getByRole("button", { name: "В архив", exact: true }).click();
  await expect(archive.getByRole("alert")).toContainText("Выберите, куда перенести");
  await archive.getByLabel("Куда перенести сотрудников").selectOption({ label: destination });
  await shot("occupied-subdivision-archive", owner);
  await archive.getByRole("button", { name: "Перенести и архивировать" }).click();
  await expect(archive).toHaveCount(0);
  await expect(sourceRow).toHaveCount(0);
  await owner.getByRole("button", { name: "Архив", exact: true }).click();
  await expect(sourceRow).toBeVisible();
  await visit("/people", owner);
  await owner.getByRole("textbox", { name: "Поиск сотрудников" }).fill(studentName);
  await expect(studentRow).toContainText(destination);

  await login(student, { login: startLogin, password: temporaryPassword });
  await expect(student).toHaveURL(/\/change-password/);
  await student.getByLabel("Временный пароль").fill(temporaryPassword);
  await student.getByLabel("Новый пароль", { exact: true }).fill(studentPassword);
  await student.getByLabel("Повторите новый пароль").fill(studentPassword);
  await student.getByRole("button", { name: "Сохранить пароль" }).click();
  await expect(student).toHaveURL(/\/login/);
  await login(student, { login: startLogin, password: studentPassword });
  await visit("/settings", student);
  await student.getByLabel("Новый логин").fill(newLogin);
  await student.locator("#account-login-password").fill("incorrect-current-password");
  await student.getByRole("button", { name: "Изменить логин" }).click();
  await expect(student.getByRole("alert")).toContainText("Текущий пароль указан неверно");
  await student.locator("#account-login-password").fill(studentPassword);
  await student.getByRole("button", { name: "Изменить логин" }).click();
  await expect(student.getByRole("status")).toContainText("Логин изменён");
  await login(student, { login: newLogin, password: studentPassword });
  await visit("/settings", student);
  await student.locator("#account-password-current").fill(studentPassword);
  await student.locator("#account-password-new").fill(replacement);
  await student.getByRole("button", { name: "Изменить пароль" }).click();
  await expect(student.getByRole("status")).toContainText("Пароль изменён");
  await login(student, { login: newLogin, password: replacement });
  await expect(student).toHaveURL(/\/learn$/);
}

async function checkProgramsAndAnalytics(owner, course) {
  await visit("/programs", owner);
  for (const removed of ["Должности", "Компетенции", "Практика", "Аналитика развития", "Сеансы и вход"]) {
    await expect(owner.locator(".sidebar").getByRole("link", { name: removed, exact: true })).toHaveCount(0);
  }
  await owner.getByRole("button", { name: "Создать программу" }).click();
  const editor = owner.getByRole("dialog", { name: "Новая программа" });
  const title = `Проверка формы программы ${Date.now().toString(36)}`;
  await editor.getByLabel("Название", { exact: true }).fill(title);
  await editor.getByLabel("Должности", { exact: true }).fill("Кассир QA");
  await editor.getByRole("button", { name: "Добавить", exact: true }).click();
  await editor.getByLabel("Курс", { exact: true }).selectOption(course.id);
  await editor.getByLabel("Название этапа").fill("Первый день");
  await editor.getByLabel("Программа действует").uncheck();
  await expect(editor.getByText("0 открывает этап в день отсчёта.")).toBeVisible();
  await shot("program-editor", owner);
  const viewport = owner.viewportSize();
  await owner.setViewportSize({ width: 390, height: 844 });
  await shot("program-editor-phone", owner);
  await owner.setViewportSize(viewport);
  await editor.getByRole("button", { name: "Сохранить программу" }).click();
  const program = owner.getByRole("row").filter({ hasText: title });
  await expect(program).toContainText("Выключена");
  await program.getByRole("button", { name: "Изменить" }).click();
  await expect(owner.getByRole("button", { name: "Удалить должность Кассир QA" })).toBeVisible();
  await owner.getByRole("dialog").getByRole("button", { name: "Отмена", exact: true }).click();

  await visit("/analytics", owner);
  await owner.getByRole("button", { name: "Этапы и вопросы" }).click();
  await expect(owner.getByRole("heading", { name: "Задержки в программах" })).toBeVisible();
  await expect(owner.getByRole("heading", { name: "Вопросы с частыми ошибками" })).toBeVisible();
  await shot("combined-analytics", owner);
}

async function shot(name, target = page) {
  await target.evaluate(() => window.scrollTo(0, 0));
  await target.screenshot({
    path: path.join(out, `${name}.png`),
    fullPage: true,
    animations: "disabled",
  });
  report.screenshots.push(`${name}.png`);
  const overflow = await target.evaluate(() => ({
    width: innerWidth,
    scroll: document.documentElement.scrollWidth,
  }));
  assert.ok(
    overflow.scroll <= overflow.width + 1,
    `${name}: horizontal overflow ${overflow.scroll}/${overflow.width}`,
  );
}
function monitor(target) {
  target.on("pageerror", (error) => report.browser_errors.push(error.message));
  target.on("response", (response) => {
    if (response.status() >= 500)
      report.server_errors.push({
        status: response.status(),
        url: new URL(response.url()).pathname,
      });
  });
  target.on("dialog", (dialog) => dialog.accept());
}
function noAnswerKey(attempt) {
  for (const question of attempt.questions || []) {
    assert.equal(
      "explanation" in question,
      false,
      "Unfinished question exposes explanation",
    );
    for (const option of question.options || [])
      assert.equal(
        "is_correct" in option,
        false,
        "Unfinished question exposes correct option",
      );
  }
  for (const answer of attempt.answers || []) {
    assert.equal(
      "is_correct" in answer,
      false,
      "Unfinished answer exposes correctness",
    );
    assert.equal(
      "points_awarded" in answer,
      false,
      "Unfinished answer exposes grade",
    );
  }
}
async function startExam(resource) {
  await visit(`/learn/exams/${resource.id}`);
  await page
    .getByRole("button", { name: /^(Начать тест|Продолжить попытку)$/ })
    .click();
  await expect(page).toHaveURL(/\/learn\/attempts\//);
  await expect(page.locator("#attempt-question-heading")).toBeVisible();
  const id = new URL(page.url()).pathname.split("/").pop();
  return get(page, `/employee/attempts/${id}`);
}
async function fillQuestion(question) {
  if (question.type === "free_text") {
    const field = page.locator(`#answer-${question.id}`);
    await expect(field).toHaveAttribute("maxlength", "10000");
    await field.fill(
      "Выслушаю посетителя, уточню обстоятельства и предложу спокойное решение в пределах полномочий.",
    );
  } else {
    for (const option of question.options.filter((value) => value.is_correct))
      await page.locator(`input[value="${option.id}"]`).check();
  }
}
async function answerExam(resource, { reload = false } = {}) {
  const summary = await get(page, `/employee/exams/${resource.id}`);
  if (
    !summary.active_attempt_id &&
    ["passed", "pending_review", "failed"].includes(summary.latest_status)
  ) {
    const history = await get(page, "/employee/results?page_size=100");
    const previous = history.items.find(
      (attempt) => attempt.exam_id === resource.id,
    );
    assert.ok(previous, "Completed attempt is available in history");
    await visit(`/learn/results/${previous.id}`);
    await expect(page.locator(".learn-result-hero")).toBeVisible();
    return get(page, `/employee/attempts/${previous.id}`);
  }
  const attempt = await startExam(resource);
  noAnswerKey(attempt);
  const keys = new Map(
    resource.questions.map((question) => [question.id, question]),
  );
  for (let index = 0; index < attempt.questions.length; index++) {
    await page
      .getByRole("button", { name: new RegExp(`^Вопрос ${index + 1}(,|$)`) })
      .click();
    await fillQuestion(keys.get(attempt.questions[index].id));
    await expect(page.locator(".learn-save-status")).toHaveText(
      "Все ответы сохранены",
    );
    if (reload && index === 0) {
      await page.reload();
      await expect(page.locator("#attempt-question-heading")).toBeVisible();
      const resumed = await get(page, `/employee/attempts/${attempt.id}`);
      assert.equal(resumed.id, attempt.id);
      assert.ok(
        resumed.answers.some(
          (answer) => answer.question_id === attempt.questions[index].id,
        ),
      );
      noAnswerKey(resumed);
      check("Cookie reload restores attempt and saved answer");
    }
  }
  await page
    .locator(".learn-attempt-sidebar")
    .getByRole("button", { name: "Завершить тест", exact: true })
    .click();
  await expect(page).toHaveURL(new RegExp(`/learn/results/${attempt.id}$`));
  await expect(page.locator(".learn-result-hero")).toBeVisible();
  return get(page, `/employee/attempts/${attempt.id}`);
}

(async () => {
  await fs.mkdir(out, { recursive: true });
  const state = JSON.parse(await fs.readFile(statePath, "utf8"));
  const r = state.resources;
  browser = await chromium.launch({
    headless: true,
    ...(process.env.CHROME_PATH
      ? { executablePath: process.env.CHROME_PATH }
      : {}),
    args: ["--no-sandbox", "--disable-dev-shm-usage"],
  });
  const context = await browser.newContext({
    viewport: { width: 1440, height: 1000 },
    serviceWorkers: "block",
    reducedMotion: "reduce",
  });
  page = await context.newPage();
  monitor(page);

  const fixtureContext = await browser.newContext({ serviceWorkers: "block" });
  const fixtureOwner = await fixtureContext.newPage();
  monitor(fixtureOwner);
  await login(fixtureOwner, state.accounts.alphaOwner);
  if (process.env.QA_ACCOUNTS_ONLY === "1") {
    step("Organization settings, employees, archive and credentials");
    await checkAccountsAndSettings(fixtureOwner, page);
    check("Persistent cookie, integrated account settings, optional email, subdivision transfer and changed credentials");
    await checkProgramsAndAnalytics(fixtureOwner, r.all);
    check("Removed menu entries, program form and combined analytics");
    await visit("/learn/notifications");
    await expect(page).toHaveURL(/\/learn$/);
    await expect(page.getByRole("link", { name: "Уведомления", exact: true })).toHaveCount(0);
    await visit("/learn/profile");
    await expect(page.getByRole("link", { name: "Уведомления", exact: true })).toHaveCount(0);
    check("Obsolete notification bookmark redirects to employee dashboard");
    const operatorContext = await browser.newContext({ serviceWorkers: "block" });
    const operator = await operatorContext.newPage();
    monitor(operator);
    await login(operator, state.platform);
    const organizationRow = operator.getByRole("row").filter({ hasText: r.alpha.name });
    await organizationRow.getByRole("button", { name: "Войти как руководитель" }).click();
    await expect(operator).toHaveURL(new URL("/", base).href);
    await operatorContext.clearCookies({ name: "lms_session" });
    await operator.getByRole("link", { name: "Настройки", exact: true }).click();
    await expect(operator).toHaveURL(/\/platform$/);
    assert.equal((await get(operator, "/auth/me")).role, "super_admin");
    await operatorContext.close();
    check("Expired delegated cookie restores the platform session without a new login");
    assert.deepEqual(report.browser_errors, []);
    assert.deepEqual(report.server_errors, []);
    return;
  }
  step("Assignment lifecycle and Excel download");
  await visit("/assignments", fixtureOwner);
  await fixtureOwner.getByRole("button", { name: "Назначить обучение", exact: true }).click();
  const form = fixtureOwner.getByRole("dialog", { name: "Назначить обучение" });
  await expect(form.locator("#assign-type option")).toHaveText(["Курс", "Тест"]);
  await form.locator("#assign-course").selectOption(r.hidden.id);
  await form.getByRole("button", { name: "Назначить", exact: true }).click();
  const assignedRow = fixtureOwner.getByRole("row").filter({ hasText: r.hidden.title });
  await assignedRow.getByRole("button", { name: "Отменить", exact: true }).click();
  await assignedRow.getByRole("button", { name: "Удалить", exact: true }).click();
  await expect(fixtureOwner.getByRole("status").filter({ hasText: "Назначение удалено" })).toBeVisible();
  await expect(assignedRow).toHaveCount(0);
  await visit("/reports", fixtureOwner);
  const download = fixtureOwner.waitForEvent("download");
  await fixtureOwner.getByRole("button", { name: "Скачать CSV", exact: true }).click();
  const reportBytes = await fs.readFile(await (await download).path());
  assert.deepEqual([...reportBytes.subarray(0, 3)], [0xef, 0xbb, 0xbf]);
  assert.ok(reportBytes.toString("utf8").includes(r.all.title));
  check("Assignment type, cancel then delete, and readable UTF-8 Excel download");

  step("Reference uploaded image in disposable knowledge fixture");
  const materialPath = `/admin/collections/${r.globalKnowledge.id}/items/${r.material.id}`;
  const material = await get(fixtureOwner, materialPath);
  const attachments = material.content.attachments || [];
  if (!attachments.some((value) => value.media_asset_id === r.asset.id)) {
    const response = await fixtureOwner.evaluate(
      async ({ route, body }) => {
        const result = await fetch(`/api/v1${route}`, {
          method: "PUT",
          headers: { "Content-Type": "application/json", "X-CSRF-Guard": "1" },
          body: JSON.stringify(body),
        });
        return result.status;
      },
      {
        route: materialPath,
        body: {
          type: material.type,
          name: material.name,
          description: material.description || null,
          instructions: material.instructions || null,
          position: material.position,
          content: {
            ...material.content,
            attachments: [
              ...attachments,
              {
                media_asset_id: r.asset.id,
                kind: "image",
                url: r.asset.url,
                title: "Схема",
              },
            ],
          },
        },
      },
    );
    assert.equal(response, 200, "Reference isolated fixture media");
  }
  const timerAssignment = await fixtureOwner.evaluate(
    async (body) => {
      const response = await fetch("/api/v1/admin/assignments", {
        method: "POST",
        headers: { "Content-Type": "application/json", "X-CSRF-Guard": "1" },
        body: JSON.stringify(body),
      });
      return response.status;
    },
    {
      content_type: "exam",
      exam_id: r.timed.id,
      target_type: "user",
      user_id: state.accounts.trainee.id,
    },
  );
  assert.ok(
    [201, 409].includes(timerAssignment),
    `Assign isolated timer fixture: ${timerAssignment}`,
  );
  await fixtureContext.close();

  step("Employee login, cookie restore and guards");
  await login(page, state.accounts.trainee);
  await expect(page).toHaveURL(/\/learn$/);
  await expect(page.locator(".sidebar")).not.toContainText("Организация");
  await page.reload();
  await expect(page.locator("main h1")).toHaveText(/Добрый|Обзор|обучение/i);
  for (const route of ["/people", "/platform", "/reviews"]) {
    await page.goto(new URL(route, base).href);
    await expect(page).toHaveURL(/\/learn$/);
  }
  check("Employee login, cookie restoration and three admin route guards");

  step("Responsive layout and keyboard navigation");
  await shot("dashboard-desktop-light");
  await page.setViewportSize({ width: 768, height: 1024 });
  await shot("dashboard-tablet-light");
  await page.setViewportSize({ width: 390, height: 844 });
  await expect(page.locator(".learn-mobile-nav a")).toHaveCount(5);
  await page.getByRole("button", { name: "Открыть меню" }).click();
  await expect(page.getByRole("dialog")).toBeVisible();
  await page.keyboard.press("Escape");
  await expect(page.getByRole("dialog")).toHaveCount(0);
  await expect(
    page.getByRole("button", { name: "Открыть меню" }),
  ).toBeFocused();
  await shot("dashboard-phone-light");
  await page.getByRole("button", { name: "Включить тёмную тему" }).click();
  await shot("dashboard-phone-dark");
  await page.getByRole("button", { name: "Включить светлую тему" }).click();
  await page.setViewportSize({ width: 1440, height: 1000 });
  check(
    "Desktop, tablet, phone, dark theme, five mobile tabs and Escape focus return",
  );

  step("Persisted course filters");
  await visit("/learn/courses");
  await page.getByRole("tab", { name: "Обязательные" }).click();
  await page.getByRole("searchbox", { name: "Поиск курсов" }).fill("Общий");
  await expect(page.locator(".learn-course-row")).toHaveCount(1);
  await page.reload();
  await expect(page.getByRole("tab", { name: "Обязательные" })).toHaveAttribute(
    "aria-selected",
    "true",
  );
  await expect(
    page.getByRole("searchbox", { name: "Поиск курсов" }),
  ).toHaveValue("Общий");
  await expect(page.locator(".learn-course-row")).toHaveCount(1);
  await page.getByRole("tab", { name: "Все", exact: true }).click();
  await page.getByRole("searchbox", { name: "Поиск курсов" }).fill("");
  check("Course category and search survive reload");

  step("Assigned course, typed blocks, protected image and progress");
  await visit(`/learn/courses/${r.all.id}`);
  let course = await get(page, `/employee/courses/${r.all.id}`);
  if (course.progress_status === "not_started") {
    await page
      .getByRole("button", { name: "Начать обучение", exact: true })
      .click();
    await expect(
      page.getByRole("button", { name: "Материал изучен", exact: true }),
    ).toBeVisible();
  }
  await page.locator(".learn-block-link").first().click();
  await expect(
    page
      .locator(".learn-content strong")
      .filter({ hasText: "Важная информация" }),
  ).toBeVisible();
  await shot("course-desktop");
  await page.setViewportSize({ width: 390, height: 844 });
  await shot("course-phone");
  await page.setViewportSize({ width: 1440, height: 1000 });
  for (let iteration = 0; iteration < 30; iteration++) {
    course = await get(page, `/employee/courses/${r.all.id}`);
    if (course.materials_completed) break;
    const complete = page.getByRole("button", {
      name: "Материал изучен",
      exact: true,
    });
    const response = page.waitForResponse(
      (value) =>
        value.request().method() === "POST" &&
        /\/blocks\/[^/]+\/complete$/.test(new URL(value.url()).pathname),
    );
    await complete.click();
    assert.equal((await response).status(), 200);
  }
  course = await get(page, `/employee/courses/${r.all.id}`);
  assert.equal(course.materials_completed, true);
  if (course.completed_exams < course.total_exams)
    assert.ok(
      course.progress_percent < 100,
      "Linked test must participate in course completion",
    );
  const mediaBlocks = course.modules
    .flatMap((module) => module.blocks)
    .filter((block) => block.type === "image");
  if (mediaBlocks.length) {
    await page
      .locator(".learn-block-link")
      .filter({ hasText: "Изображение" })
      .first()
      .click();
    await expect(page.locator(".learn-content img")).toBeVisible();
    assert.ok(
      await page
        .locator(".learn-content img")
        .evaluate((img) => img.complete && img.naturalWidth > 0),
    );
    await shot("course-protected-image");
  }
  check(
    "Server stores completed blocks; linked test keeps course incomplete; typed Markdown renders safely",
  );

  step("Linked single-choice and multiple-choice test");
  const linked = await answerExam(r.linked, { reload: true });
  assert.equal(linked.status, "passed");
  assert.equal(linked.score_percent, 100);
  await expect(page.locator(".learn-result-score")).toHaveText("100%");
  await shot("linked-result-desktop");
  await page.setViewportSize({ width: 390, height: 844 });
  await shot("linked-result-phone");
  await page.setViewportSize({ width: 1440, height: 1000 });
  await visit(`/learn/courses/${r.all.id}`);
  course = await get(page, `/employee/courses/${r.all.id}`);
  assert.equal(course.progress_status, "completed");
  assert.equal(course.progress_percent, 100);
  check(
    "Single and multiple choice server grading, answer-key protection and linked course completion",
  );

  step("Free-text submission and scoped administrator grading");
  const manual = await answerExam(r.manual);
  if (manual.status === "pending_review") {
    assert.equal(manual.status, "pending_review");
    assert.equal(manual.score_percent, null);
    noAnswerKey(manual);
    await expect(page.locator(".learn-result-score")).toHaveCount(0);
    await expect(
      page.getByRole("heading", { name: "Разбор ответов" }),
    ).toHaveCount(0);
    await shot("pending-review");
    const reviewerContext = await browser.newContext({
      viewport: { width: 1440, height: 1000 },
      serviceWorkers: "block",
    });
    const reviewer = await reviewerContext.newPage();
    monitor(reviewer);
    await login(reviewer, state.accounts.alphaOwner);
    await visit("/reviews", reviewer);
    await expect(
      reviewer.locator(`a[href="/reviews/${manual.id}"]`),
    ).toBeVisible();
    await visit(`/reviews/${manual.id}`, reviewer);
    await reviewer
      .getByRole("button", { name: "Сохранить оценки", exact: true })
      .click();
    const input = reviewer.locator('input[type="number"]');
    await expect(reviewer.locator("#manual-grade-form")).toHaveClass(
      /was-validated/,
    );
    assert.equal(
      await input.first().evaluate((field) => field.validity.valid),
      false,
    );
    for (const question of manual.questions.filter(
      (q) => q.type === "free_text",
    ))
      await reviewer
        .locator(`#grade-${question.id}`)
        .fill(String(question.points));
    await shot("manual-review-desktop", reviewer);
    await reviewer
      .getByRole("button", { name: "Сохранить оценки", exact: true })
      .click();
    await expect(
      reviewer.getByText(
        "Проверка завершена. Сотруднику доступен итоговый результат.",
      ),
    ).toBeVisible();
    await page.reload();
    await expect(page.locator(".learn-result-score")).toHaveText("100%");
    const reviewed = await get(page, `/employee/attempts/${manual.id}`);
    assert.equal(reviewed.status, "passed");
    assert.ok(reviewed.reviewed_at);
    await reviewerContext.close();
  } else {
    assert.equal(manual.status, "passed");
    assert.equal(manual.score_percent, 100);
    assert.ok(manual.reviewed_at);
    console.log(
      "REUSE previously reviewed isolated fixture; fresh fixtures exercise the pending/review steps",
    );
  }
  check(
    "Free-text stays pending without score/key until required manual grade; reviewed result reaches employee",
  );

  step("Results, knowledge and password validation");
  await visit("/learn/results");
  await expect(
    page.locator(`a[href="/learn/results/${manual.id}"]`),
  ).toBeVisible();
  await visit("/learn/knowledge");
  await page.getByRole("searchbox").fill("Общий");
  await expect(
    page.locator(`a[href="/learn/knowledge/${r.globalKnowledge.id}"]`).first(),
  ).toBeVisible();
  await page.reload();
  await expect(page.getByRole("searchbox")).toHaveValue("Общий");
  await visit(
    `/learn/knowledge/${r.globalKnowledge.id}/items/${r.material.id}`,
  );
  await expect(
    page.locator("main strong").filter({ hasText: "Вежливость" }),
  ).toBeVisible();
  await expect(page.locator("main img")).toBeVisible();
  assert.ok(
    await page
      .locator("main img")
      .evaluate((img) => img.complete && img.naturalWidth > 0),
  );
  await shot("knowledge-material-desktop");
  await page.setViewportSize({ width: 390, height: 844 });
  await shot("knowledge-material-phone");
  await page.setViewportSize({ width: 1440, height: 1000 });
  const asset = await page.evaluate(async (id) => {
    const response = await fetch(`/api/v1/employee/media/${id}/content`);
    return {
      status: response.status,
      contentType: response.headers.get("content-type"),
      size: (await response.blob()).size,
    };
  }, r.asset.id);
  assert.equal(asset.status, 200);
  assert.match(asset.contentType, /image\/png/);
  assert.ok(asset.size > 0);
  await visit("/learn/notifications");
  await expect(page).toHaveURL(/\/learn$/);
  await expect(page.getByRole("link", { name: "Уведомления", exact: true })).toHaveCount(0);
  await visit("/learn/profile");
  await expect(page.locator(".learn-profile-head img")).toHaveCount(0);
  await page
    .locator("#learn-current-password")
    .fill(state.accounts.trainee.password);
  await page.locator("#learn-new-password").fill("Ui-validation-password-123");
  await page
    .locator("#learn-password-confirmation")
    .fill("Ui-different-password-123");
  await page
    .getByRole("button", { name: "Изменить пароль", exact: true })
    .click();
  await expect(
    page.getByText("Новый пароль и подтверждение не совпадают."),
  ).toBeVisible();
  await shot("profile-validation-desktop");
  check(
    "History, persisted knowledge search, protected file, obsolete notification redirect and password confirmation",
  );

  step("Real server deadline, reload and automatic submission (one minute)");
  const timerSummary = await get(page, `/employee/exams/${r.timed.id}`);
  let expired;
  if (timerSummary.can_start || timerSummary.active_attempt_id) {
    const timed = await startExam(r.timed);
    const first = new Map(r.timed.questions.map((q) => [q.id, q])).get(
      timed.questions[0].id,
    );
    await fillQuestion(first);
    await expect(page.locator(".learn-save-status")).toHaveText(
      "Все ответы сохранены",
    );
    await page.reload();
    await expect(page.locator('[role="timer"]')).toBeVisible();
    const remaining =
      Date.parse(timed.deadline_at) - Date.parse(timed.server_time);
    console.log(
      `WAIT authoritative deadline (${Math.ceil(remaining / 1000)} seconds max)`,
    );
    await expect(page).toHaveURL(new RegExp(`/learn/results/${timed.id}$`), {
      timeout: Math.max(10000, remaining + 15000),
    });
    expired = await get(page, `/employee/attempts/${timed.id}`);
  } else {
    const history = await get(page, "/employee/results?page_size=100");
    const previous = history.items.find(
      (attempt) => attempt.exam_id === r.timed.id,
    );
    assert.ok(previous, "Timed attempt is available in history");
    expired = await get(page, `/employee/attempts/${previous.id}`);
    await visit(`/learn/results/${previous.id}`);
    console.log(
      "REUSE previously expired isolated fixture; fresh fixtures wait for the real deadline",
    );
  }
  assert.notEqual(expired.status, "in_progress");
  assert.equal(expired.timed_out, true);
  assert.equal(
    expired.answers.filter(
      (answer) =>
        answer.text_answer?.trim() || answer.selected_option_ids?.length,
    ).length,
    1,
  );
  await expect(
    page.getByText("Время закончилось. Проверены сохранённые ответы."),
  ).toBeVisible();
  await shot("timed-result");
  check(
    "Real one-minute timer survives reload and server grades only saved answers on expiry",
  );

  step("Profile update keeps contacts and the current session");
  await visit("/learn/profile");
  const currentSession = await get(page, "/auth/me");
  await page.locator("#learn-phone").fill("+79991112233");
  await page.locator("#learn-telegram").fill("@ui_verified_trainee");
  await page
    .getByRole("button", { name: "Сохранить контакты", exact: true })
    .click();
  await expect(page.getByRole("status").filter({ hasText: "Контакты сохранены" })).toBeVisible();
  await page.reload();
  await expect(page).toHaveURL(/\/learn\/profile$/);
  await expect(page.locator("#learn-phone")).toHaveValue("+79991112233");
  await expect(page.locator("#learn-telegram")).toHaveValue(
    "@ui_verified_trainee",
  );
  assert.equal((await get(page, "/auth/me")).session_id, currentSession.session_id);
  check("Profile contacts persist without replacing the active session");
  assert.deepEqual(report.browser_errors, []);
  assert.deepEqual(report.server_errors, []);
  check("No browser exceptions or HTTP 5xx during real UI scenario");
  report.pass = true;
  await fs.rm(path.join(out, "failure.png"), { force: true });
})()
  .catch(async (error) => {
    report.pass = false;
    report.failure = { phase, message: error.message };
    if (page)
      try {
        await shot("failure");
      } catch {}
    console.error(`FAIL ${phase}: ${error.message}`);
    process.exitCode = 1;
  })
  .finally(async () => {
    report.finished_at = new Date().toISOString();
    await fs.mkdir(out, { recursive: true });
    await fs.writeFile(
      path.join(out, "report.json"),
      `${JSON.stringify(report, null, 2)}\n`,
    );
    if (browser) await browser.close();
  });
