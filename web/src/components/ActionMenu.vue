<script setup lang="ts">
import { nextTick, onMounted, onUnmounted, ref } from "vue";
withDefaults(defineProps<{ label?: string; disabled?: boolean }>(), {
  label: "Действия",
});
const open = ref(false),
  button = ref<HTMLButtonElement | null>(null),
  panel = ref<HTMLElement | null>(null);
const position = ref({ top: "0px", left: "0px" });
function close(focus = false) {
  open.value = false;
  if (focus) button.value?.focus();
}
async function toggle() {
  if (open.value) {
    close();
    return;
  }
  open.value = true;
  await nextTick();
  const anchor = button.value?.getBoundingClientRect(),
    box = panel.value?.getBoundingClientRect();
  if (!anchor || !box) return;
  position.value = {
    left: `${Math.max(12, Math.min(anchor.right - box.width, innerWidth - box.width - 12))}px`,
    top: `${Math.max(12, Math.min(anchor.bottom + 4, innerHeight - box.height - 12))}px`,
  };
  panel.value
    ?.querySelector<HTMLElement>("button:not(:disabled), a[href]")
    ?.focus();
}
function outside(event: Event) {
  if (
    !panel.value?.contains(event.target as Node) &&
    !button.value?.contains(event.target as Node)
  )
    close();
}
function keys(event: KeyboardEvent) {
  if (!open.value) return;
  if (event.key === "Escape") {
    event.preventDefault();
    close(true);
  }
  if (!["ArrowDown", "ArrowUp", "Home", "End"].includes(event.key)) return;
  event.preventDefault();
  const actions = [
    ...(panel.value?.querySelectorAll<HTMLElement>(
      "button:not(:disabled), a[href]",
    ) || []),
  ];
  const index = actions.indexOf(document.activeElement as HTMLElement);
  const next =
    event.key === "Home"
      ? 0
      : event.key === "End"
        ? actions.length - 1
        : (index + (event.key === "ArrowDown" ? 1 : -1) + actions.length) %
          actions.length;
  actions[next]?.focus();
}
function scroll(event: Event) {
  if (!panel.value?.contains(event.target as Node)) close();
}
onMounted(() => {
  document.addEventListener("pointerdown", outside);
  document.addEventListener("focusin", outside);
  document.addEventListener("keydown", keys);
  window.addEventListener("resize", closeOnResize);
  window.addEventListener("scroll", scroll, true);
});
function closeOnResize() {
  close();
}
onUnmounted(() => {
  document.removeEventListener("pointerdown", outside);
  document.removeEventListener("focusin", outside);
  document.removeEventListener("keydown", keys);
  window.removeEventListener("resize", closeOnResize);
  window.removeEventListener("scroll", scroll, true);
});
</script>
<template>
  <button
    ref="button"
    class="icon-button action-trigger"
    type="button"
    :aria-label="label"
    :title="label"
    :aria-expanded="open"
    aria-haspopup="true"
    :disabled="disabled"
    @click="toggle"
  >
    <svg
      viewBox="0 0 24 24"
      width="20"
      height="20"
      fill="currentColor"
      aria-hidden="true"
    >
      <circle cx="5" cy="12" r="1.7" />
      <circle cx="12" cy="12" r="1.7" />
      <circle cx="19" cy="12" r="1.7" />
    </svg>
  </button>
  <Teleport to="body">
    <div
      v-if="open"
      ref="panel"
      class="action-popover"
      :style="position"
      role="group"
      :aria-label="label"
      @click="close(!!($event.target as HTMLElement).closest('button'))"
    >
      <slot />
    </div>
  </Teleport>
</template>
