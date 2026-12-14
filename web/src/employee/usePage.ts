import { onMounted, onUnmounted, ref, watch, type Ref } from "vue";
import { request, query, type Row } from "../api";
import { type Page } from "./helpers";
export function usePage(
  path: string | (() => string),
  filters: () => Record<
    string,
    string | number | null | undefined
  > = () => ({}),
  search?: Ref<string>,
  savedPage?: Ref<number>,
) {
  const items = ref<Row[]>([]),
    total = ref(0),
    page = savedPage || ref(1),
    loading = ref(true),
    error = ref("");
  let generation = 0,
    controller: AbortController | undefined,
    timer: ReturnType<typeof setTimeout> | undefined;
  async function load(nextPage = page.value) {
    page.value = Math.max(1, nextPage);
    const current = ++generation;
    controller?.abort();
    controller = new AbortController();
    loading.value = true;
    error.value = "";
    try {
      const result = await request<Page>(
        `${typeof path === "function" ? path() : path}${query({ ...filters(), q: search?.value, page: page.value, page_size: 24 })}`,
        { signal: controller.signal },
      );
      if (current === generation) {
        if (result.total > 0 && !result.items?.length && page.value > 1) {
          await load(1);
          return;
        }
        items.value = result.items || [];
        total.value = result.total || 0;
        if (!result.total) page.value = 1;
      }
    } catch (cause) {
      if (current === generation) error.value = (cause as Error).message;
    } finally {
      if (current === generation) loading.value = false;
    }
  }
  watch(filters, () => load(1), { deep: true });
  if (search)
    watch(search, () => {
      clearTimeout(timer);
      timer = setTimeout(() => load(1), 300);
    });
  onMounted(() => load());
  onUnmounted(() => {
    generation++;
    controller?.abort();
    clearTimeout(timer);
  });
  return { items, total, page, loading, error, load };
}
