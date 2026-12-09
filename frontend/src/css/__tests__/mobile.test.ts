import { describe, expect, it } from "vitest";
import { readFileSync } from "node:fs";
import { resolve } from "node:path";

const mobileCss = readFileSync(resolve(__dirname, "../mobile.css"), "utf8");

type Rule = {
  selector: string;
  media: string;
  declarations: Map<string, string>;
};

// Parse the production stylesheet instead of asserting on raw substrings, so
// formatting changes do not break the test and a real rule change does.
function parseCss(css: string): Rule[] {
  const rules: Rule[] = [];
  const mediaRe = /@media\s+([^{]+)\{/g;
  let match: RegExpExecArray | null;

  while ((match = mediaRe.exec(css)) !== null) {
    const media = match[1].trim();
    const start = mediaRe.lastIndex;
    let depth = 1;
    let i = start;
    while (i < css.length && depth > 0) {
      if (css[i] === "{") depth++;
      else if (css[i] === "}") depth--;
      i++;
    }
    const body = css.slice(start, i - 1);
    const ruleRe = /([^{}]+)\{([^{}]*)\}/g;
    let rm: RegExpExecArray | null;
    while ((rm = ruleRe.exec(body)) !== null) {
      const declarations = new Map<string, string>();
      for (const declaration of rm[2].split(";")) {
        const colon = declaration.indexOf(":");
        if (colon < 0) continue;
        declarations.set(
          declaration.slice(0, colon).trim(),
          declaration.slice(colon + 1).trim()
        );
      }
      rules.push({ selector: rm[1].trim(), media, declarations });
      mediaRe.lastIndex = i;
    }
  }
  return rules;
}

const rules = parseCss(mobileCss);
const find = (selector: string) =>
  rules.filter((rule) => rule.selector === selector);

describe("mobile file listing styles", () => {
  it("hides row metadata but keeps header sort controls visible", () => {
    for (const selector of [
      "#listing.list .item:not(.header) .size",
      "#listing.list .item:not(.header) .modified",
    ]) {
      const matches = find(selector);
      expect(matches.length, `missing rule ${selector}`).toBeGreaterThan(0);
      expect(matches[0].declarations.get("display")).toBe("none");
    }

    expect(
      find("#listing.list .item .size").length,
      "unscoped rule would also hide the sortable header"
    ).toBe(0);

    for (const selector of [
      "#listing.list .item.header .size",
      "#listing.list .item.header .modified",
    ]) {
      const matches = find(selector);
      expect(matches.length, `missing rule ${selector}`).toBeGreaterThan(0);
      expect(matches[0].declarations.has("width")).toBe(true);
      expect(matches[0].declarations.get("display")).not.toBe("none");
    }
  });
});
