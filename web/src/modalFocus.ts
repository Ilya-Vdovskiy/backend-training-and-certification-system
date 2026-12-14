import { nextTick, type Directive } from "vue";

const cleanup = new WeakMap<HTMLElement, () => void>();
const dialogSelector = '[role="dialog"][aria-modal="true"]';

export const vModalFocus: Directive<HTMLElement, () => unknown> = {
  mounted(element, binding) {
    const previous = document.activeElement;
    element.tabIndex = -1;
    const controls = () =>
      Array.from(element.querySelectorAll<HTMLElement>(
        'a[href],button,input,textarea,select,summary,[tabindex="0"]',
      )).filter((control) =>
        control.tabIndex >= 0 && !control.matches(":disabled") && control.getClientRects().length,
      );
    const isTop = () => element === Array.from(document.querySelectorAll(dialogSelector)).at(-1);
    const focusFirst = () => (controls()[0] || element).focus();
    const onFocus = (event: FocusEvent) => {
      if (isTop() && !element.contains(event.target as Node)) focusFirst();
    };
    const onKey = (event: KeyboardEvent) => {
      if (!isTop() || event.defaultPrevented) return;
      if (event.key === "Escape") {
        event.preventDefault();
        event.stopPropagation();
        binding.value();
      } else if (event.key === "Tab") {
        const nodes = controls();
        const first = nodes[0], last = nodes.at(-1);
        const focus = document.activeElement;
        if (!first || focus === element || !element.contains(focus) ||
            (event.shiftKey ? focus === first : focus === last)) {
          event.preventDefault();
          (event.shiftKey ? last || element : first || element).focus();
        }
      }
    };
    document.addEventListener("keydown", onKey);
    document.addEventListener("focusin", onFocus);
    nextTick(() => { if (element.isConnected && isTop()) focusFirst(); });
    cleanup.set(element, () => {
      document.removeEventListener("keydown", onKey);
      document.removeEventListener("focusin", onFocus);
      if (previous instanceof HTMLElement && previous.isConnected) previous.focus();
    });
  },
  unmounted(element) {
    cleanup.get(element)?.();
    cleanup.delete(element);
  },
};
