<script setup lang="ts">
import { onMounted, ref } from "vue";
import { RouterLink, useRoute } from "vue-router";
import { request, type Row } from "../../api";
import EmployeeState from "../../employee/EmployeeState.vue";
import MarkdownView from "../../components/MarkdownView.vue";
import MediaPreview from "../../components/MediaPreview.vue";
import LegacyDetails from "../../employee/LegacyDetails.vue";
const route = useRoute(),
  id = String(route.params.id),
  itemId = String(route.params.itemId),
  item = ref<Row>({}),
  loading = ref(true),
  error = ref("");
async function load() {
  loading.value = true;
  error.value = "";
  try {
    item.value = await request<Row>(
      `/employee/collections/${id}/items/${itemId}${route.query.version ? `?version=${route.query.version}` : ""}`,
    );
  } catch (cause) {
    error.value = (cause as Error).message;
  } finally {
    loading.value = false;
  }
}
onMounted(load);
</script>
<template>
  <div class="page-head">
    <div>
      <RouterLink
        :to="`/learn/knowledge/${id}${item.version ? `?version=${item.version}` : ''}`"
        class="link small"
        >← К коллекции</RouterLink
      >
      <h1 style="margin-top: 12px">{{ item.name || "Материал" }}</h1>
      <p v-if="item.version" class="muted">
        Версия {{ item.version }} ·
        {{
          item.acknowledged_at
            ? "Ознакомление подтверждено"
            : "Ознакомление ещё не подтверждено"
        }}
      </p>
    </div>
  </div>
  <EmployeeState :loading="loading" :error="error" @retry="load"
    ><article class="learn-content">
      <MarkdownView v-if="item.description" :source="item.description" />
      <section v-if="item.instructions" class="notice-box">
        <h2>Указания</h2>
        <MarkdownView :source="item.instructions" />
      </section>
      <MarkdownView
        v-if="
          item.content?.text || item.content?.body || item.content?.description
        "
        :source="
          item.content.text || item.content.body || item.content.description
        "
      />
      <ol v-if="item.content?.steps?.length" class="learn-section">
        <li v-for="(step, index) in item.content.steps" :key="index">
          <MarkdownView
            :source="typeof step === 'string' ? step : step.text || ''"
          />
        </li>
      </ol>
      <section
        v-for="(attachment, index) in item.content?.attachments || []"
        :key="attachment.media_asset_id || index"
        class="learn-section"
      >
        <h2>{{ attachment.title || "Файл" }}</h2>
        <MediaPreview
          :asset-id="attachment.media_asset_id || attachment.id"
          :url="attachment.url"
          :kind="attachment.kind || 'file'"
          :title="attachment.title"
          :caption="attachment.caption"
        />
      </section>
      <MediaPreview
        v-if="
          item.content?.media_asset_id && !item.content?.attachments?.length
        "
        :asset-id="item.content.media_asset_id"
        :url="item.content.url"
        :kind="item.content.kind || 'file'"
        :title="item.content.title || 'Файл'"
      /><LegacyDetails
        :value="item.content"
        :omit="[
          'text',
          'body',
          'description',
          'steps',
          'attachments',
          'media_asset_id',
          'url',
          'kind',
          'title',
        ]"
      /></article
  ></EmployeeState>
</template>
