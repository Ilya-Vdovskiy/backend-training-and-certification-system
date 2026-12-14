import { ref } from "vue";

type InstallEvent = Event & {
  prompt: () => Promise<void>;
  userChoice: Promise<{ outcome: string }>;
};
let pending: InstallEvent | null = null;
export const canInstall = ref(false);
export const standalone = ref(matchMedia("(display-mode: standalone)").matches);
export const updateReady = ref(false);
window.addEventListener("beforeinstallprompt", (event) => {
  event.preventDefault();
  pending = event as InstallEvent;
  canInstall.value = true;
});
window.addEventListener("appinstalled", () => {
  pending = null;
  canInstall.value = false;
  standalone.value = true;
});
export async function installApp() {
  if (!pending) return;
  const event = pending;
  pending = null;
  canInstall.value = false;
  await event.prompt();
  await event.userChoice;
}

export async function registerWorker() {
  const registration = await navigator.serviceWorker.register("/sw.js", {
    updateViaCache: "none",
  });
  function showWaitingUpdate() {
    updateReady.value = !!registration.waiting && !!navigator.serviceWorker.controller;
  }
  function watchInstalling() {
    registration.installing?.addEventListener("statechange", showWaitingUpdate);
  }
  showWaitingUpdate();
  watchInstalling();
  registration.addEventListener("updatefound", watchInstalling);
  navigator.serviceWorker.addEventListener("controllerchange", showWaitingUpdate);
}
