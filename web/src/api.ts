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
  revision: number;
  user: Row | null;
  platform: { user: Row } | null;
  restoreError: string;
}>({
  revision: 0,
  user: null,
  platform: null,
  restoreError: "",
});
export function clearSession() {
  session.revision++;
  session.user = null;
  session.platform = null;
}

function setSessionUser(user: Row) {
  session.revision++;
  session.user = user;
  session.platform = user.impersonator ? { user: user.impersonator } : null;
  session.restoreError = "";
}

const csrfHeader = { "X-CSRF-Guard": "1" };
let sessionCheck: { revision: number; pending: Promise<void> } | undefined;

async function checkSessionAfterUnauthorized(revision: number) {
  if (!session.user || session.revision !== revision) return;
  if (sessionCheck?.revision === revision) return sessionCheck.pending;

  const pending = (async () => {
    const controller = new AbortController();
    const timeout = setTimeout(() => controller.abort(), 5000);
    const options = {
      credentials: "same-origin",
      cache: "no-store",
      signal: controller.signal,
    } as const;
    try {
      let response = await fetch("/api/v1/auth/me", options);
      if (session.revision !== revision) return;
      if (response.status === 401 && session.platform) {
        const restored = await fetch("/api/v1/auth/return", {
          ...options,
          method: "POST",
          headers: csrfHeader,
        });
        if (session.revision !== revision) return;
        if (restored.ok) {
          response = await fetch("/api/v1/auth/me", options);
        } else if (restored.status !== 401 && restored.status !== 403) {
          return;
        }
      }
      if (session.revision !== revision) return;
      if (response.status === 401) {
        clearSession();
      } else if (response.ok) {
        const user = await response.json();
        if (session.revision === revision && user.session_id !== session.user?.session_id)
          setSessionUser(user);
      }
    } catch {
      // A connection failure does not invalidate the browser's cookie.
    } finally {
      clearTimeout(timeout);
      if (sessionCheck?.revision === revision) sessionCheck = undefined;
    }
  })();
  sessionCheck = { revision, pending };
  await pending;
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
  const requestRevision = session.revision;
  const controller = new AbortController();
  const timeout = setTimeout(() => controller.abort(), 20000);
  if (options.signal)
    options.signal.addEventListener("abort", () => controller.abort(), {
      once: true,
    });
  try {
    const method = options.method || "GET";
    const response = await fetch(`/api/v1${path}`, {
      method,
      headers: {
        ...(options.body !== undefined
          ? { "Content-Type": "application/json" }
          : {}),
        ...(method !== "GET" && method !== "HEAD" ? csrfHeader : {}),
      },
      body:
        options.body === undefined ? undefined : JSON.stringify(options.body),
      credentials: "same-origin",
      cache: "no-store",
      signal: controller.signal,
    });
    if (
      response.status === 401 &&
      path !== "/auth/login" &&
      path !== "/auth/return" &&
      path !== "/auth/change-password" &&
      path !== "/auth/change-login"
    ) {
      if (path === "/auth/me" && session.revision === requestRevision) {
        clearSession();
      } else {
        await checkSessionAfterUnauthorized(requestRevision);
      }
    }
    if (!response.ok) {
      let message = statusMessage[response.status] || "Сервис временно недоступен.";
      if (response.status === 401) {
        if (path === "/auth/login") message = "Неверный логин или пароль.";
        else if (session.user) message = "Не удалось выполнить запрос. Повторите действие.";
      }
      throw new ApiError(response.status, message);
    }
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
  await request("/auth/login", {
    method: "POST",
    body: { login, password },
  });
  session.revision++;
  try {
    const user = await request("/auth/me");
    if (
      !["owner", "admin", "super_admin", "employee"].includes(String(user.role))
    )
      throw new ApiError(403, "Доступ к приложению запрещён.");
    setSessionUser(user);
  } catch (error) {
    clearSession();
    throw error;
  }
}

export async function restoreSession() {
  try {
    const user = await request("/auth/me");
    if (
      !["owner", "admin", "super_admin", "employee"].includes(String(user.role))
    )
      throw new ApiError(403, "Доступ к приложению запрещён.");
    setSessionUser(user);
  } catch (error) {
    if (error instanceof ApiError && error.status === 401) {
      // The delegated owner may have been revoked while the original platform
      // cookie remains valid, for example after transferring ownership.
      try {
        await request("/auth/return", { method: "POST" });
        session.revision++;
        const user = await request("/auth/me");
        if (user.role !== "super_admin")
          throw new ApiError(403, "Сеанс платформы завершён.");
        setSessionUser(user);
        return;
      } catch (recoveryError) {
        if (
          recoveryError instanceof ApiError &&
          [401, 403].includes(recoveryError.status)
        ) {
          clearSession();
          session.restoreError = "";
          return;
        }
        throw recoveryError;
      }
    }
    throw error;
  }
}

export async function logout() {
  await request("/auth/logout", { method: "POST" });
  clearSession();
}

export async function changeAccountPassword(currentPassword: string, newPassword: string) {
  try {
    await request("/auth/change-password", {
      method: "POST",
      body: { current_password: currentPassword, new_password: newPassword },
    });
  } catch (error) {
    if (error instanceof ApiError && error.status === 401) {
      await request("/auth/me");
      throw new ApiError(401, "Текущий пароль указан неверно.");
    }
    throw error;
  }
  clearSession();
}

export async function changeAccountLogin(login: string, currentPassword: string) {
  try {
    await request("/auth/change-login", {
      method: "POST",
      body: { login, current_password: currentPassword },
    });
  } catch (error) {
    if (error instanceof ApiError && error.status === 401) {
      await request("/auth/me");
      throw new ApiError(401, "Текущий пароль указан неверно.");
    }
    if (error instanceof ApiError && error.status === 409)
      throw new ApiError(409, "Не удалось изменить логин. Если он занят, укажите другой.");
    throw error;
  }
  clearSession();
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
  const requestRevision = session.revision;
  const response = await fetch(
    `/api/v1/admin/reports/export.csv${query(params)}`,
    {
      credentials: "same-origin",
      cache: "no-store",
    },
  );
  if (response.status === 401) await checkSessionAfterUnauthorized(requestRevision);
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
  await request(`/platform/organizations/${id}/impersonate`, {
    method: "POST",
  });
  session.revision++;
  try {
    const user = await request("/auth/me");
    if (user.role !== "owner")
      throw new Error("Не удалось открыть профиль руководителя.");
    setSessionUser(user);
  } catch (error) {
    await request("/auth/return", { method: "POST" }).catch(() => {});
    await restoreSession().catch(() => clearSession());
    throw error;
  }
}
export async function returnToPlatform() {
  await request("/auth/return", { method: "POST" });
  session.revision++;
  await restoreSession();
  if (session.user?.role !== "super_admin")
    throw new Error("Сеанс платформы завершён.");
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
  const requestRevision = session.revision;
  const controller = new AbortController();
  const timeout = setTimeout(() => controller.abort(), 300000);
  try {
    const response = await fetch("/api/v1/admin/media/upload", {
      method: "POST",
      headers: csrfHeader,
      body: form,
      credentials: "same-origin",
      cache: "no-store",
      signal: controller.signal,
    });
    if (response.status === 401) await checkSessionAfterUnauthorized(requestRevision);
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
  const requestRevision = session.revision;
  const audience = session.user?.role === "employee" ? "employee" : "admin";
  const path = assetId ? `/api/v1/${audience}/media/${assetId}/content` : value;
  const url = new URL(path, location.origin);
  if (
    url.origin !== location.origin ||
    !/^\/api\/v1\/(admin|employee)\/media\/[0-9a-f-]{36}\/content$/.test(
      url.pathname,
    )
  )
    throw new Error("Для просмотра загрузите файл с устройства.");
  url.pathname = url.pathname.replace(
    /^\/api\/v1\/(admin|employee)\//,
    `/api/v1/${audience}/`,
  );
  const response = await fetch(url, {
    credentials: "same-origin",
    cache: "no-store",
  });
  if (response.status === 401) await checkSessionAfterUnauthorized(requestRevision);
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
