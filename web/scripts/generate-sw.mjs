import { readdir, readFile, writeFile } from "node:fs/promises";
import { createHash } from "node:crypto";
import { join, relative, sep } from "node:path";
import { fileURLToPath } from "node:url";

const root = fileURLToPath(new URL("../dist/", import.meta.url));
async function files(dir) {
  const entries = await readdir(dir, { withFileTypes: true });
  const nested = await Promise.all(
    entries.map((entry) =>
      entry.isDirectory()
        ? files(join(dir, entry.name))
        : [join(dir, entry.name)],
    ),
  );
  return nested.flat();
}
const all = (await files(root)).filter(
  (file) => !file.endsWith(".map") && !file.endsWith("/sw.js"),
);
const paths = all
  .map((file) => "/" + relative(root, file).split(sep).join("/"))
  .sort();
const digest = createHash("sha256");
for (const file of all.sort()) {
  digest.update(relative(root, file)).update("\0");
  digest.update(createHash("sha256").update(await readFile(file)).digest());
}
const cacheName = `ploshchadka-static-${digest.digest("hex").slice(0, 12)}`;
const source = `// Generated from the production build. API and user data are never cached.\nconst CACHE = ${JSON.stringify(cacheName)};\nconst ASSETS = ${JSON.stringify(paths)};\nself.addEventListener('install', event => { event.waitUntil(caches.open(CACHE).then(cache => cache.addAll(ASSETS.map(path => new Request(path, { cache: 'reload' }))))); });\nself.addEventListener('activate', event => { event.waitUntil(caches.keys().then(keys => Promise.all(keys.filter(key => key.startsWith('ploshchadka-static-') && key !== CACHE).map(key => caches.delete(key)))).then(() => self.clients.claim())); });\nself.addEventListener('fetch', event => {\n  const request = event.request;\n  if (request.method !== 'GET') return;\n  const url = new URL(request.url);\n  if (url.origin !== self.location.origin || url.pathname.startsWith('/api/')) return;\n  if (request.mode === 'navigate') {\n    event.respondWith(fetch(request).catch(() => caches.open(CACHE).then(cache => cache.match('/index.html', { ignoreVary: true }))));\n    return;\n  }\n  if (!ASSETS.includes(url.pathname)) return;\n  event.respondWith(caches.open(CACHE).then(cache => cache.match(url.pathname, { ignoreVary: true })).then(cached => cached || fetch(request)));\n});\n`;
await writeFile(join(root, "sw.js"), source);
console.log(
  `PWA service worker: ${paths.length} static assets, cache ${cacheName}`,
);
