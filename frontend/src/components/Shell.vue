<template>
  <div
    class="shell"
    :class="{ ['shell--hidden']: !showShell }"
    :style="{ height: `${shellHeight}em`, direction: 'ltr' }"
  >
    <div
      @pointerdown="startDrag()"
      @pointerup="stopDrag()"
      class="shell__divider"
      :style="shellDrag ? { background: checkTheme() } : ''"
    ></div>
    <div @click="focus" class="shell__content" ref="scrollable">
      <div v-for="(c, index) in content" :key="index" class="shell__result">
        <div class="shell__prompt">
          <i class="material-icons">chevron_right</i>
        </div>
        <pre class="shell__text">{{ c.text }}</pre>
      </div>

      <div
        class="shell__result"
        :class="{ 'shell__result--hidden': !canInput }"
      >
        <div class="shell__prompt">
          <i class="material-icons">chevron_right</i>
        </div>
        <pre
          tabindex="0"
          ref="input"
          class="shell__text"
          :contenteditable="true"
          @keydown.prevent.arrow-up="historyUp"
          @keydown.prevent.arrow-down="historyDown"
          @keypress.prevent.enter="submit"
        />
      </div>
    </div>
    <div
      @pointerup="stopDrag()"
      class="shell__overlay"
      v-show="shellDrag"
    ></div>
  </div>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from "vue";
import { storeToRefs } from "pinia";
import { useRoute } from "vue-router";
import { useFileStore } from "@/stores/file";
import { useLayoutStore } from "@/stores/layout";

import { commands } from "@/api";
import { throttle } from "lodash-es";
import { theme } from "@/utils/constants";

interface ShellResult {
  text: string;
}

const route = useRoute();
const fileStore = useFileStore();
const layoutStore = useLayoutStore();

const { showShell } = storeToRefs(layoutStore);
const path = computed(() => (fileStore.isFiles ? route.path : ""));

const content = ref<ShellResult[]>([]);
const history = ref<string[]>([]);
const historyPos = ref(0);
const canInput = ref(true);
const shellDrag = ref(false);
const shellHeight = ref(25);
const fontsize = parseFloat(
  getComputedStyle(document.documentElement).fontSize
);

const scrollable = ref<HTMLElement | null>(null);
const input = ref<HTMLElement | null>(null);

const checkTheme = () =>
  theme == "dark" ? "rgba(255, 255, 255, 0.4)" : "rgba(127, 127, 127, 0.4)";

const bounds = () => {
  const top = window.innerHeight / fontsize - 4;
  const divider = document.querySelector(
    ".shell__divider"
  ) as HTMLElement | null;
  const bottom = 2.25 + (divider?.offsetHeight ?? 0) / fontsize;
  return { top, bottom };
};

const handleDrag = throttle((event: PointerEvent) => {
  const { top, bottom } = bounds();
  const userPos = (window.innerHeight - event.clientY) / fontsize;
  if (userPos <= top && userPos >= bottom) {
    shellHeight.value = parseFloat(userPos.toFixed(2));
  }
}, 32);

const resize = throttle(() => {
  const { top, bottom } = bounds();
  if (shellHeight.value > top) shellHeight.value = top;
  else if (shellHeight.value < bottom) shellHeight.value = bottom;
}, 32);

const startDrag = () => {
  document.addEventListener("pointermove", handleDrag);
  shellDrag.value = true;
};
const stopDrag = () => {
  document.removeEventListener("pointermove", handleDrag);
  shellDrag.value = false;
};

const scroll = () => {
  if (!scrollable.value) return;
  scrollable.value.scrollTop = scrollable.value.scrollHeight;
};
const focus = () => input.value?.focus();

const historyUp = () => {
  if (historyPos.value > 0) {
    input.value!.innerText = history.value[--historyPos.value];
    focus();
  }
};
const historyDown = () => {
  if (historyPos.value >= 0 && historyPos.value < history.value.length - 1) {
    input.value!.innerText = history.value[++historyPos.value];
    focus();
  } else {
    historyPos.value = history.value.length;
    input.value!.innerText = "";
  }
};

const submit = (event: Event) => {
  const target = event.target as HTMLElement;
  const cmd = target.innerText.trim();
  if (cmd === "") return;

  if (cmd === "clear") {
    content.value = [];
    target.innerHTML = "";
    return;
  }
  if (cmd === "exit") {
    target.innerHTML = "";
    layoutStore.toggleShell();
    return;
  }

  canInput.value = false;
  target.innerHTML = "";

  const results: ShellResult = { text: `${cmd}\n\n` };
  history.value.push(cmd);
  historyPos.value = history.value.length;
  content.value.push(results);

  commands(
    path.value,
    cmd,
    (e) => {
      results.text += `${e.data}\n`;
      scroll();
    },
    () => {
      // Filter ANSI color sequences for now.
      results.text = results.text.replace(/\u001b\[[0-9;]+m/g, "").trimEnd();
      canInput.value = true;
      focus();
      scroll();
    }
  );
};

onMounted(() => window.addEventListener("resize", resize));
onBeforeUnmount(() => {
  window.removeEventListener("resize", resize);
  document.removeEventListener("pointermove", handleDrag);
});
</script>
