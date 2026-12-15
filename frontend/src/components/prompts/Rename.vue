<template>
  <div class="card floating">
    <div class="card-title">
      <h2>{{ $t("prompts.rename") }}</h2>
    </div>

    <div class="card-content">
      <p>
        {{ $t("prompts.renameMessage") }} <code>{{ oldName }}</code
        >:
      </p>
      <input
        id="focus-prompt"
        class="input input--block"
        type="text"
        @keyup.enter="submit"
        v-model.trim="name"
      />
    </div>

    <div class="card-action">
      <button
        class="button button--flat button--grey"
        @click="closeHovers"
        :aria-label="$t('buttons.cancel')"
        :title="$t('buttons.cancel')"
      >
        {{ $t("buttons.cancel") }}
      </button>
      <button
        @click="submit"
        class="button button--flat"
        type="submit"
        :aria-label="$t('buttons.rename')"
        :title="$t('buttons.rename')"
        :disabled="name === '' || name === oldName"
      >
        {{ $t("buttons.rename") }}
      </button>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, inject, onActivated, ref } from "vue";
import { storeToRefs } from "pinia";
import { useRouter } from "vue-router";
import { useFileStore } from "@/stores/file";
import { useLayoutStore } from "@/stores/layout";
import url from "@/utils/url";
import { files as api } from "@/api";
import { removePrefix } from "@/api/utils";

const $showError = inject<IToastError>("$showError")!;
const router = useRouter();
const fileStore = useFileStore();
const layoutStore = useLayoutStore();

const { isFiles, req, selected, selectedCount } = storeToRefs(fileStore);

const oldName = computed(() => {
  const current = req.value;
  if (!current) return "";
  if (!isFiles.value) return current.name;
  if (selectedCount.value !== 1) return "";
  return current.items[selected.value[0]]?.name ?? "";
});

const name = ref(oldName.value);
onActivated(() => {
  name.value = oldName.value;
});

const closeHovers = () => layoutStore.closeHovers();

const submit = async () => {
  if (name.value === "" || name.value === oldName.value) return;

  const current = req.value;
  if (!current) return;

  const oldLink = !isFiles.value
    ? current.url
    : current.items[selected.value[0]].url;
  const newLink =
    url.removeLastDir(oldLink) + "/" + encodeURIComponent(name.value);

  try {
    await api.move([{ from: oldLink, to: newLink }]);
    if (!isFiles.value) {
      router.push({ path: newLink });
      return;
    }
    fileStore.preselect = removePrefix(newLink);
    fileStore.reload = true;
  } catch (e) {
    $showError(e);
  }

  closeHovers();
};
</script>
