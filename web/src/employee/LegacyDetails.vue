<script setup lang="ts">
import { computed } from "vue";
import MarkdownView from "../components/MarkdownView.vue";
import { type Row } from "../api";
const props = withDefaults(
  defineProps<{ value: unknown; depth?: number; omit?: string[] }>(),
  { depth: 0, omit: () => [] },
);
const fields = computed(() =>
  props.value && typeof props.value === "object" && !Array.isArray(props.value)
    ? Object.entries(props.value as Row).filter(
        ([key, value]) =>
          !props.omit.includes(key) && value != null && value !== "",
      )
    : [],
);
function label(key: string) {
  return (
    (
      {
        ingredients: "Состав",
        preparation: "Подготовка",
        cooking: "Приготовление",
        serving: "Подача",
        equipment: "Оборудование",
        temperature: "Температура",
        weight: "Вес",
        volume: "Объём",
        unit: "Единица",
        name: "Название",
        amount: "Количество",
        quantity: "Количество",
        notes: "Примечания",
        instructions: "Указания",
        steps: "Шаги",
        text: "Текст",
        description: "Описание",
        title: "Заголовок",
        items: "Пункты",
        author: "Автор",
        caption: "Подпись",
      } as Record<string, string>
    )[key] ||
    key.replace(/_/g, " ").replace(/^./, (letter) => letter.toUpperCase())
  );
}
</script>
<template>
  <div v-if="depth < 10" class="learn-legacy-details">
    <template v-if="Array.isArray(value)"
      ><ul>
        <li v-for="(entry, index) in value" :key="index">
          <LegacyDetails
            v-if="entry && typeof entry === 'object'"
            :value="entry"
            :depth="depth + 1"
          /><MarkdownView v-else :source="String(entry ?? '')" />
        </li></ul></template
    ><template v-else-if="fields.length"
      ><section
        v-for="[key, entry] in fields"
        :key="key"
        class="learn-legacy-field"
      >
        <h3>{{ label(key) }}</h3>
        <LegacyDetails
          v-if="entry && typeof entry === 'object'"
          :value="entry"
          :depth="depth + 1"
        /><MarkdownView v-else :source="String(entry)" /></section></template
    ><MarkdownView
      v-else-if="value != null && typeof value !== 'object'"
      :source="String(value)"
    />
  </div>
</template>
