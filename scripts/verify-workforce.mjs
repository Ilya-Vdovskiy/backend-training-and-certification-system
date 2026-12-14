// Writes only to the explicitly authorized disposable local QA API. No secrets
// are stored in the verification report or printed to stdout.
import assert from "node:assert/strict";
import { mkdir, writeFile } from "node:fs/promises";
import { spawnSync } from "node:child_process";
import { Client, organization, user, rows, checks } from "./qa-helpers.mjs";
const superClient = new Client("wf.platform");
const state = {};
const out = process.env.QA_WORKFORCE_OUT_DIR || "out/qa-workforce";
const cyclesReady = process.env.QA_CYCLES_READY === "1";
const key = `wf-${Date.now().toString(36)}`;
function equal(actual, want, message) {
  assert.equal(actual, want, message);
}
function clock(org, id, action) {
  const result = spawnSync("go", ["run", "scripts/qa-workforce-clock.go"], {
    env: {
      ...process.env,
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
  position_names: [position],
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
    unrelated = await user(owner, `${key}-unrelated`, deptA.id),
    other = await user(owner, `${key}-other`, deptB.id),
    admin = await user(owner, `${key}-admin`, deptA.id, "admin", [deptA.id]);
  const position = "Повар QA";
  for (const account of [trainee.account, other.account]) {
    const updated = await owner.call("PATCH", `/admin/users/${account.id}`, { position });
    equal(updated.position, position, "Position was not stored in the employee profile");
  }
  for (const path of ["/admin/positions", "/admin/competencies", "/admin/practice-templates", "/admin/workforce-analytics"]) {
    await owner.get(path, 404);
  }
  for (const path of ["/employee/skills", "/employee/mentoring"]) {
    await trainee.client.get(path, 404);
  }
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
    programBody(deptB.id, position, course.id),
    403,
  );
  await owner.post(
    "/admin/programs",
    programBody(deptB.id, position, course.id),
    400,
  );
  const program = await admin.client.post(
    "/admin/programs",
    programBody(deptA.id, position, course.id),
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
  await owner.post(
    `/admin/programs/${program.id}/enroll`,
    { user_id: unrelated.account.id },
    404,
  );
  equal((await owner.get(`/admin/programs/${program.id}`)).position_names[0], position);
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
  const edited = programBody(deptA.id, position, course.id);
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
  equal((await trainee.client.get(`/employee/courses/${course.id}`)).progress_status, "completed");
  assert(rows(await trainee.client.get("/employee/notifications")).some(n => n.content_type === "program" && n.resource_id === first.id));

  const delayed = await owner.post("/admin/programs", {
    ...programBody(deptA.id, position.toUpperCase(), course.id),
    title: "Проверка задержек QA",
  });
  const delayedCycle = await owner.post(`/admin/programs/${delayed.id}/enroll`, { user_id: trainee.account.id });
  const archived = await owner.post(`/admin/courses/${course.id}/archive`);
  equal(archived.status, "archived", "assigned course can be closed explicitly");
  await owner.post(`/admin/programs/${delayed.id}/run`);
  const analytics = await admin.client.get("/admin/analytics");
  assert.ok(analytics.bottlenecks.some((row) => row.enrollment_id === delayedCycle.id), "Blocked program stage missing from analytics");
  assert.ok(Array.isArray(analytics.weak_questions));
  assert.equal(analytics.expiring_competencies, undefined);
  assert.ok(!(await foreign.get("/admin/analytics")).bottlenecks.some((row) => row.enrollment_id === delayedCycle.id));
  await trainee.client.get(`/employee/courses/${course.id}`, 404);
  const restored = await owner.post(`/admin/courses/${course.id}/restore`);
  equal(restored.status, "published", "restoring an archived course resumes access");

  const sharedExam = await owner.post("/admin/exams", {
    title: "Проверка двух программ QA",
    passing_score_percent: 100,
    max_attempts: 1,
    subdivision_ids: [deptA.id],
    questions: [{type: "single_choice", question_text: "Выберите правильный ответ", position: 1, points: 1,
      options: [{option_text:"Да",position:1,is_correct:true},{option_text:"Нет",position:2,is_correct:false}]}],
  }, 201);
  const examProgram = (title) => programBody(deptA.id, position, null, {
    title,
    steps: [{title, exam_id: sharedExam.id, course_id: null, offset_days: 0, due_days: 1}],
  });
  const enrollments = [];
  for (const title of ["Первая программа QA", "Вторая программа QA"]) {
    const testProgram = await owner.post("/admin/programs", examProgram(title));
    const enrollment = await owner.post(`/admin/programs/${testProgram.id}/enroll`, {user_id: trainee.account.id});
    await owner.post(`/admin/programs/${testProgram.id}/run`);
    enrollments.push({program: testProgram.id, enrollment: enrollment.id});
  }
  const examPath = `/employee/exams/${sharedExam.id}`;
  async function completeExamStep(target) {
    const summary = await trainee.client.get(examPath);
    equal(summary.program_enrollment_id, target.enrollment, "Shared exam targeted the wrong training step");
    equal(summary.remaining_attempts, 1, "A different training step consumed this step's attempt budget");
    const attempt = await trainee.client.post(`${examPath}/attempts`, undefined, 201);
    equal(attempt.cycle_attempt_number, 1);
    const correct = sharedExam.questions[0].options.find(option => option.is_correct);
    await trainee.client.call("PUT", `/employee/attempts/${attempt.id}/answers`, {answers:[{
      question_id:sharedExam.questions[0].id, selected_option_ids:[correct.id],
    }]});
    equal((await trainee.client.post(`/employee/attempts/${attempt.id}/submit`)).status, "passed");
    return attempt.id;
  }
  for (const [index, target] of enrollments.entries()) {
    await completeExamStep(target);
    for (const registered of enrollments) await owner.post(`/admin/programs/${registered.program}/run`);
    equal((await trainee.client.get(`/employee/programs/${target.enrollment}`)).status, "completed");
    if (index === 0) equal((await trainee.client.get(`/employee/programs/${enrollments[1].enrollment}`)).status, "active");
  }
  if (cyclesReady) {
    const recurring = await owner.post("/admin/programs", {
      ...examProgram("Повторная аттестация QA"), kind: "recertification", recurrence_days: 1,
    });
    const first = await owner.post(`/admin/programs/${recurring.id}/enroll`, {user_id: trainee.account.id});
    await owner.post(`/admin/programs/${recurring.id}/run`);
    const historicalAttempt = await completeExamStep({enrollment: first.id});
    await owner.post(`/admin/programs/${recurring.id}/run`);
    clock(alpha.org.id, historicalAttempt, "legacy-attempt");
    const history = await trainee.client.get(examPath);
    equal(history.program_enrollment_id, first.id);
    equal(history.can_start, false, "A completed program lost pre-upgrade evidence");
    clock(alpha.org.id, first.id, "advance-cycle");
    const next = await owner.post(`/admin/programs/${recurring.id}/enroll`, {user_id: trainee.account.id});
    assert.notEqual(next.id, first.id);
    await owner.post(`/admin/programs/${recurring.id}/run`);
    equal((await trainee.client.get(`/employee/programs/${first.id}`)).status, "completed");
    equal((await trainee.client.get(`/employee/programs/${next.id}`)).status, "active");
    await completeExamStep({enrollment: next.id});
    await owner.post(`/admin/programs/${recurring.id}/run`);
    equal((await trainee.client.get(`/employee/programs/${next.id}`)).status, "completed");
  }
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
  await mkdir(out, { recursive: true });
  await writeFile(
    `${out}/result.json`,
    JSON.stringify({ state, checks }, null, 2) + "\n",
    { mode: 0o600 },
  );
}
