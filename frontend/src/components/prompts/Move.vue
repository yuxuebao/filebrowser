<template>
  <div class="card floating">
    <div class="card-title">
      <h2>{{ $t("prompts.move") }}</h2>
    </div>

    <div class="card-content">
      <p>{{ $t("prompts.moveMessage") }}</p>
      <file-list
        ref="fileList"
        @update:selected="(val) => (dest = val)"
        :exclude="excludedFolders"
        tabindex="1"
      />
    </div>

    <div
      class="card-action"
      style="display: flex; align-items: center; justify-content: space-between"
    >
      <template v-if="user?.perm.create">
        <button
          class="button button--flat"
          @click="fileListRef?.createDir()"
          :aria-label="$t('sidebar.newFolder')"
          :title="$t('sidebar.newFolder')"
          style="justify-self: left"
        >
          <span>{{ $t("sidebar.newFolder") }}</span>
        </button>
      </template>
      <div>
        <button
          class="button button--flat button--grey"
          @click="closeHovers"
          :aria-label="$t('buttons.cancel')"
          :title="$t('buttons.cancel')"
          tabindex="3"
        >
          {{ $t("buttons.cancel") }}
        </button>
        <button
          id="focus-prompt"
          class="button button--flat"
          @click="move"
          :disabled="route.path === dest"
          :aria-label="$t('buttons.move')"
          :title="$t('buttons.move')"
          tabindex="2"
        >
          {{ $t("buttons.move") }}
        </button>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, inject, ref } from "vue";
import { storeToRefs } from "pinia";
import { useRoute, useRouter } from "vue-router";
import { useFileStore } from "@/stores/file";
import { useLayoutStore } from "@/stores/layout";
import { useAuthStore } from "@/stores/auth";
import FileList from "./FileList.vue";
import { files as api } from "@/api";
import buttons from "@/utils/buttons";
import * as upload from "@/utils/upload";
import { removePrefix } from "@/api/utils";

const $showError = inject<IToastError>("$showError")!;
const route = useRoute();
const router = useRouter();
const fileStore = useFileStore();
const layoutStore = useLayoutStore();
const authStore = useAuthStore();

const fileListRef = ref<InstanceType<typeof FileList> | null>(null);
const { user } = storeToRefs(authStore);
const dest = ref<string | null>(null);

const excludedFolders = computed(() => {
  const req = fileStore.req;
  if (!req) return [];
  return fileStore.selected
    .filter((idx) => req.items[idx].isDir)
    .map((idx) => req.items[idx].url);
});

const closeHovers = () => layoutStore.closeHovers();

const move = async (event: Event) => {
  event.preventDefault();
  if (!dest.value) return;

  const req = fileStore.req;
  if (!req) return;

  const items = upload.collectMoveItems(
    fileStore.selected,
    req,
    dest.value,
    false
  );

  const action = async (overwrite?: boolean, rename?: boolean) => {
    buttons.loading("move");
    await api
      .move(items, overwrite, rename)
      .then(() => {
        buttons.success("move");
        fileStore.preselect = removePrefix(items[0].to!);
        if (authStore.user?.redirectAfterCopyMove)
          router.push({ path: dest.value! });
        else fileStore.reload = true;
      })
      .catch((e) => {
        buttons.done("move");
        $showError(e);
      });
  };

  await upload.resolveCopyMoveConflicts(
    items,
    dest.value,
    () => action(false, false),
    (props) => layoutStore.showHover(props),
    closeHovers,
    { files: items }
  );
};
</script>
