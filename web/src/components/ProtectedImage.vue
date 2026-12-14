<script setup lang="ts">
import { onUnmounted, ref, watch } from "vue";
import { protectedFile } from "../api";
const props = defineProps<{ value: string; alt: string }>();
const src = ref("");
let version = 0;
function revoke() {
  if (src.value) URL.revokeObjectURL(src.value);
  src.value = "";
}
watch(
  () => props.value,
  async (value) => {
    const current = ++version;
    revoke();
    if (!value) return;
    try {
      const blob = await protectedFile(value);
      if (current === version) src.value = URL.createObjectURL(blob);
    } catch {}
  },
  { immediate: true },
);
onUnmounted(() => {
  version++;
  revoke();
});
</script>
<template>
  <img v-if="src" :src="src" :alt="alt" class="employee-photo" />
</template>
