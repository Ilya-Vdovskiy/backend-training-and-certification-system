import { allRows, type Row } from "./api";
export const workforceLabel = (value: string) =>
  (
    ({
      active: "В работе",
      completed: "Завершено",
      paused: "Приостановлено",
      queued: "Запланировано",
      assigned: "Назначено",
      blocked: "Требуется действие",
      missing: "Нет подтверждения",
      in_progress: "В процессе",
      pending_practice: "Ожидает практику",
      ready: "Готов к работе",
      expired: "Срок истёк",
      passed: "Зачтено",
      failed: "Не зачтено",
    }) as Record<string, string>
  )[value] || value;
export const workforceDate = (value?: string | null) =>
  value
    ? new Intl.DateTimeFormat("ru-RU", {
        day: "numeric",
        month: "short",
        year: "numeric",
      }).format(new Date(value))
    : "—";
export const personName = (value: Row) =>
  value.name || `${value.last_name || ""} ${value.first_name || ""}`.trim();
export async function workforceOptions() {
  const [positions, subdivisions, courses, exams, templates, users] =
    await Promise.all([
      allRows("/admin/positions"),
      allRows("/admin/subdivisions"),
      allRows("/admin/courses"),
      allRows("/admin/exams"),
      allRows("/admin/practice-templates"),
      allRows("/admin/users"),
    ]);
  return {
    positions,
    subdivisions,
    courses: courses.filter((x) => x.status === "published"),
    exams: exams.filter((x) => x.is_active),
    templates: templates.filter((x) => x.is_active),
    users,
  };
}
