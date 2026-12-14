<script setup lang="ts">
import { computed } from "vue";
import type { Row } from "../api";
import { materialBlocks, materialContentKeys } from "../content";
import LegacyDetails from "../employee/LegacyDetails.vue";
import ContentPreview from "./ContentPreview.vue";
import MarkdownView from "./MarkdownView.vue";

const props = defineProps<{ item: Row }>();
const blocks = computed(() => materialBlocks(props.item.content || {}));
</script>

<template>
  <MarkdownView v-if="item.description" :source="item.description" />
  <section v-if="item.instructions" class="notice-box">
    <h3>Указания</h3>
    <MarkdownView :source="item.instructions" />
  </section>
  <ContentPreview v-for="block in blocks" :key="block.key" :block="block" />
  <LegacyDetails
    :value="item.content"
    :omit="materialContentKeys"
  />
</template>
