// Compare a synthetic learning history and protected media before and after restore.
import assert from "node:assert/strict";
import { createHash } from "node:crypto";
import { readFile, writeFile } from "node:fs/promises";
import { base, Client, rows } from "../scripts/qa-helpers.mjs";

const [phase, scenarioPath, resultPath] = process.argv.slice(2);
assert(phase === "capture" || phase === "verify", "Use capture or verify");
assert(scenarioPath && resultPath, "Provide the isolated QA state and result paths");
const { accounts, resources } = JSON.parse(await readFile(scenarioPath, "utf8"));
const employee = await new Client("recovery.employee").login(accounts.employeeA);
const course = await employee.get(`/employee/courses/${resources.all.id}`);
assert.equal(course.progress_percent, 100, "Completed course progress was not preserved");
const results = rows(await employee.get("/employee/results?page_size=100"));
const attempt = results.find((result) => result.exam_id === resources.linked.id && result.status === "passed");
assert(attempt, "Completed exam was not found");
const response = await fetch(new URL(`/api/v1/employee/media/${resources.asset.id}/content`, base), {
  headers: { Authorization: `Bearer ${employee.token}` },
  signal: AbortSignal.timeout(10000),
});
assert.equal(response.status, 200, "Protected attachment could not be retrieved");
const bytes = Buffer.from(await response.arrayBuffer());
assert(bytes.length > 0, "Restored attachment is empty");
const observed = {
  course: course.id,
  attempt: attempt.id,
  score: attempt.score_percent,
  media_sha256: createHash("sha256").update(bytes).digest("hex"),
};
if (phase === "capture")
  await writeFile(resultPath, JSON.stringify(observed) + "\n", { mode: 0o600, flag: "wx" });
else
  assert.deepEqual(observed, JSON.parse(await readFile(resultPath, "utf8")));
console.log(`${phase}: verified employee login, completed course, passed exam, and protected attachment`);
