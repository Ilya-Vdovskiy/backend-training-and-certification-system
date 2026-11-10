<script setup lang="ts">
import { nextTick, ref } from "vue";
import MarkdownView, { safeMarkdownHref } from "./MarkdownView.vue";
import "../editor.css";
const props = withDefaults(
  defineProps<{
    modelValue: string;
    id: string;
    label?: string;
    required?: boolean;
    readonly?: boolean;
    rows?: number;
    compact?: boolean;
    placeholder?: string;
    maxlength?: number;
  }>(),
  {
    label: "",
    required: false,
    readonly: false,
    rows: 5,
    compact: false,
    placeholder: "Введите текст",
  },
);
const emit = defineEmits<{ "update:modelValue": [value: string] }>();
const input = ref<HTMLTextAreaElement | null>(null),
  showPreview = ref(false),
  linkOpen = ref(false),
  linkTarget = ref("https://"),
  linkError = ref("");
let selectedStart = 0,
  selectedEnd = 0;
function remember() {
  if (input.value) {
    selectedStart = input.value.selectionStart;
    selectedEnd = input.value.selectionEnd;
  }
}
async function replaceSelection(
  before: string,
  after = "",
  fallback = "текст",
) {
  const value = props.modelValue || "",
    start = selectedStart,
    end = selectedEnd,
    selected = value.slice(start, end) || fallback;
  emit(
    "update:modelValue",
    value.slice(0, start) + before + selected + after + value.slice(end),
  );
  await nextTick();
  input.value?.focus();
  input.value?.setSelectionRange(
    start + before.length,
    start + before.length + selected.length,
  );
  remember();
}
async function prefixLines(prefix: string) {
  const value = props.modelValue || "",
    start = value.lastIndexOf("\n", Math.max(0, selectedStart - 1)) + 1,
    end = value.indexOf("\n", selectedEnd),
    last = end === -1 ? value.length : end;
  const text = value.slice(start, last) || "текст",
    replacement = text
      .split("\n")
      .map(
        (line, index) =>
          `${prefix === "number" ? `${index + 1}. ` : prefix}${line}`,
      )
      .join("\n");
  emit(
    "update:modelValue",
    value.slice(0, start) + replacement + value.slice(last),
  );
  await nextTick();
  input.value?.focus();
  input.value?.setSelectionRange(start, start + replacement.length);
  remember();
}
function shortcuts(event: KeyboardEvent) {
  if (!(event.ctrlKey || event.metaKey) || event.altKey) return;
  const key = event.key.toLowerCase();
  if (!["b", "i", "k"].includes(key)) return;
  event.preventDefault();
  remember();
  if (key === "k") openLink();
  else replaceSelection(key === "b" ? "**" : "*", key === "b" ? "**" : "*");
}
function openLink() {
  linkError.value = "";
  linkTarget.value = "https://";
  linkOpen.value = !linkOpen.value;
}
async function applyLink() {
  if (!safeMarkdownHref(linkTarget.value)) {
    linkError.value = "Укажите ссылку https://, http://, mailto: или tel:.";
    return;
  }
  await replaceSelection(
    "[",
    `](${linkTarget.value.trim()})`,
    "Название ссылки",
  );
  linkOpen.value = false;
}
</script>
<template>
  <div class="markdown-editor" :class="{ 'markdown-editor-compact': compact }">
    <label v-if="label" :for="id"
      >{{ label }}<span v-if="required" class="required-mark"> *</span></label
    >
    <template v-if="!readonly"
      ><div
        class="markdown-toolbar"
        role="group"
        :aria-label="`Форматирование: ${label || 'текст'}`"
      >
        <button
          type="button"
          title="Жирный текст"
          @mousedown.prevent
          @click="replaceSelection('**', '**')"
        >
          <strong>Жирный</strong></button
        ><button
          type="button"
          title="Курсив"
          @mousedown.prevent
          @click="replaceSelection('*', '*')"
        >
          <em>Курсив</em></button
        ><button
          type="button"
          title="Заголовок"
          @mousedown.prevent
          @click="prefixLines('## ')"
        >
          Заголовок</button
        ><button
          type="button"
          title="Список"
          @mousedown.prevent
          @click="prefixLines('- ')"
        >
          Список</button
        ><button
          type="button"
          title="Нумерованный список"
          @mousedown.prevent
          @click="prefixLines('number')"
        >
          1. Список</button
        ><button
          type="button"
          title="Цитата"
          @mousedown.prevent
          @click="prefixLines('> ')"
        >
          Цитата</button
        ><button
          type="button"
          title="Добавить ссылку"
          @mousedown.prevent
          @click="openLink"
        >
          Ссылка</button
        ><button
          type="button"
          title="Фрагмент кода"
          @mousedown.prevent
          @click="replaceSelection('`', '`')"
        >
          Код</button
        ><button
          type="button"
          :aria-pressed="showPreview"
          @click="showPreview = !showPreview"
        >
          {{ showPreview ? "Скрыть просмотр" : "Просмотр текста" }}
        </button>
      </div>
      <div v-if="linkOpen" class="markdown-link-row">
        <label :for="`${id}-link`">Адрес ссылки</label
        ><input
          :id="`${id}-link`"
          v-model="linkTarget"
          class="input"
          type="text"
          inputmode="url"
          @keydown.enter.prevent="applyLink"
          @keydown.escape.prevent="linkOpen = false"
        /><button class="button small" type="button" @click="applyLink">
          Вставить</button
        ><button class="text-button" type="button" @click="linkOpen = false">
          Отмена</button
        ><span v-if="linkError" class="field-error" role="alert">{{
          linkError
        }}</span>
      </div>
      <textarea
        :id="id"
        ref="input"
        :value="modelValue"
        :rows="rows"
        :required="required"
        :maxlength="maxlength"
        :placeholder="placeholder"
        :aria-label="label || undefined"
        :aria-describedby="showPreview ? `${id}-preview` : undefined"
        @input="
          emit(
            'update:modelValue',
            ($event.target as HTMLTextAreaElement).value,
          )
        "
        @keydown="shortcuts"
        @select="remember"
        @keyup="remember"
        @click="remember"
        @focus="remember"
      ></textarea>
    </template>
    <div
      v-if="showPreview || readonly"
      :id="`${id}-preview`"
      class="markdown-inline-preview"
    >
      <MarkdownView v-if="modelValue.trim()" :source="modelValue" />
      <p v-else class="muted">Текст пока не добавлен.</p>
    </div>
  </div>
</template>
