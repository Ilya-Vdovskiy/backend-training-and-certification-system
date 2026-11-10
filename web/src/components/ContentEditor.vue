<script setup lang="ts">
import { ref } from "vue";
import { contentTypes, type ContentBlock } from "../content";
import UploadField from "./UploadField.vue";
import MarkdownEditor from "./MarkdownEditor.vue";
const props = withDefaults(
  defineProps<{
    block: ContentBlock;
    id: string;
    subdivisionIds?: string[];
    readonly?: boolean;
  }>(),
  { subdivisionIds: () => [] },
);
const emit = defineEmits<{ busy: [value: boolean] }>();
const uploading = ref(false);
function setBusy(value: boolean) {
  uploading.value = value;
  emit("busy", value);
}
function changeType() {
  props.block.original = {};
  props.block.media_asset_id = "";
  props.block.media_url = "";
}
</script>
<template>
  <div class="field-grid">
    <div class="field">
      <label :for="`${id}-type`">Тип содержания</label
      ><select
        :id="`${id}-type`"
        v-model="block.type"
        :disabled="uploading || readonly"
        required
        @change="changeType"
      >
        <option v-for="type in contentTypes" :key="type[0]" :value="type[0]">
          {{ type[1] }}
        </option>
      </select>
    </div>
    <template v-if="['image', 'video', 'file'].includes(block.type)"
      ><div class="field span-2">
        <UploadField
          v-model="block.media_url"
          :asset-id="block.media_asset_id"
          :kind="block.type"
          :label="
            block.type === 'image'
              ? 'Изображение'
              : block.type === 'video'
                ? 'Видео'
                : 'Файл'
          "
          :readonly="readonly"
          required
          :subdivision-ids="subdivisionIds"
          @uploaded="
            block.media_asset_id = $event.id;
            block.original.title = $event.title;
          "
          @busy="setBusy"
        />
      </div>
      <div class="field span-2">
        <MarkdownEditor
          :id="`${id}-caption`"
          v-model="block.caption"
          label="Подпись"
          :readonly="readonly"
          :rows="2"
          compact
          :maxlength="500"
        /></div
    ></template>
    <div
      v-else-if="block.type === 'list' || block.type === 'checklist'"
      class="field span-2"
    >
      <span
        >{{ block.type === "list" ? "Пункты списка" : "Пункты чеклиста"
        }}<span class="required-mark"> *</span></span
      >
      <div class="content-list">
        <div
          v-for="(_, index) in block.items"
          :key="index"
          class="content-list-row markdown-list-row"
        >
          <span class="muted" aria-hidden="true">{{
            block.type === "list" ? `${index + 1}.` : "□"
          }}</span
          ><MarkdownEditor
            :id="`${id}-item-${index}`"
            v-model="block.items[index]"
            :label="`Пункт ${index + 1}`"
            :readonly="readonly"
            :rows="2"
            compact
            required
          /><button
            v-if="!readonly"
            class="icon-button"
            type="button"
            :disabled="block.items.length === 1"
            :aria-label="`Удалить пункт ${index + 1}`"
            @click="block.items.splice(index, 1)"
          >
            ×
          </button>
        </div>
      </div>
      <button
        v-if="!readonly"
        class="button small"
        type="button"
        style="align-self: flex-start"
        @click="block.items.push('')"
      >
        Добавить пункт
      </button>
    </div>
    <template v-else
      ><div v-if="block.type === 'warning'" class="field span-2">
        <MarkdownEditor
          :id="`${id}-heading`"
          v-model="block.heading"
          label="Заголовок предупреждения"
          :readonly="readonly"
          :rows="2"
          compact
        />
      </div>
      <div class="field span-2">
        <MarkdownEditor
          :id="`${id}-text`"
          v-model="block.text"
          :label="
            block.type === 'quote'
              ? 'Текст цитаты'
              : block.type === 'warning'
                ? 'Важная информация'
                : 'Текст'
          "
          :readonly="readonly"
          :rows="8"
          required
        />
      </div>
      <div v-if="block.type === 'quote'" class="field span-2">
        <label :for="`${id}-author`">Автор / источник</label
        ><input
          :id="`${id}-author`"
          v-model="block.author"
          :disabled="readonly"
          class="input"
        /></div
    ></template>
  </div>
</template>
