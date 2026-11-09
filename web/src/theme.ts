import { ref, watch } from "vue";

type Theme = "light" | "dark";
const saved = localStorage.getItem("ploshchadka-theme");
export const theme = ref<Theme>(
  saved === "dark" || saved === "light"
    ? saved
    : matchMedia("(prefers-color-scheme: dark)").matches
      ? "dark"
      : "light",
);
watch(
  theme,
  (value) => {
    document.documentElement.dataset.theme = value;
    document
      .querySelector('meta[name="theme-color"]')
      ?.setAttribute("content", value === "dark" ? "#172022" : "#f2f4f3");
    localStorage.setItem("ploshchadka-theme", value);
  },
  { immediate: true },
);
export function toggleTheme() {
  theme.value = theme.value === "light" ? "dark" : "light";
}
