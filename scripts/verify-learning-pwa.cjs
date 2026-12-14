/* Production PWA checks against the disposable API fixtures. No responses mocked.
 * PLAYWRIGHT_MODULE=playwright/test CHROME_PATH=/path/to/chrome
 * QA_ALLOW_WRITES=isolated node scripts/verify-learning-pwa.cjs
 */
const assert = require("node:assert/strict");
const fs = require("node:fs/promises");
const os = require("node:os");
const path = require("node:path");
const { chromium, expect } = require(
  process.env.PLAYWRIGHT_MODULE || "playwright/test",
);

const base = new URL(process.env.QA_PWA_BASE || "http://127.0.0.1:15185");
if (
  process.env.QA_ALLOW_WRITES !== "isolated" ||
  !["127.0.0.1", "localhost", "[::1]"].includes(base.hostname)
)
  throw new Error(
    "Use QA_ALLOW_WRITES=isolated and a disposable local production preview.",
  );
const out = process.env.QA_PWA_OUT || "out/qa-learning/pwa";
let context, profile;
const report = { success: false, runtime_errors: [] };

async function main() {
  await fs.mkdir(out, { recursive: true });
  const state = JSON.parse(
    await fs.readFile(
      process.env.QA_PWA_STATE || "out/qa-learning/state.json",
      "utf8",
    ),
  );
  profile = await fs.mkdtemp(path.join(os.tmpdir(), "training-pwa-check-"));
  // Chromium correctly rejects installability in an incognito context.
  context = await chromium.launchPersistentContext(profile, {
    ...(process.env.CHROME_PATH
      ? { executablePath: process.env.CHROME_PATH }
      : {}),
    headless: true,
    args: ["--no-sandbox", "--disable-dev-shm-usage"],
    viewport: { width: 390, height: 844 },
  });
  const page = await context.newPage();
  page.on("pageerror", (error) => report.runtime_errors.push(error.message));
  await page.goto(new URL("/login", base).href);
  await page.locator("#login").fill(state.accounts.employeeA.login);
  await page.locator("#password").fill(state.accounts.employeeA.password);
  await page.getByRole("button", { name: "Войти", exact: true }).click();
  await page.waitForURL(new URL("/learn", base).href);
  await expect(
    page.getByRole("heading", { name: "Моё обучение", exact: true }),
  ).toBeVisible();
  await page.evaluate(() => navigator.serviceWorker.ready);
  await page.reload();
  await expect(
    page.getByRole("heading", { name: "Моё обучение", exact: true }),
  ).toBeVisible();
  await page.waitForFunction(() => navigator.serviceWorker.controller !== null);
  const cdp = await context.newCDPSession(page);
  const manifest = await cdp.send("Page.getAppManifest");
  assert.deepEqual(manifest.errors, []);
  const data = JSON.parse(manifest.data);
  assert.equal(data.display, "standalone");
  assert.equal(data.scope, "/");
  assert.ok(data.icons.some((icon) => icon.sizes === "192x192"));
  assert.ok(data.icons.some((icon) => icon.sizes === "512x512"));
  const install = await cdp.send("Page.getInstallabilityErrors");
  assert.deepEqual(install.installabilityErrors, []);
  const cache = await page.evaluate(async () =>
    Object.fromEntries(
      await Promise.all(
        (await caches.keys()).map(async (name) => [
          name,
          (await (await caches.open(name)).keys()).map(
            (request) => new URL(request.url).pathname,
          ),
        ]),
      ),
    ),
  );
  assert.ok(
    Object.keys(cache).some((name) => name.startsWith("ploshchadka-static-")),
  );
  assert.ok(
    Object.values(cache)
      .flat()
      .every((url) => !url.startsWith("/api/")),
  );
  const cookie = (await context.cookies()).find(
    (value) => value.name === (base.protocol === "https:" ? "__Host-lms_session" : "lms_session"),
  );
  assert.ok(cookie.httpOnly && cookie.sameSite === "Lax");
  if (base.protocol === "https:") assert.ok(cookie.secure);
  assert.ok(
    !(await page.evaluate(() => document.cookie)).includes("lms_session"),
  );
  await page.screenshot({
    path: path.join(out, "production-phone.png"),
    fullPage: true,
  });
  await context.setOffline(true);
  await page.reload({ waitUntil: "domcontentloaded" });
  await expect(page.locator("#login")).toBeVisible({ timeout: 25000 });
  await expect(
    page.getByRole("button", { name: "Повторить восстановление сеанса" }),
  ).toBeVisible();
  assert.equal(
    await page.evaluate(async () => {
      try {
        return (await fetch("/api/v1/employee/courses")).ok;
      } catch {
        return false;
      }
    }),
    false,
  );
  assert.ok(
    await page.evaluate(async () =>
      Boolean(await caches.match("/index.html", { ignoreVary: true })),
    ),
  );
  await page.screenshot({
    path: path.join(out, "offline-phone.png"),
    fullPage: true,
  });
  await context.setOffline(false);
  await page
    .getByRole("button", { name: "Повторить восстановление сеанса" })
    .click();
  await page.waitForURL(new URL("/learn", base).href);
  await expect(
    page.getByRole("heading", { name: "Моё обучение", exact: true }),
  ).toBeVisible();
  assert.deepEqual(report.runtime_errors, []);
  Object.assign(report, {
    success: true,
    manifest: {
      name: data.name,
      display: data.display,
      icons: data.icons.length,
    },
    installability_errors: install.installabilityErrors,
    static_cache: cache,
    api_cached: false,
    http_only_session: true,
    offline_shell: true,
    offline_private_data: false,
    reconnected_session: true,
  });
  console.log(
    "PASS production PWA: installability, static cache, HttpOnly reload, offline shell, protected data and reconnect",
  );
}

main()
  .catch((error) => {
    report.error = error.message;
    console.error(error.stack);
    process.exitCode = 1;
  })
  .finally(async () => {
    if (context) await context.close();
    if (profile) await fs.rm(profile, { recursive: true, force: true });
    await fs.mkdir(out, { recursive: true });
    await fs.writeFile(
      path.join(out, "report.json"),
      JSON.stringify(report, null, 2),
      { mode: 0o600 },
    );
  });
