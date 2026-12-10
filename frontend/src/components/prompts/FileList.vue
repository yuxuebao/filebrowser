<template>
  <div>
    <ul class="file-list">
      <li
        @click="itemClick"
        @touchstart="touchstart"
        @dblclick="next"
        role="button"
        tabindex="0"
        :aria-label="item.name"
        :aria-selected="selected == item.url"
        :key="item.name"
        v-for="item in items"
        :data-url="item.url"
      >
        {{ item.name }}
      </li>
    </ul>

    <p>
      {{ $t("prompts.currentlyNavigating") }} <code>{{ nav }}</code
      >.
    </p>
  </div>
</template>

<script setup lang="ts">
import { computed, inject, onMounted, onUnmounted, ref } from "vue";
import { useRoute } from "vue-router";
import { useAuthStore } from "@/stores/auth";
import { useFileStore } from "@/stores/file";
import { useLayoutStore } from "@/stores/layout";

import url from "@/utils/url";
import { files } from "@/api";
import { StatusError } from "@/api/utils";

interface DirEntry {
  name: string;
  url: string;
}

const props = withDefaults(
  defineProps<{ exclude?: string[] }>(),
  { exclude: () => [] }
);
const emit = defineEmits<{
  (e: "update:selected", value: string | null): void;
}>();

const $showError = inject<IToastError>("$showError")!;
const route = useRoute();
const authStore = useAuthStore();
const fileStore = useFileStore();
const layoutStore = useLayoutStore();

const items = ref<DirEntry[]>([]);
const touches = ref({ id: "", count: 0 });
const selected = ref<string | null>(null);
const current = ref(window.location.pathname);
let nextAbortController = new AbortController();

const nav = computed(() => decodeURIComponent(current.value));

const abortOngoingNext = () => nextAbortController.abort();

const fillOptions = (req: Resource) => {
  current.value = req.url;
  items.value = [];
  emit("update:selected", current.value);

  // Offer a parent-directory entry unless already at the files root.
  if (req.url !== "/files/") {
    items.value.push({
      name: "..",
      url: url.removeLastDir(req.url) + "/",
    });
  }
  if (req.items === null) return;

  for (const item of req.items) {
    if (!item.isDir) continue;
    if (props.exclude?.includes(item.url)) continue;
    items.value.push({ name: item.name, url: item.url });
  }
};

const next = (event: Event) => {
  const uri = (event.currentTarget as HTMLElement).dataset.url!;
  abortOngoingNext();
  nextAbortController = new AbortController();
  files
    .fetch(uri, nextAbortController.signal)
    .then(fillOptions)
    .catch((e) => {
      if (e instanceof StatusError && e.is_canceled) return;
      $showError(e);
    });
};

const touchstart = (event: Event) => {
  const target = (event.currentTarget as HTMLElement).dataset.url!;
  setTimeout(() => {
    touches.value.count = 0;
  }, 300);

  if (touches.value.id !== target) {
    touches.value.id = target;
    touches.value.count = 1;
    return;
  }
  touches.value.count++;
  if (touches.value.count > 1) next(event);
};

const select = (event: Event) => {
  const target = (event.currentTarget as HTMLElement).dataset.url!;
  if (selected.value === target) {
    selected.value = null;
    emit("update:selected", current.value);
    return;
  }
  selected.value = target;
  emit("update:selected", selected.value);
};

const itemClick = (event: Event) => {
  if (authStore.user?.singleClick) next(event);
  else select(event);
};

const createDir = async () => {
  layoutStore.showHover({
    prompt: "newDir",
    confirm: (newUrl: string) => {
      const paths = newUrl.split("/");
      items.value.push({ name: paths[paths.length - 2], url: newUrl });
    },
    props: {
      redirect: false,
      base: current.value === route.path ? null : current.value,
    },
  });
};

onMounted(() => fillOptions(fileStore.req!));
onUnmounted(abortOngoingNext);

// Exposed so the Copy/Move prompts can trigger "new folder" via template ref.
defineExpose({ createDir });
</script>
