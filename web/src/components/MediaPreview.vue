<script setup lang="ts">
import { onUnmounted, ref, watch } from "vue";
import { protectedFile, downloadProtectedFile } from "../api";
import MarkdownView from "./MarkdownView.vue";
const props = withDefaults(
  defineProps<{
    assetId?: string;
    url?: string;
    kind?: string;
    title?: string;
    caption?: string;
  }>(),
  { assetId: "", url: "", kind: "file", title: "Файл", caption: "" },
);
const source = ref(""),
  loading = ref(false),
  error = ref("");
let version = 0;
function revoke() {
  if (source.value) URL.revokeObjectURL(source.value);
  source.value = "";
}
watch(
  () => [props.assetId, props.url, props.kind],
  async () => {
    const current = ++version;
    revoke();
    error.value = "";
    if (!props.assetId && !props.url) return;
    if (!["image", "video", "audio"].includes(props.kind)) return;
    loading.value = true;
    try {
      const blob = await protectedFile(props.url, props.assetId);
      if (current === version) source.value = URL.createObjectURL(blob);
    } catch (cause) {
      if (current === version) error.value = (cause as Error).message;
    } finally {
      if (current === version) loading.value = false;
    }
  },
  { immediate: true },
);
async function download() {
  error.value = "";
  try {
    await downloadProtectedFile(props.url, props.assetId, props.title);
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
  <figure class="preview-media">
    <div v-if="loading" class="muted">Загружаем файл…</div>
    <img
      v-if="source && kind === 'image'"
      :src="source"
      :alt="caption || title"
    /><video
      v-else-if="source && kind === 'video'"
      :src="source"
      controls
      preload="metadata"
    ></video
    ><audio
      v-else-if="source && kind === 'audio'"
      :src="source"
      controls
      preload="metadata"
    ></audio>
    <div v-if="kind === 'file' || (!source && !loading)" class="preview-file">
      <span>{{ title || "Файл" }}</span
      ><button
        v-if="assetId || url"
        class="button small"
        type="button"
        @click="download"
      >
        Скачать</button
      ><span v-else class="muted small">Файл ещё не добавлен</span>
    </div>
    <figcaption v-if="caption"><MarkdownView :source="caption" /></figcaption>
    <p v-if="error" class="field-error" role="alert">{{ error }}</p>
  </figure>
</template>
