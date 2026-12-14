<script setup lang="ts">
import { computed, onMounted, ref } from "vue";
import { allRows, session, type Row } from "../api";
const props = withDefaults(
  defineProps<{
    modelValue: string[];
    required?: boolean;
    readonly?: boolean;
    label?: string;
    allowAll?: boolean;
  }>(),
  { required: false, label: "Подразделения", allowAll: true },
);
const emit = defineEmits<{ "update:modelValue": [value: string[]] }>();
const subdivisions = ref<Row[]>([]),
  error = ref("");
const isOwner = computed(() => session.user?.role === "owner");
const needsSelection = computed(
  () => props.required || !isOwner.value || !props.allowAll,
);
async function load() {
  try {
    subdivisions.value = await allRows("/admin/subdivisions");
  } catch (cause) {
    error.value = (cause as Error).message;
  }
}
function toggle(id: string, checked: boolean) {
  emit(
    "update:modelValue",
    checked
      ? [...props.modelValue, id]
      : props.modelValue.filter((value) => value !== id),
  );
}
onMounted(load);
</script>
<template>
  <div class="field scope-field">
    <span
      >{{ label
      }}<span v-if="needsSelection" class="required-mark"> *</span></span
    >
    <div v-if="error" class="field-error" role="alert">
      {{ error }}
      <button class="link" type="button" @click="load">Повторить</button>
    </div>
    <div class="checkbox-list">
      <label v-for="sub in subdivisions" :key="sub.id" class="inline-check"
        ><input
          type="checkbox"
          :disabled="readonly"
          :checked="modelValue.includes(sub.id)"
          @change="toggle(sub.id, ($event.target as HTMLInputElement).checked)"
        />{{ sub.name }}</label
      >
    </div>
    <small v-if="!subdivisions.length && !error" class="muted"
      >Подразделений пока нет.</small
    >
    <small v-if="isOwner && allowAll && !required" class="muted"
      >Без выбора — вся организация.</small
    >
    <input
      v-if="needsSelection && !readonly"
      class="validation-anchor"
      :value="modelValue.length ? 'selected' : ''"
      required
      tabindex="-1"
      aria-label="Выберите подразделение"
    />
  </div>
</template>
