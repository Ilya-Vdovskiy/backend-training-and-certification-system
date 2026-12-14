<script setup lang="ts">
import { newContentBlock, type ContentBlock } from "../content";
import ContentEditor from "./ContentEditor.vue";

const props = withDefaults(defineProps<{
  blocks: ContentBlock[];
  id: string;
  readonly?: boolean;
  busy?: boolean;
  subdivisionIds?: string[];
}>(), { subdivisionIds: () => [] });
const emit = defineEmits<{ busy: [value: boolean] }>();

function move(index: number, direction: number) {
  const block = props.blocks[index];
  if (!block) return;
  props.blocks.splice(index, 1);
  props.blocks.splice(index + direction, 0, block);
}
</script>

<template>
  <div class="section-heading content-blocks-heading"><h3>Блоки</h3></div>
  <div v-if="!blocks.length" class="empty">Блоков пока нет.</div>
  <div v-for="(block, index) in blocks" :key="block.key" class="nested-card">
    <div class="editor-section-head">
      <strong>Блок {{ index + 1 }}</strong>
      <div v-if="!readonly" class="editor-block-actions">
        <button
          type="button" class="icon-button" :disabled="busy || index === 0"
          :aria-label="`Переместить блок ${index + 1} вверх`" title="Переместить вверх"
          @click="move(index, -1)"
        >↑</button>
        <button
          type="button" class="icon-button" :disabled="busy || index === blocks.length - 1"
          :aria-label="`Переместить блок ${index + 1} вниз`" title="Переместить вниз"
          @click="move(index, 1)"
        >↓</button>
        <button
          type="button" class="text-button danger-text" :disabled="busy"
          :aria-label="`Удалить блок ${index + 1}`" @click="blocks.splice(index, 1)"
        >Удалить</button>
      </div>
    </div>
    <ContentEditor
      :block="block" :readonly="readonly" :id="`${id}-${index}`"
      :subdivision-ids="subdivisionIds" @busy="emit('busy', $event)"
    />
  </div>
  <div v-if="!readonly" class="editor-tail-action">
    <button class="button small" type="button" @click="blocks.push(newContentBlock())">
      Добавить блок
    </button>
  </div>
</template>
