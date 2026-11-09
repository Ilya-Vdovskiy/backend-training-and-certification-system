import { reactive } from "vue";

export type Row = Record<string, any>;
export type List<T = Row> = {
  items: T[];
  total?: number;
  limit?: number;
  offset?: number;
};
export class ApiError extends Error {
  constructor(
    public status: number,
    message: string,
  ) {
    super(message);
  }
}

export const session = reactive<{ token: string; user: Row | null }>({
  token: "",
  user: null,
});
export function clearSession() {
  session.token = "";
  session.user = null;
}

const statusMessage: Record<number, string> = {
  400: "Проверьте заполненные поля.",
  401: "Сеанс завершён. Войдите снова.",
  403: "Недостаточно прав для этого действия.",
  404: "Запись не найдена.",
  409: "Данные изменились или операция конфликтует с текущим состоянием. Обновите страницу.",
  422: "Не удалось выполнить операцию с указанными параметрами.",
  429: "Слишком много попыток. Повторите позже.",
};

export async function request<T = Row>(
  path: string,
  options: { method?: string; body?: unknown; signal?: AbortSignal } = {},
): Promise<T> {
  const controller = new AbortController();
  const timeout = setTimeout(() => controller.abort(), 20000);
  if (options.signal)
    options.signal.addEventListener("abort", () => controller.abort(), {
      once: true,
    });
  try {
    const response = await fetch(`/api/v1${path}`, {
      method: options.method || "GET",
      headers: {
        ...(options.body !== undefined
          ? { "Content-Type": "application/json" }
          : {}),
        ...(session.token ? { Authorization: `Bearer ${session.token}` } : {}),
      },
      body:
        options.body === undefined ? undefined : JSON.stringify(options.body),
      credentials: "omit",
      cache: "no-store",
      signal: controller.signal,
    });
    if (response.status === 401 && path !== "/auth/login") clearSession();
    if (!response.ok)
      throw new ApiError(
        response.status,
        path === "/auth/login" && response.status === 401
          ? "Неверный логин или пароль."
          : statusMessage[response.status] || "Сервис временно недоступен.",
      );
    if (response.status === 204) return undefined as T;
    return (await response.json()) as T;
  } catch (error) {
    if (error instanceof ApiError) throw error;
    if ((error as Error).name === "AbortError")
      throw new Error("Превышено время ожидания ответа.");
    throw new Error("Нет связи с сервером. Проверьте подключение.");
  } finally {
    clearTimeout(timeout);
  }
}

export function query(
  params: Record<string, string | number | undefined | null>,
) {
  const search = new URLSearchParams();
  for (const [key, value] of Object.entries(params))
    if (value !== "" && value !== undefined && value !== null)
      search.set(key, String(value));
  const value = search.toString();
  return value ? `?${value}` : "";
}

export async function login(login: string, password: string) {
  const result = await request<{ access_token: string }>("/auth/login", {
    method: "POST",
    body: { login, password },
  });
  session.token = result.access_token;
  try {
    const user = await request("/auth/me");
    if (!["manager", "admin", "super_admin"].includes(String(user.role)))
      throw new ApiError(403, "Доступ к админ-панели запрещён.");
    session.user = user;
  } catch (error) {
    clearSession();
    throw error;
  }
}

export function rows<T = Row>(data: T[] | List<T>): T[] {
  return Array.isArray(data) ? data : data.items || [];
}

export async function allRows<T = Row>(
  path: string,
  pageSize = 100,
): Promise<T[]> {
  const result: T[] = [];
  for (let offset = 0; offset < 10000; offset += pageSize) {
    const separator = path.includes("?") ? "&" : "?";
    const batch = rows(
      await request<T[] | List<T>>(
        `${path}${separator}limit=${pageSize}&offset=${offset}`,
      ),
    );
    result.push(...batch);
    if (batch.length < pageSize) return result;
  }
  throw new Error(
    "Список слишком велик для выбора. Уточните фильтр или обратитесь к администратору.",
  );
}

export async function downloadReport(params: Record<string, string>) {
  const response = await fetch(
    `/api/v1/admin/reports/export.csv${query(params)}`,
    {
      headers: { Authorization: `Bearer ${session.token}` },
      credentials: "omit",
      cache: "no-store",
    },
  );
  if (response.status === 401) clearSession();
  if (!response.ok)
    throw new ApiError(
      response.status,
      statusMessage[response.status] || "Не удалось выгрузить отчёт.",
    );
  const blob = await response.blob();
  const url = URL.createObjectURL(blob);
  const link = document.createElement("a");
  link.href = url;
  link.download = `report-${new Date().toISOString().slice(0, 10)}.csv`;
  link.click();
  setTimeout(() => URL.revokeObjectURL(url), 1000);
}
