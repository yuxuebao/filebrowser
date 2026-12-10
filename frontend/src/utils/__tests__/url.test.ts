import { describe, expect, it } from "vitest";
import { encodePath, encodeRFC5987ValueChars, removeLastDir } from "../url";

describe("url utilities", () => {
  it("removeLastDir drops the last path segment", () => {
    expect(removeLastDir("/a/b/c")).toBe("/a/b");
    expect(removeLastDir("/a/b/")).toBe("/a");
    expect(removeLastDir("/")).toBe("");
    expect(removeLastDir("plain")).toBe("");
  });

  it("encodePath encodes each segment while preserving separators", () => {
    expect(encodePath("/a b/c+d/e")).toBe("/a%20b/c%2Bd/e");
    expect(encodePath("a/b?c")).toBe("a/b%3Fc");
  });

  it("encodeRFC5987ValueChars escapes RFC3986-reserved chars and keeps readable ones", () => {
    expect(encodeRFC5987ValueChars("a b'()*|`^")).toBe("a%20b%27%28%29%2A|`^");
    expect(encodeRFC5987ValueChars("naïve.txt")).toBe("na%C3%AFve.txt");
  });
});
