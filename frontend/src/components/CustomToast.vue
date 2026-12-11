<template>
  <div class="t-container">
    <span>{{ message }}</span>
    <button v-if="isReport" class="action" @click.stop="clicked">
      {{ reportText }}
    </button>
  </div>
</template>

<script setup lang="ts">
import { computed } from "vue";
import i18n from "@/i18n";
import { repoURL } from "@/utils/constants";

defineProps<{
  message: string;
  isReport?: boolean;
}>();

// vue-toastification mounts its container as a standalone Vue app that never
// installs i18n, so useI18n() throws NOT_INSTALLED here and the whole custom
// toast body fails to render — only the library's own icon survives. Read the
// module-level singleton instead: it works outside the app's provide chain and
// stays reactive when the language changes.
const reportText = computed(() => i18n.global.t("buttons.reportIssue"));

const clicked = () => {
  // This fork has no issue templates, so /issues/new/choose 404s. Open the
  // plain composer, which works with or without templates configured.
  window.open(`${repoURL}/issues/new`);
};
</script>

<style scoped>
.t-container {
  width: 100%;
  padding: 5px 0;
  display: flex;
  justify-content: space-between;
  align-items: center;
}
.action {
  text-align: center;
  height: 40px;
  padding: 0 10px;
  margin-left: 20px;
  border-radius: 5px;
  color: white;
  cursor: pointer;
  border: thin solid currentColor;
}

html[dir="rtl"] .action {
  margin-left: initial;
  margin-right: 20px;
}
</style>
