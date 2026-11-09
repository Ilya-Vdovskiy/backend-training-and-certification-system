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

export const session = reactive<{
  token: string;
  user: Row | null;
  platform: { token: string; user: Row } | null;
}>({
  token: "",
  user: null,
  platform: null,
});
export function clearSession() {
  session.token = "";
  session.user = null;
  session.platform = null;
}

const statusMessage: Record<number, string> = {
  400: "Проверьте заполненные поля.",
  401: "Сеанс завершён. Войдите снова.",
  403: "Недостаточно прав для этого действия.",
  404: "Запись не найдена.",
  409: "Данные изменились или операция конфликтует с текущим состоянием. Обновите страницу.",
  415: "Формат файла не поддерживается. Выберите изображение, видео, PDF или документ Office.",
  422: "Не удалось выполнить операцию с указанными параметрами.",
  429: "Слишком много попыток. Повторите позже.",
};

export async function request<T = Row>(
  path: string,
  options: { method?: string; body?: unknown; signal?: AbortSignal } = {},
): Promise<T> {
  const requestToken = session.token;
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
        ...(requestToken ? { Authorization: `Bearer ${requestToken}` } : {}),
      },
      body:
        options.body === undefined ? undefined : JSON.stringify(options.body),
      credentials: "omit",
      cache: "no-store",
      signal: controller.signal,
    });
    if (
      response.status === 401 &&
      path !== "/auth/login" &&
      session.token === requestToken
    )
      clearSession();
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
    if (!["owner", "admin", "super_admin"].includes(String(user.role)))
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
  const requestToken = session.token;
  const response = await fetch(
    `/api/v1/admin/reports/export.csv${query(params)}`,
    {
      headers: { Authorization: `Bearer ${requestToken}` },
      credentials: "omit",
      cache: "no-store",
    },
  );
  if (response.status === 401 && session.token === requestToken) clearSession();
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

export const roleLabel = (value: string) =>
  ({
    super_admin: "Суперадминистратор",
    owner: "Руководитель",
    admin: "Администратор",
    employee: "Сотрудник",
  })[value] || value;
export async function enterOrganization(id: string) {
  if (session.user?.role !== "super_admin" || session.platform)
    throw new Error("Вход доступен из панели платформы.");
  const original = { token: session.token, user: session.user };
  const result = await request<{ access_token: string }>(
    `/platform/organizations/${id}/impersonate`,
    { method: "POST" },
  );
  session.token = result.access_token;
  try {
    const user = await request("/auth/me");
    if (user.role !== "owner")
      throw new Error("Не удалось открыть профиль руководителя.");
    session.user = user;
    session.platform = original;
  } catch (error) {
    session.token = original.token;
    session.user = original.user;
    throw error;
  }
}
export async function returnToPlatform() {
  const original = session.platform;
  if (!original) return;
  session.token = original.token;
  try {
    const user = await request("/auth/me");
    if (user.role !== "super_admin")
      throw new Error("Сеанс платформы завершён.");
    session.user = user;
    session.platform = null;
  } catch (error) {
    clearSession();
    throw error;
  }
}
export async function uploadFile(
  file: File,
  title: string,
  kind: string,
  subdivisionIds: string[] = [],
): Promise<Row> {
  const form = new FormData();
  form.append("file", file);
  form.append("title", title);
  form.append("kind", kind);
  form.append("subdivision_ids", JSON.stringify(subdivisionIds));
  const requestToken = session.token;
  const controller = new AbortController();
  const timeout = setTimeout(() => controller.abort(), 300000);
  try {
    const response = await fetch("/api/v1/admin/media/upload", {
      method: "POST",
      headers: { Authorization: `Bearer ${requestToken}` },
      body: form,
      credentials: "omit",
      cache: "no-store",
      signal: controller.signal,
    });
    if (response.status === 401 && session.token === requestToken)
      clearSession();
    if (!response.ok)
      throw new ApiError(
        response.status,
        response.status === 413
          ? "Файл слишком большой. Выберите файл до 25 МБ."
          : statusMessage[response.status] || "Не удалось загрузить файл.",
      );
    return await response.json();
  } catch (error) {
    if (error instanceof ApiError) throw error;
    throw new Error(
      (error as Error).name === "AbortError"
        ? "Загрузка заняла слишком много времени. Повторите попытку."
        : "Не удалось загрузить файл. Проверьте подключение.",
    );
  } finally {
    clearTimeout(timeout);
  }
}
async function protectedResponse(
  value: string,
  assetId?: string,
): Promise<Response> {
  const requestToken = session.token;
  const path = assetId ? `/api/v1/admin/media/${assetId}/content` : value;
  const url = new URL(path, location.origin);
  if (
    url.origin !== location.origin ||
    !/^\/api\/v1\/admin\/media\/[^/]+\/content$/.test(url.pathname)
  )
    throw new Error("Для просмотра загрузите файл с устройства.");
  const response = await fetch(url, {
    headers: { Authorization: `Bearer ${requestToken}` },
    credentials: "omit",
    cache: "no-store",
  });
  if (response.status === 401 && session.token === requestToken) clearSession();
  if (!response.ok) throw new Error("Не удалось открыть файл.");
  return response;
}

export async function protectedFile(
  value: string,
  assetId?: string,
): Promise<Blob> {
  return (await protectedResponse(value, assetId)).blob();
}

export async function downloadProtectedFile(
  value: string,
  assetId?: string,
  fallback = "file",
) {
  const response = await protectedResponse(value, assetId);
  const disposition = response.headers.get("Content-Disposition") || "";
  const encoded = /filename\*=UTF-8''([^;]+)/i.exec(disposition)?.[1];
  let filename =
    /filename="([^"]+)"/i.exec(disposition)?.[1] ||
    /filename=([^;]+)/i.exec(disposition)?.[1] ||
    fallback;
  if (encoded) {
    try {
      filename = decodeURIComponent(encoded);
    } catch {}
  }
  const url = URL.createObjectURL(await response.blob());
  const anchor = document.createElement("a");
  anchor.href = url;
  anchor.download = filename.replace(/[\\/\u0000-\u001f]/g, "_");
  anchor.click();
  setTimeout(() => URL.revokeObjectURL(url), 1000);
}

export function canEditResource(
  subdivisionIds: string[] | null | undefined,
): boolean {
  if (session.user?.role === "owner") return true;
  if (session.user?.role !== "admin" || !subdivisionIds?.length) return false;
  const managed: string[] = session.user.subdivision_ids || [];
  return subdivisionIds.every((id) => managed.includes(id));
}
