<script setup lang="ts">
import { computed } from "vue";
import { newContentBlock } from "../content";
import { type Row } from "../api";
import MarkdownView from "./MarkdownView.vue";
import MediaPreview from "./MediaPreview.vue";
const props = defineProps<{ block: Row }>();
const value = computed(() =>
  props.block.original ? props.block : newContentBlock(props.block),
);
</script>
<template>
  <div class="preview-block">
    <MediaPreview
      v-if="['image', 'video', 'file', 'audio'].includes(value.type)"
      :asset-id="value.media_asset_id"
      :url="value.media_url"
      :kind="value.type"
      :caption="value.caption"
      :title="value.original?.title || 'Файл'"
    />
    <ol v-else-if="value.type === 'list'">
      <li v-for="(item, index) in value.items" :key="index">
        <MarkdownView :source="item || 'Пункт списка'" />
      </li>
    </ol>
    <ul v-else-if="value.type === 'checklist'" class="preview-checklist">
      <li v-for="(item, index) in value.items" :key="index">
        <span aria-hidden="true">□</span
        ><MarkdownView :source="item || 'Пункт чеклиста'" />
      </li>
    </ul>
    <blockquote v-else-if="value.type === 'quote'" class="preview-quote">
      <MarkdownView :source="value.text || 'Текст цитаты'" /><cite
        v-if="value.author"
        >{{ value.author }}</cite
      >
    </blockquote>
    <aside v-else-if="value.type === 'warning'" class="preview-warning">
      <MarkdownView v-if="value.heading" :source="value.heading" /><MarkdownView
        :source="value.text || 'Важная информация'"
      />
    </aside>
    <MarkdownView v-else-if="value.text" :source="value.text" />
    <p v-else class="muted">Текст пока не добавлен.</p>
  </div>
</template>
