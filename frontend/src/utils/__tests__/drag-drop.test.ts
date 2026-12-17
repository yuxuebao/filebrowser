import { describe, expect, it } from "vitest";
import { isExternalFileDrop } from "../dragDrop";

function dropData(overrides: {
  files?: unknown[];
  items?: Array<{ kind: string }>;
  types?: string[];
}): DataTransfer {
  return {
    files: overrides.files ?? [],
    items: overrides.items ?? [],
    types: overrides.types ?? [],
  } as unknown as DataTransfer;
}

describe("isExternalFileDrop", () => {
  it("recognizes a flat file drop", () => {
    expect(
      isExternalFileDrop(dropData({ files: [new File(["a"], "a.txt")] }))
    ).toBe(true);
  });

  it("recognizes a folder-only drop when files is empty", () => {
    // Firefox reports an empty dataTransfer.files for dropped directories.
    expect(
      isExternalFileDrop(
        dropData({
          files: [],
          items: [{ kind: "file" }],
          types: ["Files"],
        })
      )
    ).toBe(true);
  });

  it("recognizes a drop that only advertises the Files type", () => {
    expect(isExternalFileDrop(dropData({ types: ["Files"] }))).toBe(true);
  });

  it("returns false for an internal listing drag", () => {
    expect(
      isExternalFileDrop(
        dropData({
          files: [],
          items: [],
          types: ["text/plain", "text/html"],
        })
      )
    ).toBe(false);
  });

  it("returns false for missing dataTransfer", () => {
    expect(isExternalFileDrop(null)).toBe(false);
    expect(isExternalFileDrop(undefined)).toBe(false);
  });
});
