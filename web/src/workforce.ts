import { date } from "./employee/helpers";
export const workforceLabel = (value: string) =>
  (
    ({
      active: "В работе",
      completed: "Завершено",
      paused: "Приостановлено",
      queued: "Запланировано",
      assigned: "Назначено",
      blocked: "Требуется действие",
    }) as Record<string, string>
  )[value] || value;
export const workforceDate = (value?: string | null) =>
  value ? date(value, true) : "—";
