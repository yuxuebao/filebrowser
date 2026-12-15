<template>
  <div class="card floating">
    <div class="card-content">
      <p v-if="!isListing || selectedCount === 1">
        {{ $t("prompts.deleteMessageSingle") }}
      </p>
      <p v-else>
        {{ $t("prompts.deleteMessageMultiple", { count: selectedCount }) }}
      </p>
    </div>
    <div class="card-action">
      <button
        @click="closeHovers"
        class="button button--flat button--grey"
        :aria-label="$t('buttons.cancel')"
        :title="$t('buttons.cancel')"
        tabindex="2"
      >
        {{ $t("buttons.cancel") }}
      </button>
      <button
        id="focus-prompt"
        @click="submit"
        class="button button--flat button--red"
        :aria-label="$t('buttons.delete')"
        :title="$t('buttons.delete')"
        tabindex="1"
      >
        {{ $t("buttons.delete") }}
      </button>
    </div>
  </div>
</template>

<script setup lang="ts">
import { inject } from "vue";
import { storeToRefs } from "pinia";
import { useRoute } from "vue-router";
import { files as api } from "@/api";
import buttons from "@/utils/buttons";
import { useFileStore } from "@/stores/file";
import { useLayoutStore } from "@/stores/layout";

const $showError = inject<IToastError>("$showError")!;
const route = useRoute();
const fileStore = useFileStore();
const layoutStore = useLayoutStore();

const {
  isFiles: isListing,
  selectedCount,
  selected,
  req,
} = storeToRefs(fileStore);
const closeHovers = () => layoutStore.closeHovers();

const submit = async () => {
  buttons.loading("delete");

  try {
    if (!isListing.value) {
      await api.remove(route.path);
      buttons.success("delete");
      layoutStore.currentPrompt?.confirm?.();
      closeHovers();
      return;
    }

    closeHovers();
    if (selectedCount.value === 0) return;

    const current = req.value;
    if (!current) return;

    const promises = [];
    for (const index of selected.value) {
      promises.push(api.remove(current.items[index].url));
    }
    await Promise.all(promises);
    buttons.success("delete");

    // Keep the selection near the first removed item. The original code
    // passed the array to Math.min without spreading it; spread it here.
    const nearbyItem =
      current.items[Math.max(0, Math.min(...selected.value) - 1)];
    fileStore.preselect = nearbyItem?.path;
    fileStore.reload = true;
  } catch (e) {
    buttons.done("delete");
    $showError(e);
    if (isListing.value) fileStore.reload = true;
  }
};
</script>
