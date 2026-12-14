<script setup lang="ts">
import { computed, nextTick, ref } from "vue";
import { request } from "../api";
import { vModalFocus } from "../modalFocus";

type Invitation = {
  last_name: string;
  first_name: string;
  login: string;
  accept_path: string;
};

type ImportReport = {
  valid: boolean;
  dry_run: boolean;
  count: number;
  imported: number;
  errors: { row: number; message: string }[];
  confirmation?: string;
  invitations?: Invitation[];
};

const emit = defineEmits<{
  close: [];
  imported: [count: number];
}>();

const csv = ref("");
const report = ref<ImportReport | null>(null);
const busy = ref<"reading" | "checking" | "importing" | null>(null);
const error = ref("");
const action = ref<HTMLButtonElement | null>(null);
const confirmation = computed(() =>
  report.value?.valid && report.value.dry_run ? report.value.confirmation : undefined,
);
const invitations = computed(() => report.value?.invitations ?? []);

function close() {
  if (!busy.value) emit("close");
}

async function readFile(event: Event) {
  const input = event.target as HTMLInputElement;
  const file = input.files?.[0];
  csv.value = "";
  report.value = null;
  error.value = "";
  if (!file) return;
  if (!file.size || file.size > 512 * 1024) {
    error.value = "Выберите непустой CSV-файл размером до 512 КБ.";
    input.value = "";
    return;
  }
  busy.value = "reading";
  try {
    csv.value = new TextDecoder("utf-8", { fatal: true }).decode(await file.arrayBuffer());
  } catch {
    error.value = "Не удалось прочитать файл. Сохраните его как CSV UTF-8 и повторите.";
    input.value = "";
  } finally {
    busy.value = null;
  }
}

function csvCell(value: string) {
  const safe = /^[=+\-@]/.test(value.trimStart()) ? "'" + value : value;
  return `"${safe.replaceAll('"', '""')}"`;
}

function downloadInvitations() {
  const lines = ["Фамилия;Имя;Логин;Ссылка для установки пароля"];
  for (const invitation of invitations.value) {
    lines.push(
      [
        invitation.last_name,
        invitation.first_name,
        invitation.login,
        new URL(invitation.accept_path, window.location.origin).href,
      ].map(csvCell).join(";"),
    );
  }
  const file = new Blob(["\ufeff" + lines.join("\r\n") + "\r\n"], {
    type: "text/csv;charset=utf-8",
  });
  const url = URL.createObjectURL(file);
  const link = document.createElement("a");
  link.href = url;
  link.download = "приглашения-сотрудников.csv";
  link.click();
  setTimeout(() => URL.revokeObjectURL(url), 1000);
}

async function submit() {
  if (busy.value || !csv.value || invitations.value.length) return;
  const token = confirmation.value;
  busy.value = token ? "importing" : "checking";
  error.value = "";
  try {
    report.value = await request<ImportReport>("/admin/onboarding/import", {
      method: "POST",
      body: { csv: csv.value, dry_run: !token, ...(token && { confirmation: token }) },
    });
    if (report.value.imported > 0) {
      csv.value = "";
      emit("imported", report.value.imported);
      if (invitations.value.length) downloadInvitations();
    }
  } catch (cause) {
    error.value = (cause as Error).message;
  } finally {
    busy.value = null;
    await nextTick();
    action.value?.focus();
  }
}
</script>

<template>
  <div class="side-panel" @click.self="close">
    <section
      v-modal-focus="close"
      class="side-panel-content"
      role="dialog"
      aria-modal="true"
      aria-labelledby="employee-import-title"
    >
      <header class="side-panel-head">
        <h2 id="employee-import-title">Импорт из файла</h2>
        <button class="icon-button" aria-label="Закрыть" :disabled="!!busy" @click="close">
          ×
        </button>
      </header>

      <div v-if="report?.imported" class="stack">
        <div class="notice-box success-box" role="status">
          Добавлено сотрудников — {{ report.imported }}.
        </div>
        <p>Передайте каждому сотруднику его логин и ссылку из файла. Ссылки действуют 72 часа.</p>
        <div class="page-actions">
          <button ref="action" class="button primary" @click="downloadInvitations">
            Скачать файл с приглашениями
          </button>
          <button class="button" @click="close">Готово</button>
        </div>
      </div>

      <div v-else class="stack">
        <div>
          <a class="button" href="/api/v1/admin/onboarding/import-template.csv" download>
            Скачать шаблон CSV
          </a>
        </div>
        <div class="field">
          <label for="employee-import-file">Заполненный файл</label>
          <input
            id="employee-import-file"
            class="input"
            type="file"
            accept=".csv,text/csv"
            :disabled="!!busy"
            aria-describedby="employee-import-format employee-import-required"
            @change="readFile"
          />
          <small id="employee-import-format" class="muted">
            CSV UTF-8, до 500 сотрудников и 512 КБ.
          </small>
          <small id="employee-import-required" class="muted">
            Заполните фамилию, имя, должность и название подразделения.
            Остальные поля необязательны. Дата найма — ДД.ММ.ГГГГ или ГГГГ-ММ-ДД.
          </small>
        </div>

        <p v-if="error" class="error-box" role="alert">{{ error }}</p>
        <div v-if="report && !report.valid" class="error-box" role="alert">
          <p>Исправьте ошибки в файле и загрузите его снова.</p>
          <ul class="import-errors">
            <li v-for="(item, index) in report.errors" :key="index">
              <strong v-if="item.row">Строка {{ item.row }}. </strong>{{ item.message }}
            </li>
          </ul>
        </div>
        <p v-if="confirmation" class="notice-box" role="status">
          Готово к импорту — {{ report?.count }}. После подтверждения скачается файл с логинами и ссылками.
        </p>
        <div class="page-actions">
          <button ref="action" class="button primary" :disabled="!!busy || !csv" @click="submit">
            {{
              busy === "reading" ? "Читаем файл…"
                : busy === "checking" ? "Проверяем файл…"
                : busy === "importing" ? "Импортируем…"
                : confirmation ? `Импортировать ${report?.count}`
                : "Проверить файл"
            }}
          </button>
          <button class="button" :disabled="!!busy" @click="close">Отмена</button>
        </div>
      </div>
    </section>
  </div>
</template>

<style scoped>
.side-panel-head {
  align-items: center;
}
.side-panel-head h2 {
  margin: 0;
  font-size: 22px;
}
.stack > .notice-box,
.stack > .error-box,
.stack > p,
.error-box p {
  margin: 0;
}
.import-errors {
  max-height: 220px;
  overflow: auto;
  margin: 8px 0 0;
  padding-left: 20px;
  overflow-wrap: anywhere;
}
.import-errors li + li {
  margin-top: 6px;
}
@media (max-width: 640px) {
  .button,
  .page-actions .button,
  .icon-button {
    min-height: 44px;
  }
}
</style>
