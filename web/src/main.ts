import { createApp } from "vue";
import { createRouter, createWebHistory } from "vue-router";
import App from "./App.vue";
import LoginView from "./views/LoginView.vue";
import ChangePasswordView from "./views/ChangePasswordView.vue";
import AcceptInvitationView from "./views/AcceptInvitationView.vue";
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
import PlatformView from "./views/PlatformView.vue";
import OrganizationView from "./views/OrganizationView.vue";
import LearnDashboard from "./views/employee/LearnDashboard.vue";
import LearnCourses from "./views/employee/LearnCourses.vue";
import LearnCourse from "./views/employee/LearnCourse.vue";
import LearnExams from "./views/employee/LearnExams.vue";
import LearnExam from "./views/employee/LearnExam.vue";
import LearnAttempt from "./views/employee/LearnAttempt.vue";
import LearnResults from "./views/employee/LearnResults.vue";
import LearnResult from "./views/employee/LearnResult.vue";
import LearnKnowledge from "./views/employee/LearnKnowledge.vue";
import LearnCollection from "./views/employee/LearnCollection.vue";
import LearnMaterial from "./views/employee/LearnMaterial.vue";
import LearnProfile from "./views/employee/LearnProfile.vue";
import ReviewList from "./views/employee/ReviewList.vue";
import ReviewDetail from "./views/employee/ReviewDetail.vue";
import { captureInvalid, clearFieldError } from "./forms";
import { clearSession, restoreSession, session } from "./api";
import { returnPath } from "./navigation";
import { registerWorker } from "./install";
import "./style.css";
import "./employee/employee.css";

const router = createRouter({
  history: createWebHistory(),
  routes: [
    {
      path: "/login",
      component: LoginView,
      meta: { public: true, standalone: true, title: "Вход" },
    },
    {
      path: "/invite",
      component: AcceptInvitationView,
      meta: { public: true, standalone: true, title: "Приглашение в команду" },
    },
    {
      path: "/change-password",
      component: ChangePasswordView,
      meta: { standalone: true, title: "Смена пароля" },
    },
    { path: "/sessions", redirect: "/settings" },
    { path: "/onboarding", redirect: "/people" },
    {
      path: "/platform",
      component: PlatformView,
      meta: { title: "Организации платформы", platform: true },
    },
    { path: "/", component: DashboardView, meta: { title: "Обзор" } },
    {
      path: "/learn",
      component: LearnDashboard,
      meta: { title: "Моё обучение", employee: true },
    },
    {
      path: "/learn/courses",
      component: LearnCourses,
      meta: { title: "Мои курсы", employee: true },
    },
    {
      path: "/learn/courses/:id",
      component: LearnCourse,
      meta: { title: "Прохождение курса", employee: true },
    },
    {
      path: "/learn/exams",
      component: LearnExams,
      meta: { title: "Мои тесты", employee: true },
    },
    {
      path: "/learn/exams/:id",
      component: LearnExam,
      meta: { title: "Инструктаж теста", employee: true },
    },
    {
      path: "/learn/attempts/:id",
      component: LearnAttempt,
      meta: { title: "Прохождение теста", employee: true },
    },
    {
      path: "/learn/results",
      component: LearnResults,
      meta: { title: "Результаты", employee: true },
    },
    {
      path: "/learn/results/:id",
      component: LearnResult,
      meta: { title: "Результат теста", employee: true },
    },
    {
      path: "/learn/knowledge",
      component: LearnKnowledge,
      meta: { title: "Справочник", employee: true },
    },
    {
      path: "/learn/knowledge/:id",
      component: LearnCollection,
      meta: { title: "Коллекция", employee: true },
    },
    {
      path: "/learn/knowledge/:id/items/:itemId",
      component: LearnMaterial,
      meta: { title: "Материал", employee: true },
    },
    {
      path: "/learn/profile",
      component: LearnProfile,
      meta: { title: "Мой профиль", employee: true },
    },
    {
      path: "/learn/notifications",
      redirect: "/learn",
    },
    {
      path: "/learn/programs",
      component: () => import("./views/employee/LearnPrograms.vue"),
      meta: { title: "Программы обучения", employee: true },
    },
    {
      path: "/reviews",
      component: ReviewList,
      meta: { title: "Проверка ответов" },
    },
    {
      path: "/reviews/:id",
      component: ReviewDetail,
      meta: { title: "Проверка попытки" },
    },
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
      path: "/organization",
      component: OrganizationView,
      meta: { title: "Организация", owner: true },
    },
    { path: "/organizations", redirect: "/organization" },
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
      meta: { shared: true, title: "Настройки" },
    },
    {
      path: "/programs",
      component: () => import("./views/ProgramsView.vue"),
      meta: { title: "Программы обучения" },
    },
    {
      path: "/workforce-analytics",
      redirect: { path: "/analytics", query: { tab: "details" } },
    },
    { path: "/:pathMatch(.*)*", redirect: "/" },
  ],
});

router.beforeEach((to) => {
  if (to.path === "/invite") return;
  if (!session.user) {
    if (to.meta.public) return;
    return {
      path: "/login",
      query: {
        next: to.path === "/change-password" ? returnPath(to.query.next) : to.fullPath,
      },
    };
  }
  if (session.user.must_change_password && !session.user.impersonator) {
    if (to.path === "/change-password") return;
    return { path: "/change-password", query: {
      next: to.path === "/login" ? returnPath(to.query.next) : to.fullPath,
    } };
  }
  if (to.path === "/login" || to.path === "/change-password")
    return returnPath(to.query.next);
  if (to.meta.shared) return;
  if (session.user.role === "employee" && !to.meta.employee) return "/learn";
  if (to.meta.employee && session.user?.role !== "employee")
    return session.user?.role === "super_admin" ? "/platform" : "/";
  if (session.user && session.user?.role === "super_admin" && !to.meta.platform)
    return "/platform";
  if (to.meta.platform && session.user?.role !== "super_admin") return "/";
  if (to.meta.owner && session.user?.role !== "owner") return "/";
});
router.afterEach((to) => {
  document.title = `${String(to.meta.title || "Панель")} · Площадка`;
});
document.addEventListener("invalid", captureInvalid, true);
document.addEventListener("input", clearFieldError, true);
restoreSession()
  .catch((error) => {
    clearSession();
    session.restoreError = (error as Error).message;
  })
  .finally(() => createApp(App).use(router).mount("#app"));
if (import.meta.env.PROD && "serviceWorker" in navigator) {
  window.addEventListener("load", () => {
    registerWorker().catch(() => {
      /* Installation remains optional. */
    });
  });
}
