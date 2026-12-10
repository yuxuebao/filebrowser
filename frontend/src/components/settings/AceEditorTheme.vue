<template>
  <select
    name="selectAceEditorTheme"
    v-on:change="change"
    :value="aceEditorTheme"
  >
    <option v-for="theme in themes" :value="theme.theme" :key="theme.theme">
      {{ theme.name }}
    </option>
  </select>
</template>

<script setup lang="ts">
import { onMounted, ref, type SelectHTMLAttributes } from "vue";

defineProps<{
  aceEditorTheme: string;
}>();

const emit = defineEmits<{
  (e: "update:aceEditorTheme", val: string | null): void;
}>();

type AceTheme = { theme: string; name: string };
type AceApi = { require: (module: string) => { themes?: AceTheme[] } };

// The theme list lives in ace's own registry: ext-themelist is an AMD/CJS module
// whose exports are only filled when ace.define's factory runs, so an ESM named
// import observes an empty object. Both parts are loaded on demand and in order;
// a static import would let the bundler split them across chunks and evaluate
// the list before the core exists.
const themes = ref<AceTheme[]>([]);

onMounted(async () => {
  const aceModule = (await import("ace-builds")) as unknown as {
    default?: AceApi;
  };
  await import("ace-builds/src-noconflict/ext-themelist");
  const ace = aceModule.default;
  themes.value = ace?.require("ace/ext/themelist")?.themes ?? [];
});

const change = (event: Event) => {
  emit("update:aceEditorTheme", (event.target as SelectHTMLAttributes)?.value);
};
</script>
