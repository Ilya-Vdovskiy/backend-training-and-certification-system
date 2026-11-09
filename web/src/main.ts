import { createApp } from "vue";
import { createRouter, createWebHistory } from "vue-router";
import App from "./App.vue";
import LoginView from "./views/LoginView.vue";
import DashboardView from "./views/DashboardView.vue";
import RecordView from "./views/RecordView.vue";
import CoursesView from "./views/CoursesView.vue";
import CourseEditor from "./views/CourseEditor.vue";
import ExamsView from "./views/ExamsView.vue";
import ExamEditor from "./views/ExamEditor.vue";
import KnowledgeView from "./views/KnowledgeView.vue";
import CollectionEditor from "./views/CollectionEditor.vue";
import AssignmentsView from "./views/AssignmentsView.vue";
import AnalyticsView from "./views/AnalyticsView.vue";
import ReportsView from "./views/ReportsView.vue";
import SettingsView from "./views/SettingsView.vue";
import ProgressView from "./views/ProgressView.vue";
import { session } from "./api";
import "./install";
import "./style.css";

const router = createRouter({
  history: createWebHistory(),
  routes: [
    {
      path: "/login",
      component: LoginView,
      meta: { public: true, title: "Вход" },
    },
    { path: "/", component: DashboardView, meta: { title: "Обзор" } },
    {
      path: "/people",
      component: RecordView,
      props: { kind: "users" },
      meta: { title: "Сотрудники" },
    },
    {
      path: "/people/:id/progress",
      component: ProgressView,
      meta: { title: "Прогресс сотрудника" },
    },
    {
      path: "/subdivisions",
      component: RecordView,
      props: { kind: "subdivisions" },
      meta: { title: "Подразделения" },
    },
    {
      path: "/organizations",
      component: RecordView,
      props: { kind: "organizations" },
      meta: { title: "Организации" },
    },
    {
      path: "/media",
      component: RecordView,
      props: { kind: "media" },
      meta: { title: "Медиа" },
    },
    { path: "/courses", component: CoursesView, meta: { title: "Курсы" } },
    {
      path: "/courses/new",
      component: CourseEditor,
      meta: { title: "Новый курс" },
    },
    {
      path: "/courses/:id",
      component: CourseEditor,
      meta: { title: "Редактор курса" },
    },
    { path: "/exams", component: ExamsView, meta: { title: "Тесты" } },
    {
      path: "/exams/new",
      component: ExamEditor,
      meta: { title: "Новый тест" },
    },
    {
      path: "/exams/:id",
      component: ExamEditor,
      meta: { title: "Редактор теста" },
    },
    {
      path: "/knowledge",
      component: KnowledgeView,
      meta: { title: "Справочник" },
    },
    {
      path: "/knowledge/new",
      component: CollectionEditor,
      meta: { title: "Новая коллекция" },
    },
    {
      path: "/knowledge/:id",
      component: CollectionEditor,
      meta: { title: "Коллекция" },
    },
    {
      path: "/assignments",
      component: AssignmentsView,
      meta: { title: "Назначения" },
    },
    {
      path: "/analytics",
      component: AnalyticsView,
      meta: { title: "Аналитика" },
    },
    { path: "/reports", component: ReportsView, meta: { title: "Отчёты" } },
    {
      path: "/settings",
      component: SettingsView,
      meta: { title: "Настройки" },
    },
    { path: "/:pathMatch(.*)*", redirect: "/" },
  ],
});

router.beforeEach((to) => {
  if (!to.meta.public && !session.token)
    return { path: "/login", query: { next: to.fullPath } };
  if (to.path === "/login" && session.token) return "/";
});
router.afterEach((to) => {
  document.title = `${String(to.meta.title || "Панель")} · Площадка`;
});
createApp(App).use(router).mount("#app");
if (import.meta.env.PROD && "serviceWorker" in navigator) {
  window.addEventListener("load", () => {
    navigator.serviceWorker.register("/sw.js").catch(() => {
      /* Installation remains optional. */
    });
  });
}
