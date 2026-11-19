import { request, query, type Row } from "../api";
export type Page<T = Row> = {
  items: T[];
  total: number;
  page: number;
  page_size: number;
};
export function date(value?: string | null, withTime = false) {
  if (!value) return "Не указан";
  const parsed = new Date(value);
  if (!Number.isFinite(parsed.getTime())) return "Не указан";
  return new Intl.DateTimeFormat("ru-RU", {
    day: "numeric",
    month: "short",
    year: "numeric",
    ...(withTime ? { hour: "2-digit", minute: "2-digit" } : {}),
  }).format(parsed);
}
export function status(value?: string) {
  return (
    (
      {
        not_started: "Не начат",
        assigned: "Назначено",
        in_progress: "В процессе",
        completed: "Завершён",
        overdue: "Просрочено",
        available: "Доступен",
        passed: "Пройден",
        failed: "Не пройден",
        pending_review: "На проверке",
        expired: "Время истекло",
        cancelled: "Отменено",
      } as Record<string, string>
    )[value || ""] || "Не начат"
  );
}
export function statusClass(value?: string) {
  return ["completed", "passed"].includes(value || "")
    ? "positive"
    : ["failed", "expired", "overdue", "cancelled"].includes(value || "")
      ? "negative"
      : value === "pending_review" || value === "in_progress"
        ? "warning"
        : "";
}
export function category(value?: string) {
  return (
    (
      {
        mandatory: "Обязательный",
        urgent: "Срочный",
        additional: "Дополнительный",
      } as Record<string, string>
    )[value || ""] || "Обучение"
  );
}
export function percent(value: unknown) {
  const number = Number(value);
  return Number.isFinite(number)
    ? Math.max(0, Math.min(100, Math.round(number)))
    : 0;
}
export function overdue(value?: string | null) {
  return Boolean(value) && new Date(value!).getTime() < Date.now();
}
export function dueLabel(value?: string | null) {
  return value ? `До ${date(value)}` : "Без срока";
}
export async function getPage(
  path: string,
  page = 1,
  params: Record<string, string | number | null | undefined> = {},
) {
  return request<Page>(`${path}${query({ ...params, page, page_size: 24 })}`);
}
export function attemptResultPath(value: Row) {
  return `/learn/results/${value.id || value.attempt_id}`;
}
export function notificationPath(item: Row) {
  if (item.content_type === "attempt")
    return item.resource_id
      ? `/learn/results/${item.resource_id}`
      : "/learn/results";
  if (item.content_type === "exam")
    return item.resource_id
      ? `/learn/exams/${item.resource_id}`
      : "/learn/exams";
  return item.resource_id
    ? `/learn/courses/${item.resource_id}`
    : "/learn/courses";
}
