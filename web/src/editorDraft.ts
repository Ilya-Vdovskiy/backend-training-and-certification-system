import { computed, onBeforeUnmount, ref, watch } from "vue";
import { onBeforeRouteLeave, onBeforeRouteUpdate, useRoute } from "vue-router";
import { session } from "./api";

type Draft = { identity: string; path: string; baseline: string; editing: string };
let suspended: Draft | undefined;
let activeDirty: (() => boolean) | undefined;

function identity() {
  const user = session.user;
  return user ? JSON.stringify([user.organization_id, user.id, user.impersonator?.id]) : "";
}

watch(
  identity,
  (next) => {
    if (next && suspended?.identity !== next) suspended = undefined;
  },
  { flush: "sync" },
);

window.addEventListener("beforeunload", (event) => {
  if (!suspended && !activeDirty?.()) return;
  event.preventDefault();
  event.returnValue = "";
});

export function confirmEditorSignOut() {
  return !activeDirty?.() || confirm("Выйти и потерять несохранённые изменения?");
}

export function discardSuspendedEditor() {
  suspended = undefined;
}

export function useEditorDraft<T>(snapshot: () => T, apply: (draft: T) => void) {
  const path = useRoute().path;
  const originalIdentity = identity();
  const baseline = ref(JSON.stringify(snapshot()));
  const dirty = computed(() => baseline.value !== JSON.stringify(snapshot()));
  const hasChanges = () => dirty.value;
  const restored = ref(false);
  activeDirty = hasChanges;

  function markSaved(value = snapshot()) {
    baseline.value = JSON.stringify(value);
    restored.value = false;
  }

  function loadDraft(editable: boolean) {
    markSaved();
    if (!suspended || suspended.identity !== identity() || suspended.path !== path)
      return;
    const saved = suspended;
    suspended = undefined;
    if (!editable) return;
    if (
      saved.baseline !== baseline.value &&
      !confirm("Черновик на сервере изменился. Вернуть ваши несохранённые изменения для проверки?")
    )
      return;
    apply(JSON.parse(saved.editing) as T);
    restored.value = true;
  }

  function confirmLeave() {
    if (dirty.value && session.user)
      return confirm("Уйти со страницы и потерять несохранённые изменения?");
  }
  onBeforeRouteLeave(confirmLeave);
  onBeforeRouteUpdate((to, from) => {
    if (to.path !== from.path) return confirmLeave();
  });
  onBeforeUnmount(() => {
    if (!session.user && originalIdentity && dirty.value) {
      suspended = {
        identity: originalIdentity,
        path,
        baseline: baseline.value,
        editing: JSON.stringify(snapshot()),
      };
    }
    if (activeDirty === hasChanges) activeDirty = undefined;
  });
  return { dirty, restored, markSaved, loadDraft };
}
