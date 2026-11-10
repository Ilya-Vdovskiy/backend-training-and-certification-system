<script setup lang="ts">
import { computed, nextTick, onMounted, onUnmounted, ref } from "vue";
import { type Row } from "../api";
import MarkdownView from "./MarkdownView.vue";
import ContentPreview from "./ContentPreview.vue";
import MediaPreview from "./MediaPreview.vue";
const props = defineProps<{
  kind: "course" | "collection" | "exam";
  value: Row;
}>();
const emit = defineEmits<{ close: [] }>();
const dialog = ref<HTMLElement | null>(null),
  answers = ref<Record<number, string[]>>({}),
  checked = ref<Record<number, boolean>>({});
const name = computed(() =>
  props.kind === "course"
    ? "Просмотр курса"
    : props.kind === "exam"
      ? "Просмотр теста"
      : "Просмотр коллекции",
);
let previousFocus: HTMLElement | null = null,
  previousOverflow = "";
function close() {
  emit("close");
}
function keydown(event: KeyboardEvent) {
  if (event.key === "Escape") {
    event.preventDefault();
    event.stopImmediatePropagation();
    close();
    return;
  }
  if (event.key === "Tab") {
    const controls = Array.from(
      dialog.value?.querySelectorAll<HTMLElement>(
        'button,a[href],input,textarea,select,[tabindex="0"]',
      ) || [],
    ).filter(
      (element) =>
        !element.hasAttribute("disabled") && element.getClientRects().length,
    );
    const first = controls[0],
      last = controls.at(-1);
    if (event.shiftKey && document.activeElement === first) {
      last?.focus();
      event.preventDefault();
    } else if (!event.shiftKey && document.activeElement === last) {
      first?.focus();
      event.preventDefault();
    }
  }
}
function select(
  qi: number,
  oi: number,
  multiple: boolean,
  checkedValue: boolean,
) {
  checked.value[qi] = false;
  const current = answers.value[qi] || [];
  answers.value[qi] = multiple
    ? checkedValue
      ? [...current, String(oi)]
      : current.filter((value) => value !== String(oi))
    : [String(oi)];
}
function correct(qi: number, question: Row) {
  const selected = answers.value[qi] || [];
  return (question.options || []).every(
    (option: Row, index: number) =>
      Boolean(option.is_correct) === selected.includes(String(index)),
  );
}
onMounted(async () => {
  previousFocus = document.activeElement as HTMLElement;
  previousOverflow = document.body.style.overflow;
  document.body.style.overflow = "hidden";
  window.addEventListener("keydown", keydown, true);
  await nextTick();
  dialog.value?.querySelector<HTMLElement>("button")?.focus();
});
onUnmounted(() => {
  document.body.style.overflow = previousOverflow;
  window.removeEventListener("keydown", keydown, true);
  previousFocus?.focus();
});
</script>
<template>
  <Teleport to="body"
    ><div class="learning-preview-overlay" @click.self="close">
      <section
        ref="dialog"
        class="learning-preview"
        role="dialog"
        aria-modal="true"
        :aria-label="name"
      >
        <header class="learning-preview-head">
          <div>
            <h2>{{ name }}</h2>
            <span class="muted small"
              >Текущая версия, включая несохранённые изменения</span
            >
          </div>
          <button
            class="icon-button"
            type="button"
            aria-label="Закрыть просмотр"
            @click="close"
          >
            ×
          </button>
        </header>
        <article>
          <h1>
            {{
              value.title ||
              (kind === "course"
                ? "Новый курс"
                : kind === "exam"
                  ? "Новый тест"
                  : "Новая коллекция")
            }}
          </h1>
          <MarkdownView
            v-if="value.description || value.subtitle"
            :source="value.description || value.subtitle"
          />
          <template v-if="kind === 'course'"
            ><section
              v-for="(module, index) in value.modules || []"
              :key="index"
              class="preview-section"
            >
              <h2>{{ module.title || `Модуль ${Number(index) + 1}` }}</h2>
              <MarkdownView
                v-if="module.description"
                :source="module.description"
              /><ContentPreview
                v-for="(block, bi) in module.blocks || []"
                :key="bi"
                :block="block"
              />
              <p v-if="!module.blocks?.length" class="muted">
                Блоков пока нет.
              </p>
            </section>
            <p v-if="!value.modules?.length" class="muted">
              Модули пока не добавлены.
            </p></template
          >
          <template v-else-if="kind === 'collection'"
            ><section
              v-for="(item, index) in value.items || []"
              :key="item.id || index"
              class="preview-section"
            >
              <h2>{{ item.name || "Новый материал" }}</h2>
              <MarkdownView
                v-if="item.description"
                :source="item.description"
              /><MarkdownView
                v-if="item.instructions"
                :source="item.instructions"
              /><MarkdownView
                v-if="item.content?.text"
                :source="item.content.text"
              />
              <ol
                v-if="
                  item.content?.steps?.filter((step: unknown) => Boolean(step))
                    .length
                "
              >
                <li v-for="(step, si) in item.content.steps" :key="si">
                  <MarkdownView
                    :source="typeof step === 'string' ? step : step.text || ''"
                  />
                </li>
              </ol>
              <MediaPreview
                v-for="(attachment, ai) in item.content?.attachments || []"
                :key="attachment.media_asset_id || ai"
                :asset-id="attachment.media_asset_id || attachment.id"
                :url="attachment.url"
                :kind="attachment.kind || 'file'"
                :title="attachment.title || 'Файл'"
                :caption="attachment.caption"
              />
            </section>
            <p v-if="!value.items?.length" class="muted">
              Материалы пока не добавлены.
            </p></template
          >
          <template v-else
            ><p class="muted small">
              Проходной балл: {{ value.passing_score_percent || 0 }}%<span
                v-if="value.time_limit_minutes"
              >
                · {{ value.time_limit_minutes }} мин</span
              >
            </p>
            <section
              v-for="(question, qi) in value.questions || []"
              :key="qi"
              class="preview-section"
            >
              <h2>
                Вопрос {{ Number(qi) + 1
                }}<span class="muted small">
                  · {{ question.points || 1 }} балл.</span
                >
              </h2>
              <MarkdownView
                :source="question.question_text || 'Текст вопроса'"
              /><textarea
                v-if="question.type === 'free_text'"
                rows="4"
                :aria-label="`Ответ на вопрос ${Number(qi) + 1}`"
                placeholder="Ответ сотрудника"
              ></textarea
              ><template v-else
                ><div class="preview-answers">
                  <label
                    v-for="(option, oi) in question.options || []"
                    :key="oi"
                    class="preview-answer"
                    ><input
                      :type="
                        question.type === 'multiple_choice'
                          ? 'checkbox'
                          : 'radio'
                      "
                      :name="`preview-answer-${qi}`"
                      :checked="answers[Number(qi)]?.includes(String(oi))"
                      @change="
                        select(
                          Number(qi),
                          Number(oi),
                          question.type === 'multiple_choice',
                          ($event.target as HTMLInputElement).checked,
                        )
                      " /><MarkdownView
                      :source="
                        option.option_text || `Вариант ${Number(oi) + 1}`
                      "
                  /></label>
                </div>
                <button
                  class="button small"
                  type="button"
                  :disabled="!answers[Number(qi)]?.length"
                  @click="checked[Number(qi)] = true"
                >
                  Проверить ответ
                </button>
                <div
                  v-if="checked[Number(qi)]"
                  class="preview-feedback"
                  role="status"
                >
                  <strong>{{
                    correct(Number(qi), question)
                      ? "Верно"
                      : "Попробуйте другой ответ"
                  }}</strong
                  ><MarkdownView
                    v-if="question.explanation"
                    :source="question.explanation"
                  /></div
              ></template>
            </section>
            <p v-if="!value.questions?.length" class="muted">
              Вопросы пока не добавлены.
            </p></template
          >
        </article>
      </section>
    </div></Teleport
  >
</template>
