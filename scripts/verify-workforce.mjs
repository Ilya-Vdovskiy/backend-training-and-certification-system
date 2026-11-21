// Writes only to the explicitly authorized disposable local QA API. No secrets
// are stored in the verification report or printed to stdout.
import assert from "node:assert/strict";
import { mkdir, writeFile } from "node:fs/promises";
import { spawnSync } from "node:child_process";
import { Client, organization, user, rows, checks } from "./qa-helpers.mjs";
const superClient = new Client("wf.platform");
const state = {};
const cyclesReady = process.env.QA_CYCLES_READY === "1";
const key = `wf-${Date.now().toString(36)}`;
function equal(actual, want, message) {
  assert.equal(actual, want, message);
}
function clock(org, id, action) {
  const result = spawnSync("go", ["run", "scripts/qa-workforce-clock.go"], {
    env: {
      ...process.env,
      GOCACHE: "/tmp/training-go-build",
      WORKFORCE_QA_DB: "training_qa_release_20261120",
      WORKFORCE_QA_ORGANIZATION: org,
      WORKFORCE_QA_RESOURCE: id,
      WORKFORCE_QA_ACTION: action,
    },
    encoding: "utf8",
  });
  assert.equal(result.status, 0, `QA fixture clock failed: ${result.stderr}`);
}
const programBody = (sub, position, course, extra = {}) => ({
  title: "Ввод в должность",
  description: "QA workforce",
  subdivision_id: sub,
  kind: "onboarding",
  base_date: "enrollment",
  recurrence_days: null,
  is_active: true,
  position_ids: [position],
  steps: [
    {
      title: "Материал первого дня",
      course_id: course,
      exam_id: null,
      offset_days: 0,
      due_days: 1,
    },
  ],
  ...extra,
});
async function main() {
  await superClient.login({
    login: process.env.BOOTSTRAP_ADMIN_EMAIL,
    password: process.env.BOOTSTRAP_ADMIN_PASSWORD,
  });
  const alpha = await organization(superClient, `${key}-a`),
    beta = await organization(superClient, `${key}-b`);
  state.organization_id = alpha.org.id;
  const owner = alpha.client,
    foreign = beta.client;
  const deptA = await owner.post(
      "/admin/subdivisions",
      { name: "Кухня", description: "QA" },
      201,
    ),
    deptB = await owner.post(
      "/admin/subdivisions",
      { name: "Зал", description: "QA" },
      201,
    );
  const trainee = await user(owner, `${key}-trainee`, deptA.id),
    mentor = await user(owner, `${key}-mentor`, deptA.id),
    other = await user(owner, `${key}-other`, deptB.id),
    admin = await user(owner, `${key}-admin`, deptA.id, "admin", [deptA.id]),
    expire = await user(owner, `${key}-expire`, deptA.id);
  const position = await owner.post("/admin/positions", {
    name: "Повар QA",
    description: "Производственная должность",
    is_active: true,
  });
  state.position_id = position.id;
  await admin.client.post(
    "/admin/positions",
    { name: "Запрещено", is_active: true },
    403,
  );
  await trainee.client.get("/admin/positions", 403);
  for (const account of [trainee.account, other.account, expire.account])
    await owner.call("PUT", "/admin/position-memberships", {
      user_id: account.id,
      position_id: position.id,
    });
  await admin.client.call(
    "PUT",
    "/admin/position-memberships",
    { user_id: other.account.id, position_id: position.id },
    404,
  );
  assert(
    rows(await admin.client.get("/admin/position-memberships")).every(
      (x) => x.subdivision_id === deptA.id,
    ),
  );
  const courseInput = {
    title: "Безопасная станция QA",
    description: "Учебный материал",
    category: "mandatory",
    duration: 5,
    subdivision_ids: [deptA.id],
    modules: [
      {
        title: "Подготовка",
        position: 1,
        blocks: [
          {
            type: "text",
            position: 1,
            content: { text: "Очистите рабочую поверхность." },
          },
        ],
      },
    ],
  };
  const draft = await owner.post("/admin/courses", courseInput, 201),
    course = await owner.post(`/admin/courses/${draft.id}/publish`);
  state.course_id = course.id;
  await admin.client.post(
    "/admin/programs",
    programBody(deptB.id, position.id, course.id),
    403,
  );
  await owner.post(
    "/admin/programs",
    programBody(deptB.id, position.id, course.id),
    400,
  );
  const program = await admin.client.post(
    "/admin/programs",
    programBody(deptA.id, position.id, course.id),
  );
  state.program_id = program.id;
  await foreign.get(`/admin/programs/${program.id}`, 404);
  await foreign.post(
    `/admin/programs/${program.id}/enroll`,
    { user_id: trainee.account.id },
    404,
  );
  await admin.client.post(
    `/admin/programs/${program.id}/enroll`,
    { user_id: other.account.id },
    404,
  );
  const first = await owner.post(`/admin/programs/${program.id}/enroll`, {
    user_id: trainee.account.id,
  });
  const again = await owner.post(`/admin/programs/${program.id}/enroll`, {
    user_id: trainee.account.id,
  });
  equal(first.id, again.id, "enroll must be idempotent");
  state.enrollment_id = first.id;
  await owner.post(`/admin/programs/${program.id}/run`);
  const detail = await trainee.client.get(`/employee/programs/${first.id}`);
  equal(detail.steps.length, 1);
  equal(detail.steps[0].status, "assigned");
  const step = detail.steps[0];
  state.step_id = step.id;
  equal(step.materials.length, 1);
  await other.client.get(`/employee/programs/${first.id}`, 404);
  await other.client.post(
    `/employee/programs/${first.id}/steps/${step.id}/materials/${step.materials[0].id}/complete`,
    undefined,
    404,
  );
  const assignments = rows(await owner.get("/admin/assignments?limit=100"));
  await owner.post(`/admin/programs/${program.id}/run`);
  equal(
    rows(await owner.get("/admin/assignments?limit=100")).length,
    assignments.length,
    "worker repeated run duplicated assignments",
  );
  const edited = programBody(deptA.id, position.id, course.id);
  edited.steps.push({
    title: "Завтрашний этап",
    course_id: course.id,
    exam_id: null,
    offset_days: 1,
    due_days: 1,
  });
  await owner.call("PUT", `/admin/programs/${program.id}`, edited);
  await owner.post(`/admin/programs/${program.id}/enroll`, {
    user_id: trainee.account.id,
  });
  equal(
    (await trainee.client.get(`/employee/programs/${first.id}`)).steps.length,
    1,
    "program edit changed issued snapshot",
  );
  await trainee.client.post(
    `/employee/programs/${first.id}/steps/${step.id}/materials/${step.materials[0].id}/complete`,
  );
  await owner.post(`/admin/programs/${program.id}/run`);
  equal(
    (await trainee.client.get(`/employee/programs/${first.id}`)).status,
    "completed",
    "actual material evidence did not complete course-only program",
  );
  const rubric = {
    title: "Подготовка станции",
    subdivision_id: deptA.id,
    is_active: true,
    steps: [
      { id: "clean", text: "Очищает поверхность", required: true },
      { id: "present", text: "Проверяет оформление", required: false },
    ],
  };
  const template = await admin.client.post("/admin/practice-templates", rubric);
  await admin.client.post(
    "/admin/practice-templates",
    { ...rubric, subdivision_id: null },
    403,
  );
  const comp = await admin.client.post("/admin/competencies", {
    title: "Подготовка рабочего места",
    subdivision_id: deptA.id,
    position_id: position.id,
    course_id: null,
    exam_id: null,
    practice_template_id: template.id,
    validity_days: 1,
    is_active: true,
  });
  state.competency_id = comp.id;
  const practice = (
    target = trainee.account.id,
    mentorID = mentor.account.id,
  ) => ({
    template_id: template.id,
    user_id: target,
    mentor_id: mentorID,
    competency_id: comp.id,
    due_at: null,
  });
  await owner.post(
    "/admin/practice-assignments",
    practice(trainee.account.id, trainee.account.id),
    400,
  );
  await admin.client.post(
    "/admin/practice-assignments",
    practice(other.account.id),
    404,
  );
  const assessment = await owner.post(
    "/admin/practice-assignments",
    practice(),
  );
  state.practice_id = assessment.id;
  await owner.call("PUT", `/admin/practice-templates/${template.id}`, {
    ...rubric,
    steps: [
      ...rubric.steps,
      { id: "new", text: "Новый критерий", required: true },
    ],
  });
  const pinned = rows(await mentor.client.get("/employee/mentoring")).find(
    (x) => x.id === assessment.id,
  );
  equal(pinned.template_version, 1);
  equal(pinned.rubric.length, 2, "updated rubric changed assigned snapshot");
  equal(
    rows(await trainee.client.get("/employee/mentoring")).length,
    0,
    "trainee has mentor grant to self",
  );
  await trainee.client.post(
    `/employee/mentoring/${assessment.id}/submit`,
    {
      outcome: "passed",
      checklist: { clean: true, present: true },
      notes: "self",
    },
    404,
  );
  await owner.post(
    `/admin/practice-assignments/${assessment.id}/submit`,
    {
      outcome: "passed",
      checklist: { clean: true, present: true },
      notes: "wrong mentor",
    },
    404,
  );
  await mentor.client.post(
    `/employee/mentoring/${assessment.id}/submit`,
    {
      outcome: "passed",
      checklist: { clean: false, present: true },
      notes: "required missing",
    },
    400,
  );
  await mentor.client.post(`/employee/mentoring/${assessment.id}/submit`, {
    outcome: "passed",
    checklist: { clean: true, present: false },
    notes: "Работает безопасно",
  });
  await mentor.client.post(
    `/employee/mentoring/${assessment.id}/submit`,
    {
      outcome: "failed",
      checklist: { clean: false, present: false },
      notes: "overwrite",
    },
    409,
  );
  const ownSkill = () =>
    trainee.client
      .get("/employee/skills")
      .then(rows)
      .then((x) => x.find((x) => x.id === comp.id));
  equal((await ownSkill()).state, "ready");
  const adminMatrix = rows(await admin.client.get("/admin/competency-matrix"));
  assert(adminMatrix.every((x) => x.employee_subdivision_id === deptA.id));
  equal(rows(await other.client.get("/employee/skills")).length, 0);
  const fail = await owner.post("/admin/practice-assignments", practice());
  await mentor.client.post(`/employee/mentoring/${fail.id}/submit`, {
    outcome: "failed",
    checklist: { clean: false, present: true, new: false },
    notes: "Нужна повторная подготовка",
  });
  if (cyclesReady) {
    equal(
      (await ownSkill()).state,
      "pending_practice",
      "fresh practical fail must remove readiness",
    );
    equal((await ownSkill()).practice_outcome, "failed");
  }
  const recovered = await owner.post("/admin/practice-assignments", practice());
  await mentor.client.post(`/employee/mentoring/${recovered.id}/submit`, {
    outcome: "passed",
    checklist: { clean: true, present: false, new: true },
    notes: "Навык восстановлен",
  });
  equal((await ownSkill()).state, "ready");
  const expiring = await owner.post(
    "/admin/practice-assignments",
    practice(expire.account.id),
  );
  await mentor.client.post(`/employee/mentoring/${expiring.id}/submit`, {
    outcome: "passed",
    checklist: { clean: true, present: true, new: true },
    notes: "Проверка срока",
  });
  clock(alpha.org.id, expiring.id, "expire-practice");
  state.expired_practice_id = expiring.id;
  equal(
    rows(await expire.client.get("/employee/skills")).find(
      (x) => x.id === comp.id,
    ).state,
    "expired",
    "aged practical evidence must expire",
  );
  const analytics = await admin.client.get("/admin/workforce-analytics");
  assert(
    analytics.expiring_competencies.some(
      (x) => x.user_id === expire.account.id,
    ),
  );
  assert(
    Array.isArray(analytics.weak_questions) &&
      Array.isArray(analytics.bottlenecks),
  );
  await owner.post(`/admin/courses/${course.id}/archive`);
  await owner.post(`/admin/programs/${program.id}/run`);
  const expiryProgram = rows(
    await expire.client.get("/employee/programs"),
  ).find((x) => x.program_id === program.id);
  if (expiryProgram) {
    const blocked = await expire.client.get(
      `/employee/programs/${expiryProgram.id}`,
    );
    assert(
      blocked.steps.every(
        (x) =>
          x.status === "blocked" ||
          x.status === "completed" ||
          x.status === "queued",
      ),
    );
    assert(
      blocked.steps.every((x) => !x.materials.length),
      "archived course material leaked",
    );
  }
  state.latest_practical_outcome_verified = cyclesReady;
}
try {
  await main();
  console.log(
    JSON.stringify({
      ok: true,
      checks: checks.length,
      cycles_ready: cyclesReady,
    }),
  );
} finally {
  await mkdir("out/qa-workforce", { recursive: true });
  await writeFile(
    "out/qa-workforce/result.json",
    JSON.stringify({ state, checks }, null, 2) + "\n",
    { mode: 0o600 },
  );
}
