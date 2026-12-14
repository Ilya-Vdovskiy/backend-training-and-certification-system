<script setup lang="ts">
import { h, nextTick, ref, render, watch } from "vue";
import MarkdownView from "./MarkdownView.vue";
import { saveRichText, safeMarkdownHref } from "../richText";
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
const edit = ref<HTMLElement | null>(null);
const linkInput = ref<HTMLInputElement | null>(null);
const validation = ref<HTMLInputElement | null>(null);
const invalid = ref(false);
const linkOpen = ref(false);
const linkTarget = ref("");
const linkError = ref("");
const formatting = ref({ bold: false, italic: false, heading: false });
let selection: Range | undefined;
let localValue: string | undefined;
let localElement: HTMLElement | null = null;

watch(
  [edit, () => props.modelValue],
  ([element, value]) => {
    if (!element || (element === localElement && value === localValue)) return;
    const container = document.createElement("div");
    render(h(MarkdownView, { source: value }), container);
    const nodes = [...(container.firstElementChild?.childNodes || [])];
    element.replaceChildren(...nodes.map((node) => node.cloneNode(true)));
    render(null, container);
    selection = undefined;
    localValue = undefined;
    localElement = null;
  },
  { flush: "post", immediate: true },
);

function remember() {
  const current = window.getSelection();
  if (!edit.value?.contains(current?.anchorNode || null) || !current?.rangeCount)
    return;
  const range = current.getRangeAt(0);
  if (!edit.value.contains(range.commonAncestorContainer)) return;
  selection = range.cloneRange();
  formatting.value = {
    bold: document.queryCommandState("bold"),
    italic: document.queryCommandState("italic"),
    heading: /^h[3-6]$/i.test(String(document.queryCommandValue("formatBlock"))),
  };
}
function focusEditor() {
  const element = edit.value;
  if (!element || element.closest("fieldset:disabled")) return false;
  const saved = selection;
  element.focus();
  if (saved && element.contains(saved.commonAncestorContainer)) {
    const current = window.getSelection();
    current?.removeAllRanges();
    current?.addRange(saved);
  }
  return true;
}
function update() {
  if (!edit.value) return;
  localElement = edit.value;
  localValue = saveRichText(localElement);
  invalid.value = false;
  validation.value?.setCustomValidity("");
  emit("update:modelValue", localValue);
  remember();
}
function format(command: "bold" | "italic" | "heading") {
  if (!focusEditor()) return;
  if (command === "heading")
    document.execCommand("formatBlock", false, formatting.value.heading ? "p" : "h3");
  else document.execCommand(command);
  update();
}
async function openLink() {
  if (linkOpen.value) {
    closeLink();
    return;
  }
  const node = selection?.startContainer;
  const link = (node instanceof Element ? node : node?.parentElement)?.closest("a");
  if (link && edit.value?.contains(link)) {
    selection?.selectNodeContents(link);
    linkTarget.value = link.getAttribute("href") || "";
  } else linkTarget.value = "";
  linkError.value = "";
  linkOpen.value = true;
  await nextTick();
  linkInput.value?.focus();
}
function closeLink() {
  linkOpen.value = false;
  focusEditor();
}
function applyLink() {
  const href = safeMarkdownHref(linkTarget.value);
  if (!href) {
    linkError.value = "Укажите адрес http://, https://, mailto: или tel:.";
    return;
  }
  if (!focusEditor()) return;
  if (window.getSelection()?.isCollapsed) {
    const link = document.createElement("a");
    link.setAttribute("href", href);
    link.textContent = linkTarget.value.trim();
    document.execCommand("insertHTML", false, link.outerHTML);
  } else document.execCommand("createLink", false, href);
  linkOpen.value = false;
  update();
}
function shortcuts(event: KeyboardEvent) {
  if (!(event.ctrlKey || event.metaKey) || event.altKey) return;
  const key = event.key.toLowerCase();
  if (!["b", "i", "k"].includes(key)) return;
  event.preventDefault();
  remember();
  if (key === "k") void openLink();
  else format(key === "b" ? "bold" : "italic");
}
function remainingCharacters() {
  if (props.maxlength == null) return Infinity;
  return props.maxlength - (edit.value?.textContent?.length || 0) +
    (window.getSelection()?.toString().length || 0);
}
function beforeInput(event: InputEvent) {
  if (edit.value?.closest("fieldset:disabled") || (event.data?.length || 0) > remainingCharacters())
    event.preventDefault();
}
function paste(event: ClipboardEvent) {
  if (edit.value?.closest("fieldset:disabled")) return;
  const text = event.clipboardData?.getData("text/plain") || "";
  document.execCommand("insertText", false, text.slice(0, Math.max(0, remainingCharacters())));
}
</script>

<template>
  <div class="markdown-editor" :class="{ 'markdown-editor-compact': compact }">
    <label v-if="label" :id="`${id}-label`" :for="id" @click="edit?.focus()">
      {{ label }}<span v-if="required" class="required-mark"> *</span>
    </label>
    <template v-if="!readonly">
      <div class="markdown-toolbar" role="group" :aria-label="`Форматирование: ${label || 'текст'}`">
        <button type="button" :aria-pressed="formatting.bold" @mousedown.prevent="remember" @click="format('bold')">
          <strong>Жирный</strong>
        </button>
        <button type="button" :aria-pressed="formatting.italic" @mousedown.prevent="remember" @click="format('italic')">
          <em>Курсив</em>
        </button>
        <button type="button" :aria-pressed="formatting.heading" @mousedown.prevent="remember" @click="format('heading')">
          Заголовок
        </button>
        <button type="button" :aria-expanded="linkOpen" @mousedown.prevent="remember" @click="openLink">
          Ссылка
        </button>
      </div>
      <div v-if="linkOpen" class="markdown-link-row">
        <label :for="`${id}-link`">Адрес ссылки</label>
        <input
          :id="`${id}-link`"
          ref="linkInput"
          v-model="linkTarget"
          class="input"
          type="text"
          inputmode="url"
          placeholder="https://"
          @keydown.enter.prevent="applyLink"
          @keydown.escape.stop.prevent="closeLink"
        />
        <button class="button small" type="button" @click="applyLink">Вставить</button>
        <button class="text-button" type="button" @click="closeLink">Отмена</button>
        <span v-if="linkError" class="field-error" role="alert">{{ linkError }}</span>
      </div>
      <div
        :id="id"
        ref="edit"
        class="input markdown-input markdown-view"
        :style="{ '--editor-rows': rows }"
        contenteditable="true"
        tabindex="0"
        role="textbox"
        aria-multiline="true"
        :aria-required="required"
        :aria-invalid="invalid || undefined"
        :aria-describedby="invalid ? `${id}-error` : undefined"
        :aria-labelledby="label ? `${id}-label` : undefined"
        :aria-label="label ? undefined : placeholder"
        :data-placeholder="placeholder"
        :data-empty="!modelValue.trim()"
        @beforeinput="beforeInput"
        @input="update"
        @keydown="shortcuts"
        @keyup="remember"
        @mouseup="remember"
        @focus="remember"
        @blur="remember"
        @paste.prevent="paste"
        @drop.prevent
        @click="($event.target as HTMLElement).closest('a') && $event.preventDefault()"
      ></div>
      <input
        v-if="required" ref="validation" class="validation-anchor" :value="modelValue"
        required tabindex="-1" aria-hidden="true" @invalid="invalid = true"
      />
      <span v-if="invalid" :id="`${id}-error`" class="field-error" role="alert">Заполните обязательное поле.</span>
    </template>
    <div v-else class="markdown-inline-preview">
      <MarkdownView v-if="modelValue.trim()" :source="modelValue" />
      <p v-else class="muted">Текст пока не добавлен.</p>
    </div>
  </div>
</template>
