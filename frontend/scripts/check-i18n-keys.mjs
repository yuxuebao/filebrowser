// Ensure every locale has exactly the same flat key set as en.json.
// Missing keys render as raw translation IDs at runtime, so fail CI on drift.
import { readFileSync, readdirSync } from "node:fs";
import { join } from "node:path";
import { fileURLToPath } from "node:url";

// fileURLToPath, not URL.pathname: on Windows pathname yields "/D:/Work/..."
// with a leading slash, which join() then appends to the drive root and turns
// into "D:\D:\Work\...".
const dir = fileURLToPath(new URL("../src/i18n/", import.meta.url));
const flatten = (obj, prefix = "") =>
  Object.entries(obj).flatMap(([key, value]) => {
    const path = prefix ? `${prefix}.${key}` : key;
    return value && typeof value === "object" && !Array.isArray(value)
      ? flatten(value, path)
      : [path];
  });

const read = (name) => JSON.parse(readFileSync(join(dir, name), "utf8"));
const enKeys = new Set(flatten(read("en.json")));

let failed = false;
for (const name of readdirSync(dir).filter((f) => f.endsWith(".json") && f !== "en.json")) {
  const keys = new Set(flatten(read(name)));
  const missing = [...enKeys].filter((k) => !keys.has(k));
  const extra = [...keys].filter((k) => !enKeys.has(k));
  if (missing.length || extra.length) {
    failed = true;
    console.error(`${name}: missing=[${missing.join(", ")}] extra=[${extra.join(", ")}]`);
  }
}
if (failed) process.exit(1);
console.log(`i18n key parity OK (${enKeys.size} keys across all locales)`);
