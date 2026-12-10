import { describe, expect, it, vi } from "vitest";

// api/index.ts pulls in commands.ts, which reads window at module load.
vi.hoisted(() => {
  if (!("window" in globalThis)) {
    (globalThis as Record<string, unknown>).window = {
      location: {
        protocol: "https:",
        origin: "https://example.com",
        pathname: "/",
        search: "",
        hash: "",
        host: "example.com",
      },
    };
  }
});

// The api barrel pulls in commands/upload/router with DOM side effects. Stub
// the barrel with only files.ts so the URL builders can be tested directly.
vi.mock("../utils", () => ({
  fetchURL: vi.fn(),
  createURL: (
    endpoint: string,
    params: Record<string, string | number> = {}
  ) => {
    const q = new URLSearchParams(
      Object.entries(params).map(([k, v]) => [k, String(v)])
    ).toString();
    return `https://example.com/${endpoint}${q ? `?${q}` : ""}`;
  },
  removePrefix: (v: string) => v,
  StatusError: Error,
}));
vi.mock("@/utils/constants", () => ({ baseURL: "/api" }));
vi.mock("@/stores/auth", () => ({ useAuthStore: vi.fn() }));
vi.mock("@/stores/layout", () => ({ useLayoutStore: vi.fn() }));
vi.mock("../tus", () => ({ upload: vi.fn(), useTus: vi.fn() }));
vi.mock("@/utils/encodings", () => ({
  isEncodableResponse: () => false,
  makeRawResource: (v: unknown) => v,
}));
vi.mock("@/utils/url", () => ({
  default: { encodePath: (v: string) => v },
  encodePath: (v: string) => v,
}));

import { getDownloadURL, getPreviewURL, getSubtitlesURL } from "@/api/files";

const file = (overrides: Record<string, unknown> = {}) =>
  ({
    path: "/dir/a.txt",
    modified: "2020-01-02T03:04:05Z",
    subtitles: ["/dir/a.srt"],
    ...overrides,
  }) as unknown as ResourceItem;

describe("files URL builders", () => {
  it("builds a raw download URL and adds inline when requested", () => {
    expect(getDownloadURL(file(), false)).toBe(
      "https://example.com/api/raw/dir/a.txt"
    );
    expect(getDownloadURL(file(), true)).toBe(
      "https://example.com/api/raw/dir/a.txt?inline=true"
    );
  });

  it("builds a preview URL with a cache key from modified time", () => {
    expect(getPreviewURL(file(), "small")).toBe(
      `https://example.com/api/preview/small/dir/a.txt?inline=true&key=${Date.parse(
        "2020-01-02T03:04:05Z"
      )}`
    );
  });

  it("maps subtitle paths to URLs and returns undefined when absent", () => {
    expect(getSubtitlesURL(file())).toEqual([
      "https://example.com/api/subtitle/dir/a.srt?inline=true",
    ]);
    expect(getSubtitlesURL(file({ subtitles: undefined }))).toBeUndefined();
  });
});
