<script setup lang="ts">
import { computed, nextTick, onMounted, onUnmounted, ref, watch } from "vue";
import { RouterLink, RouterView, useRoute, useRouter } from "vue-router";
import { gsap } from "gsap";
import {
  logout as logoutSession,
  session,
  roleLabel,
  returnToPlatform,
} from "./api";
import { theme, toggleTheme } from "./theme";
import { returnPath } from "./navigation";
import { updateReady } from "./install";
import { confirmEditorSignOut, discardSuspendedEditor } from "./editorDraft";

const route = useRoute();
const router = useRouter();
const menuOpen = ref(false);
const menuPanel = ref<HTMLElement | null>(null);
const menuTrigger = ref<HTMLButtonElement | null>(null);
const online = ref(navigator.onLine);
const standalone = computed(() => route.meta.standalone || !session.user);
const title = computed(() => String(route.meta.title || "Панель"));
const employee = computed(() => session.user?.role === "employee");
const home = computed(() =>
  employee.value ? "/learn" : platform.value ? "/platform" : "/",
);
const employeeItems = [
  { path: "/learn", label: "Главная", icon: "grid" },
  { path: "/learn/courses", label: "Курсы", icon: "book" },
  { path: "/learn/exams", label: "Тесты", icon: "check" },
  { path: "/learn/knowledge", label: "Справочник", icon: "file" },
  { path: "/learn/profile", label: "Профиль", icon: "people" },
];
const platform = computed(() => session.user?.role === "super_admin");
const returnError = ref("");
const settingsItem = { path: "/settings", label: "Настройки", icon: "settings" };
const items = computed(() =>
  platform.value
    ? [{ path: "/platform", label: "Организации", icon: "building" }, settingsItem]
    : employee.value
      ? [
          ...employeeItems.slice(0, 4),
          { path: "/learn/results", label: "Результаты", icon: "chart" },
          { path: "/learn/programs", label: "Программы", icon: "layers" },
          employeeItems[4]!,
          settingsItem,
        ]
      : [
          { path: "/", label: "Обзор", icon: "grid" },
          { path: "/people", label: "Сотрудники", icon: "people" },
          { path: "/subdivisions", label: "Подразделения", icon: "layers" },
          { path: "/courses", label: "Курсы", icon: "book" },
          { path: "/exams", label: "Тесты", icon: "check" },
          { path: "/reviews", label: "Проверка ответов", icon: "review" },
          { path: "/knowledge", label: "Справочник", icon: "file" },
          { path: "/assignments", label: "Назначения", icon: "send" },
          { path: "/analytics", label: "Аналитика", icon: "chart" },
          { path: "/reports", label: "Отчёты", icon: "table" },
          { path: "/programs", label: "Программы", icon: "layers" },
          ...(session.user?.role === "owner"
            ? [
                {
                  path: "/organization",
                  label: "Организация",
                  icon: "building",
                },
              ]
            : []),
          settingsItem,
        ],
);
async function leaveOrganization() {
  returnError.value = "";
  try {
    await returnToPlatform();
    await router.replace("/platform");
  } catch (cause) {
    returnError.value = (cause as Error).message;
  }
}

function isActive(path: string) {
  if (
    employee.value &&
    path === "/learn/exams" &&
    route.path.startsWith("/learn/attempts/")
  )
    return true;
  return (
    route.path === path ||
    (path !== home.value && route.path.startsWith(path + "/"))
  );
}
const iconPaths: Record<string, string> = {
  bell: "M18 8a6 6 0 0 0-12 0c0 7-3 7-3 9h18c0-2-3-2-3-9M10 21h4",
  review: "M9 11l2 2 4-4M5 3h14v18H5zM9 17h6",
  grid: "M3 3h8v8H3zM13 3h8v8h-8zM3 13h8v8H3zM13 13h8v8h-8z",
  people:
    "M16 21v-2a4 4 0 0 0-4-4H6a4 4 0 0 0-4 4v2M9 11a4 4 0 1 0 0-8 4 4 0 0 0 0 8ZM22 21v-2a4 4 0 0 0-3-3.87M16 3.13a4 4 0 0 1 0 7.75",
  layers: "m12 2 9 5-9 5-9-5 9-5ZM3 12l9 5 9-5M3 17l9 5 9-5",
  book: "M4 19.5A2.5 2.5 0 0 1 6.5 17H20M6.5 2H20v20H6.5A2.5 2.5 0 0 1 4 19.5v-15A2.5 2.5 0 0 1 6.5 2Z",
  check:
    "M9 11l3 3L22 4M20 12v7a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V6a2 2 0 0 1 2-2h11",
  file: "M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8zM14 2v6h6M8 13h8M8 17h8",
  image:
    "M3 3h18v18H3zM8.5 10a1.5 1.5 0 1 0 0-3 1.5 1.5 0 0 0 0 3ZM21 15l-5-5L5 21",
  send: "M22 2 11 13M22 2l-7 20-4-9-9-4z",
  chart: "M3 3v18h18M7 16l4-5 3 2 5-7",
  table: "M3 3h18v18H3zM3 9h18M3 15h18M9 3v18",
  building:
    "M4 22V4a2 2 0 0 1 2-2h12a2 2 0 0 1 2 2v18M2 22h20M8 6h2M14 6h2M8 10h2M14 10h2M8 14h2M14 14h2M9 22v-4h6v4",
  settings:
    "M12 15.5a3.5 3.5 0 1 0 0-7 3.5 3.5 0 0 0 0 7ZM19.4 15a1.7 1.7 0 0 0 .34 1.87l.06.06-2.12 2.12-.06-.06A1.7 1.7 0 0 0 15.75 18.7 1.7 1.7 0 0 0 14.7 20.25V21h-3v-.75A1.7 1.7 0 0 0 10.65 18.7a1.7 1.7 0 0 0-1.87.34l-.06.06L6.6 16.98l.06-.06A1.7 1.7 0 0 0 7 15.05 1.7 1.7 0 0 0 5.45 14H4.7v-3h.75A1.7 1.7 0 0 0 7 9.95a1.7 1.7 0 0 0-.34-1.87L6.6 8.02 8.72 5.9l.06.06A1.7 1.7 0 0 0 10.65 6.3 1.7 1.7 0 0 0 11.7 4.75V4h3v.75A1.7 1.7 0 0 0 15.75 6.3a1.7 1.7 0 0 0 1.87-.34l.06-.06 2.12 2.12-.06.06A1.7 1.7 0 0 0 19.4 9.95 1.7 1.7 0 0 0 20.95 11h.75v3h-.75A1.7 1.7 0 0 0 19.4 15Z",
};

function closeMenu() {
  const wasOpen = menuOpen.value;
  menuOpen.value = false;
  if (wasOpen) nextTick(() => menuTrigger.value?.focus());
}
async function logout() {
  if (!confirmEditorSignOut()) return;
  returnError.value = "";
  try {
    await logoutSession();
    discardSuspendedEditor();
    closeMenu();
    await router.replace("/login");
  } catch (cause) {
    returnError.value = (cause as Error).message;
  }
}
function setOnline() {
  online.value = navigator.onLine;
}
function keydown(event: KeyboardEvent) {
  if (event.key === "Escape") closeMenu();
  if (menuOpen.value && event.key === "Tab") {
    const controls = Array.from(
      menuPanel.value?.querySelectorAll<HTMLElement>(
        "a[href],button:not(:disabled)",
      ) || [],
    ).filter((element) => element.getClientRects().length);
    const first = controls[0],
      last = controls.at(-1);
    if (event.shiftKey && document.activeElement === first) {
      last?.focus();
      event.preventDefault();
    } else if (!event.shiftKey && document.activeElement === last) {
      first?.focus();
      event.preventDefault();
    }
  }
}
watch(() => route.fullPath, closeMenu);
watch(
  () => session.user,
  (user, previous) => {
    if (user?.role === "super_admin" && previous?.impersonator && !route.meta.platform)
      router.replace("/platform");
    if (!user)
      setTimeout(() => {
        if (!session.user && !route.meta.public)
          router.replace({
            path: "/login",
            query: {
              next: route.path === "/change-password" ? returnPath(route.query.next) : route.fullPath,
            },
          });
      }, 0);
  },
);
watch(menuOpen, async (open) => {
  if (!open) return;
  await nextTick();
  if (
    menuPanel.value &&
    !matchMedia("(prefers-reduced-motion: reduce)").matches
  ) {
    gsap.fromTo(
      menuPanel.value,
      { xPercent: -8, autoAlpha: 0 },
      { xPercent: 0, autoAlpha: 1, duration: 0.22, ease: "power2.out" },
    );
  }
  menuPanel.value?.querySelector<HTMLElement>("a")?.focus();
});
onMounted(() => {
  window.addEventListener("online", setOnline);
  window.addEventListener("offline", setOnline);
  window.addEventListener("keydown", keydown);
});
onUnmounted(() => {
  window.removeEventListener("online", setOnline);
  window.removeEventListener("offline", setOnline);
  window.removeEventListener("keydown", keydown);
  gsap.killTweensOf(menuPanel.value);
});
</script>

<template>
  <a v-if="!standalone" href="#main" class="learn-skip-link">К содержимому</a>
  <RouterView v-if="standalone && route.meta.standalone" />
  <div v-else-if="standalone" class="loading" role="status">Открываем страницу входа…</div>
  <div v-else class="app-shell" :class="{ 'employee-shell': employee }">
    <aside class="sidebar" aria-label="Основная навигация">
      <RouterLink :to="home" class="brand" aria-label="Площадка, на главную"
        ><span class="brand-mark" aria-hidden="true"><i></i><i></i><i></i></span
        ><span>площадка</span></RouterLink
      >
      <div class="workspace">
        <span class="workspace-label">Рабочее пространство</span
        ><strong>{{
          platform
            ? "Панель платформы"
            : session.user?.organization_name || "Моя организация"
        }}</strong
        ><small>{{ roleLabel(String(session.user?.role || "")) }}</small>
      </div>
      <nav class="nav-list">
        <RouterLink
          v-for="item in items"
          :key="item.path"
          :to="item.path"
          class="nav-item"
          :class="{ active: isActive(item.path) }"
          :aria-current="isActive(item.path) ? 'page' : undefined"
          ><svg
            viewBox="0 0 24 24"
            fill="none"
            stroke="currentColor"
            stroke-width="1.7"
            stroke-linecap="round"
            stroke-linejoin="round"
            aria-hidden="true"
          >
            <path :d="iconPaths[item.icon]" /></svg
          ><span>{{ item.label }}</span></RouterLink
        >
      </nav>
      <div class="sidebar-foot">
        <button class="text-button" type="button" @click="toggleTheme">
          {{ theme === "light" ? "Тёмная тема" : "Светлая тема" }}</button
        ><button class="text-button" type="button" @click="logout">
          Выйти
        </button>
      </div>
    </aside>
    <div class="main-column" :inert="menuOpen">
      <header class="topbar">
        <button
          ref="menuTrigger"
          class="mobile-menu icon-button"
          type="button"
          aria-label="Открыть меню"
          @click="menuOpen = true"
        >
          <span class="hamburger"></span></button
        ><span class="topbar-title">{{ title }}</span
        ><span class="topbar-spacer"></span
        ><span v-if="!online" class="offline-label">Нет сети</span
        ><button
          class="theme-button"
          type="button"
          :aria-label="
            theme === 'light' ? 'Включить тёмную тему' : 'Включить светлую тему'
          "
          @click="toggleTheme"
        >
          {{ theme === "light" ? "◐" : "◑" }}</button
        ><span
          class="account-initial"
          :title="`${session.user?.first_name || ''} ${session.user?.last_name || ''}`"
          >{{ String(session.user?.first_name || "А").slice(0, 1) }}</span
        >
      </header>
      <main class="sheet" id="main">
        <div class="page">
          <div v-if="updateReady" class="notice-box" role="status">
            Обновление готово. Завершите работу и закройте все открытые вкладки Площадки, чтобы применить его.
          </div>
          <div
            v-if="session.platform"
            class="impersonation-banner"
            role="status"
          >
            <span
              >Вы вошли как руководитель · {{ session.user?.organization_name
              }}<small
                >Действия выполняются в выбранной организации.</small
              ></span
            ><button
              class="button small"
              type="button"
              @click="leaveOrganization"
            >
              Вернуться в платформу
            </button>
          </div>
          <div v-if="returnError" class="error-box" role="alert">
            {{ returnError }}
          </div>
          <RouterView :key="route.path" />
        </div>
      </main>
    </div>
    <nav
      v-if="employee"
      class="learn-mobile-nav"
      :inert="menuOpen"
      aria-label="Навигация обучения"
    >
      <RouterLink
        v-for="item in employeeItems"
        :key="item.path"
        :to="item.path"
        :class="{ active: isActive(item.path) }"
        :aria-current="isActive(item.path) ? 'page' : undefined"
        ><svg
          viewBox="0 0 24 24"
          fill="none"
          stroke="currentColor"
          stroke-width="1.7"
          stroke-linecap="round"
          stroke-linejoin="round"
          aria-hidden="true"
        >
          <path :d="iconPaths[item.icon]" /></svg
        ><span>{{ item.label }}</span></RouterLink
      >
    </nav>
    <div
      v-if="menuOpen"
      class="mobile-overlay"
      role="dialog"
      aria-modal="true"
      aria-label="Мобильная навигация"
      @click.self="closeMenu"
    >
      <nav
        ref="menuPanel"
        class="mobile-panel"
        aria-label="Мобильная навигация"
      >
        <div class="mobile-panel-head">
          <span class="brand"
            ><span class="brand-mark" aria-hidden="true"
              ><i></i><i></i><i></i></span
            ><span>площадка</span></span
          ><button
            class="icon-button"
            type="button"
            aria-label="Закрыть меню"
            @click="closeMenu"
          >
            ×
          </button>
        </div>
        <div class="workspace">
          <span class="workspace-label">Рабочее пространство</span
          ><strong>{{
            platform
              ? "Панель платформы"
              : session.user?.organization_name || "Моя организация"
          }}</strong>
        </div>
        <RouterLink
          v-for="item in items"
          :key="item.path"
          :to="item.path"
          class="nav-item"
          @click="closeMenu"
          ><svg
            viewBox="0 0 24 24"
            fill="none"
            stroke="currentColor"
            stroke-width="1.7"
            stroke-linecap="round"
            stroke-linejoin="round"
            aria-hidden="true"
          >
            <path :d="iconPaths[item.icon]" /></svg
          >{{ item.label }}</RouterLink
        >
        <div class="mobile-panel-foot">
          <button class="text-button" type="button" @click="toggleTheme">
            {{ theme === "light" ? "Тёмная тема" : "Светлая тема" }}</button
          ><button class="text-button" type="button" @click="logout">
            Выйти
          </button>
        </div>
      </nav>
    </div>
  </div>
</template>
