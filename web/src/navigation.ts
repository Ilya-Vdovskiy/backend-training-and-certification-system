import { session } from "./api";

export function homePath() {
  if (session.user?.role === "super_admin") return "/platform";
  if (session.user?.role === "employee") return "/learn";
  return "/";
}

export function returnPath(value: unknown): string {
  if (
    typeof value !== "string" ||
    !value.startsWith("/") ||
    value.startsWith("//") ||
    /[\\\u0000-\u0020\u007f]/.test(value)
  )
    return homePath();
  const url = new URL(value, location.origin);
  if (
    url.origin !== location.origin ||
    url.pathname.startsWith("//") ||
    ["/login", "/invite", "/change-password"].includes(url.pathname)
  )
    return homePath();
  return url.pathname + url.search + url.hash;
}
