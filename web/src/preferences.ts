import { reactive, toRefs, watch, type UnwrapNestedRefs } from "vue";
import { session } from "./api";

// Preferences contain filters only, never credentials or API responses. Scope
// them to the person and organization so switching workspaces restores its view.
export function usePreferences<
  T extends Record<string, string | number | boolean>,
>(section: string, defaults: T) {
  const key = `ploshchadka:filters:v1:${session.user?.id}:${session.user?.organization_id}:${section}`;
  const initial = { ...defaults };
  try {
    const saved = JSON.parse(localStorage.getItem(key) || "null");
    if (saved && typeof saved === "object" && !Array.isArray(saved)) {
      for (const name of Object.keys(defaults) as (keyof T)[]) {
        const value = saved[name];
        if (
          typeof value === typeof defaults[name] &&
          (typeof value !== "string" || value.length <= 500) &&
          (typeof value !== "number" ||
            (Number.isFinite(value) && value >= 0 && value <= 100000))
        )
          initial[name] = value;
      }
    }
  } catch {
    /* Storage can be unavailable in private or managed browsers. */
  }
  const state = reactive(initial);
  watch(
    state,
    () => {
      try {
        localStorage.setItem(key, JSON.stringify(state));
      } catch {
        /* Optional preference persistence. */
      }
    },
    { deep: true },
  );
  return toRefs(state as UnwrapNestedRefs<T>);
}
