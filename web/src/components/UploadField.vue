<script setup lang="ts">
import { onUnmounted, ref, watch } from "vue";
import {
  protectedFile,
  downloadProtectedFile,
  uploadFile,
  session,
  type Row,
} from "../api";
const props = withDefaults(
  defineProps<{
    modelValue?: string;
    assetId?: string;
    kind?: string;
    label?: string;
    required?: boolean;
    readonly?: boolean;
    subdivisionIds?: string[];
  }>(),
  { modelValue: "", assetId: "", kind: "file", label: "Файл", required: false },
);
const emit = defineEmits<{
  "update:modelValue": [value: string];
  uploaded: [asset: Row];
  busy: [value: boolean];
}>();
const input = ref<HTMLInputElement | null>(null),
  busy = ref(false),
  error = ref(""),
  preview = ref(""),
  name = ref("");
let version = 0;
function revoke() {
  if (preview.value) URL.revokeObjectURL(preview.value);
  preview.value = "";
}
async function loadPreview() {
  const current = ++version;
  revoke();
  if (!props.modelValue && !props.assetId) return;
  if (props.kind !== "image" && props.kind !== "video") return;
  try {
    const blob = await protectedFile(props.modelValue, props.assetId);
    if (current === version) preview.value = URL.createObjectURL(blob);
  } catch {
    /* Legacy files can be replaced with a device upload. */
  }
}
watch(() => [props.modelValue, props.assetId, props.kind], loadPreview, {
  immediate: true,
});
async function choose(event: Event) {
  const file = (event.target as HTMLInputElement).files?.[0];
  if (!file || props.readonly) return;
  if (session.user?.role === "admin" && !props.subdivisionIds?.length) {
    error.value = "Сначала выберите подразделения для этого материала.";
    return;
  }
  error.value = "";
  if (file.size > 25 * 1024 * 1024) {
    error.value = "Размер файла не должен превышать 25 МБ.";
    return;
  }
  if (
    props.kind === "image" &&
    !["image/jpeg", "image/png", "image/webp", "image/gif"].includes(file.type)
  ) {
    error.value = "Выберите изображение JPEG, PNG, WebP или GIF.";
    return;
  }
  busy.value = true;
  emit("busy", true);
  try {
    const asset = await uploadFile(
      file,
      file.name,
      props.kind === "auto"
        ? file.type.startsWith("image/")
          ? "image"
          : file.type.startsWith("video/")
            ? "video"
            : file.type.startsWith("audio/")
              ? "audio"
              : "file"
        : props.kind,
      props.subdivisionIds,
    );
    name.value = file.name;
    emit("update:modelValue", asset.url);
    emit("uploaded", asset);
  } catch (cause) {
    error.value = (cause as Error).message;
  } finally {
    busy.value = false;
    emit("busy", false);
    if (input.value) input.value.value = "";
  }
}
async function download() {
  error.value = "";
  try {
    await downloadProtectedFile(
      props.modelValue,
      props.assetId,
      name.value || "file",
    );
  } catch (cause) {
    error.value = (cause as Error).message;
  }
}
onUnmounted(() => {
  version++;
  revoke();
});
</script>
<template>
  <div class="upload-field">
    <span class="upload-label"
      >{{ label }}<span v-if="required" class="required-mark"> *</span></span
    >
    <img
      v-if="preview && kind === 'image'"
      :src="preview"
      class="upload-preview"
      alt="Загруженное изображение"
    />
    <video
      v-else-if="preview && kind === 'video'"
      :src="preview"
      class="upload-preview"
      controls
      preload="metadata"
    ></video>
    <div class="page-actions">
      <label
        v-if="!readonly"
        class="button upload-button"
        :class="{ disabled: busy }"
        ><input
          ref="input"
          type="file"
          :accept="
            kind === 'image'
              ? 'image/jpeg,image/png,image/webp,image/gif'
              : kind === 'video'
                ? 'video/mp4,video/webm'
                : undefined
          "
          :disabled="busy"
          @change="choose"
        />{{
          busy
            ? "Загружаем…"
            : modelValue || assetId
              ? "Заменить файл"
              : "Выбрать с устройства"
        }}</label
      >
      <button
        v-if="modelValue || assetId"
        class="link small"
        type="button"
        @click="download"
      >
        Скачать
      </button>
      <span v-if="name" class="muted small file-name">{{ name }}</span>
      <span v-else-if="modelValue || assetId" class="muted small"
        >Файл загружен</span
      >
    </div>
    <input
      v-if="required && !readonly"
      class="validation-anchor"
      :value="modelValue || assetId"
      :required="required"
      tabindex="-1"
      :aria-label="label"
    />
    <small class="muted"
      >До 25 МБ{{
        kind === "image"
          ? " · JPEG, PNG, WebP, GIF"
          : kind === "video"
            ? " · MP4, WebM"
            : ""
      }}</small
    >
    <div v-if="error" class="field-error" role="alert">{{ error }}</div>
  </div>
</template>
