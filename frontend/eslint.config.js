import pluginVue from "eslint-plugin-vue";
import {
  defineConfigWithVueTs,
  vueTsConfigs,
} from "@vue/eslint-config-typescript";
import prettierConfig from "@vue/eslint-config-prettier";

export default defineConfigWithVueTs(
  {
    name: "app/files-to-lint",
    files: ["**/*.{ts,mts,tsx,vue}"],
  },
  {
    name: "app/files-to-ignore",
    ignores: ["**/dist/**", "**/dist-ssr/**", "**/coverage/**"],
  },
  pluginVue.configs["flat/essential"],
  vueTsConfigs.recommended,
  prettierConfig,
  {
    rules: {
      // Note: you must disable the base rule as it can report incorrect errors
      "@typescript-eslint/no-unused-expressions": "off",
      // No longer blanket-disabled: the core API/types layer is `any`-free.
      // Remaining cases in legacy components are tracked as warn-level debt;
      // raise to "error" once those files are migrated.
      "@typescript-eslint/no-explicit-any": "warn",
      // All SFCs now use <script setup lang="ts">; keep the rule active.
      "vue/block-lang": [
        "warn",
        { script: { lang: "ts" }, template: { lang: "html" } },
      ],
      "vue/multi-word-component-names": "off",
      "vue/no-mutating-props": [
        "error",
        {
          shallowOnly: true,
        },
      ],
    },
  }
);
