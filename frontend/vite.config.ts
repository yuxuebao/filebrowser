import path from "node:path";
import { defineConfig } from "vitest/config";
import vue from "@vitejs/plugin-vue";
import VueI18nPlugin from "@intlify/unplugin-vue-i18n/vite";
import { compression } from "vite-plugin-compression2";

const plugins = [
  vue(),
  VueI18nPlugin({
    include: [path.resolve(__dirname, "./src/i18n/**/*.json")],
  }),
  // Both bundles get a gzip sidecar. http/static.go serves `<path>.gz` for .js
  // and FileServer picks up the sidecar for the rest, so skipping css here just
  // shipped ~66kB of uncompressed stylesheet on every first load.
  compression({ include: /\.(js|css)$/, deleteOriginalAssets: false }),
];

const resolve = {
  alias: {
    // vue: "@vue/compat",
    "@/": `${path.resolve(__dirname, "src")}/`,
  },
};

const test = {
  environment: "node" as const,
  include: ["src/**/*.{test,spec}.ts"],
  clearMocks: true,
  coverage: {
    provider: "v8" as const,
    reporter: ["text", "lcov", "json-summary"],
    include: ["src/**/*.ts", "src/**/*.vue"],
    // Baseline floor: raise these as more modules gain tests.
    thresholds: { lines: 9, functions: 7, branches: 5, statements: 9 },
  },
};

// https://vitejs.dev/config/
export default defineConfig(({ command }) => {
  if (command === "serve") {
    return {
      plugins,
      resolve,
      test,
      server: {
        proxy: {
          "/api/command": {
            target: "ws://127.0.0.1:8080",
            ws: true,
          },
          "/api": "http://127.0.0.1:8080",
        },
      },
    };
  } else {
    // command === 'build'
    return {
      plugins,
      resolve,
      test,
      base: "",
      build: {
        rollupOptions: {
          input: {
            index: path.resolve(__dirname, "./public/index.html"),
          },
          output: {
            manualChunks: (id) => {
              // bundle dayjs files in a single chunk
              // this avoids having small files for each locale
              if (id.includes("dayjs/")) {
                return "dayjs";
              }
              // Locale JSON files are dynamic imports, so each one is its own
              // chunk and only the active language is downloaded (see
              // src/i18n/index.ts).
            },
            chunkFileNames: (chunk) =>
              // go:embed silently skips files whose names begin with "." or
              // "_", and the intlify plugin names its message chunks
              // "_intlify-i18n-<n>". Stripping the prefix keeps every chunk in
              // the packaged binary instead of 404ing at runtime.
              `assets/${chunk.name.replace(/^[._]+/, "")}-[hash].js`,
          },
        },
      },
      experimental: {
        renderBuiltUrl(filename, { hostType }) {
          if (hostType === "js") {
            return { runtime: `window.__prependStaticUrl("${filename}")` };
          } else if (hostType === "html") {
            return `[{[ .StaticURL ]}]/${filename}`;
          } else {
            return { relative: true };
          }
        },
      },
    };
  }
});
