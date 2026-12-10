import { describe, it, expect, vi, beforeEach } from "vitest";

// upload.ts drags in the api barrel -> stores -> constants, which reads
// window.FileBrowser at module load. Provide a minimal browser global before
// importing the real module.
vi.hoisted(() => {
  if (!("window" in globalThis)) {
    (globalThis as Record<string, unknown>).window = {
      FileBrowser: { BaseURL: "", StaticURL: "" },
      location: { origin: "https://example.com" },
    };
  }
});

// Stub the side-effectful import chain (api barrel -> router/auth/stores).
vi.mock("@/router", () => ({ default: {} }));
vi.mock("@/utils/auth", () => ({ renew: vi.fn(), logout: vi.fn() }));
vi.mock("@/stores/auth", () => ({ useAuthStore: vi.fn() }));

import { collectMoveItems, resolveCopyMoveConflicts } from "@/utils/upload";

const conflict = [
  {
    index: 0,
    name: "/target/file.txt",
    origin: { size: 12 },
    dest: { size: 10 },
    checked: ["origin"],
    isSmallerOnServer: true,
  },
] as ConflictingResource[];

const req = {
  items: [
    {
      url: "/files/source/file.txt",
      name: "file.txt",
      size: 12,
      isDir: false,
      modified: "2026-06-04T00:00:00Z",
    },
  ],
} as Resource;

const event = { preventDefault: vi.fn() };

describe("copy and move conflict prompts", () => {
  let checkConflict: ReturnType<typeof vi.fn>;

  beforeEach(() => {
    checkConflict = vi.fn().mockResolvedValue(conflict);
  });

  it("waits for copy conflict detection before calling the copy API", async () => {
    const items = collectMoveItems([0], req, "/files/target/", true);
    const onProceed = vi.fn();
    const showHover = vi.fn();

    await resolveCopyMoveConflicts(
      items,
      "/files/target/",
      onProceed,
      showHover,
      vi.fn(),
      {},
      checkConflict
    );

    expect(checkConflict).toHaveBeenCalledWith(
      [expect.objectContaining({ to: "/files/target/file.txt", isDir: false })],
      "/files/target/",
      true
    );
    expect(showHover).toHaveBeenCalledWith(
      expect.objectContaining({
        prompt: "resolve-conflict",
        props: { conflict },
      })
    );
    // Conflict present: the API call is deferred to the confirm handler.
    expect(onProceed).not.toHaveBeenCalled();
  });

  it("waits for move conflict detection before calling the move API", async () => {
    const items = collectMoveItems([0], req, "/files/target/", false);
    const onProceed = vi.fn();
    const showHover = vi.fn();

    await resolveCopyMoveConflicts(
      items,
      "/files/target/",
      onProceed,
      showHover,
      vi.fn(),
      { files: items },
      checkConflict
    );

    expect(checkConflict).toHaveBeenCalledWith(
      [expect.objectContaining({ to: "/files/target/file.txt", isDir: false })],
      "/files/target/",
      true
    );
    expect(showHover).toHaveBeenCalledWith(
      expect.objectContaining({
        prompt: "resolve-conflict",
        props: expect.objectContaining({ conflict, files: expect.any(Array) }),
      })
    );
    expect(onProceed).not.toHaveBeenCalled();
  });

  it("proceeds immediately when there is no conflict", async () => {
    checkConflict.mockResolvedValue([]);
    const items = collectMoveItems([0], req, "/files/target/", false);
    const onProceed = vi.fn();

    await resolveCopyMoveConflicts(
      items,
      "/files/target/",
      onProceed,
      vi.fn(),
      vi.fn(),
      {},
      checkConflict
    );

    expect(onProceed).toHaveBeenCalledOnce();
  });

  it("applies per-file overwrite/rename decisions on confirm", async () => {
    const items = collectMoveItems([0], req, "/files/target/", false);
    const onProceed = vi.fn();
    const showHover = vi.fn();

    await resolveCopyMoveConflicts(
      items,
      "/files/target/",
      onProceed,
      showHover,
      vi.fn(),
      {},
      checkConflict
    );

    const prompt = showHover.mock.calls[0][0];
    prompt.confirm(event, [{ ...conflict[0], checked: ["origin"] }]);
    expect(items[0].overwrite).toBe(true);
    expect(onProceed).toHaveBeenCalledOnce();
  });
});
