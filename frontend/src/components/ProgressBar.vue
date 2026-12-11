<!-- This component taken directly from vue-simple-progress
since it didnt support Vue 3 but the component itself does
https://raw.githubusercontent.com/dzwillia/vue-simple-progress/master/src/components/Progress.vue -->
<template>
  <div>
    <div
      class="vue-simple-progress-text"
      :style="text_style"
      v-if="text.length > 0 && textPosition == 'top'"
    >
      {{ text }}
    </div>
    <div class="vue-simple-progress" :style="progress_style">
      <div
        class="vue-simple-progress-text"
        :style="text_style"
        v-if="text.length > 0 && textPosition == 'middle'"
      >
        {{ text }}
      </div>
      <div
        style="position: relative; left: -9999px"
        :style="text_style"
        v-if="text.length > 0 && textPosition == 'inside'"
      >
        {{ text }}
      </div>
      <div class="vue-simple-progress-bar" :style="bar_style">
        <div
          :style="text_style"
          v-if="text.length > 0 && textPosition == 'inside'"
        >
          {{ text }}
        </div>
      </div>
    </div>
    <div
      class="vue-simple-progress-text"
      :style="text_style"
      v-if="text.length > 0 && textPosition == 'bottom'"
    >
      {{ text }}
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed } from "vue";

// Ported from vue-simple-progress, which had no Vue 3 release:
// https://github.com/dzwillia/vue-simple-progress
const props = withDefaults(
  defineProps<{
    val?: number;
    max?: number;
    /** Either a pixel number or one of the named sizes below. */
    size?: number | string;
    bgColor?: string;
    barColor?: string;
    barTransition?: string;
    barBorderRadius?: number;
    spacing?: number;
    text?: string;
    textAlign?: string;
    textPosition?: string;
    fontSize?: number;
    textFgColor?: string;
  }>(),
  {
    val: 0,
    max: 100,
    size: 3,
    bgColor: "#eee",
    barColor: "#2196f3", // match .blue color to Material Design's 'Blue 500'
    barTransition: "all 0.5s ease",
    barBorderRadius: 0,
    spacing: 4,
    text: "",
    textAlign: "center",
    textPosition: "bottom",
    fontSize: 13,
    textFgColor: "#222",
  }
);

const isNumber = (n: number | string) =>
  !isNaN(parseFloat(String(n))) && Number.isFinite(Number(n));

// Template aliases keep the original kebab-case prop names readable there.
const text = computed(() => props.text);
const textPosition = computed(() => props.textPosition);

const pct = computed(() => {
  const raw = (props.val / props.max) * 100;
  return Math.min(Number(raw.toFixed(2)), props.max);
});

const size_px = computed(() => {
  switch (props.size) {
    case "tiny":
      return 2;
    case "small":
      return 4;
    case "medium":
      return 8;
    case "large":
      return 12;
    case "big":
      return 16;
    case "huge":
      return 32;
    case "massive":
      return 64;
  }

  return isNumber(props.size) ? Number(props.size) : 32;
});

const text_padding = computed(() => {
  switch (props.size) {
    case "tiny":
    case "small":
    case "medium":
    case "large":
    case "big":
    case "huge":
    case "massive":
      return Math.min(Math.max(Math.ceil(size_px.value / 8), 3), 12);
  }

  return isNumber(props.spacing) ? props.spacing : 4;
});

const text_font_size = computed(() => {
  switch (props.size) {
    case "tiny":
    case "small":
    case "medium":
    case "large":
    case "big":
    case "huge":
    case "massive":
      return Math.min(Math.max(Math.ceil(size_px.value * 1.4), 11), 32);
  }

  return isNumber(props.fontSize) ? props.fontSize : 13;
});

const progress_style = computed(() => {
  const style: Record<string, string | number> = {
    background: props.bgColor,
  };

  if (textPosition.value == "middle" || textPosition.value == "inside") {
    style["position"] = "relative";
    style["min-height"] = size_px.value + "px";
    style["z-index"] = "-2";
  }

  if (props.barBorderRadius > 0) {
    style["border-radius"] = props.barBorderRadius + "px";
  }

  return style;
});

const bar_style = computed(() => {
  const style: Record<string, string | number> = {
    background: props.barColor,
    width: pct.value + "%",
    height: size_px.value + "px",
    transition: props.barTransition,
  };

  if (props.barBorderRadius > 0) {
    style["border-radius"] = props.barBorderRadius + "px";
  }

  if (textPosition.value == "middle" || textPosition.value == "inside") {
    style["position"] = "absolute";
    style["top"] = "0";
    style["height"] = "100%";
    style["min-height"] = size_px.value + "px";
    style["z-index"] = "-1";
  }

  return style;
});

const text_style = computed(() => {
  const style: Record<string, string | number> = {
    color: props.textFgColor,
    "font-size": text_font_size.value + "px",
    "text-align": props.textAlign,
  };

  if (
    textPosition.value == "top" ||
    textPosition.value == "middle" ||
    textPosition.value == "inside"
  )
    style["padding-bottom"] = text_padding.value + "px";
  if (
    textPosition.value == "bottom" ||
    textPosition.value == "middle" ||
    textPosition.value == "inside"
  )
    style["padding-top"] = text_padding.value + "px";

  return style;
});
</script>
