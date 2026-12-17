import { beforeEach, describe, expect, it, vi } from "vitest";
import ListingItem from "@/components/files/ListingItem.vue";

const harness = vi.hoisted(() => ({
  showError: vi.fn(),
  move: vi.fn(() => Promise.resolve()),
  copy: vi.fn(() => Promise.resolve()),
  checkConflict: vi.fn(async () => [] as ConflictingResource[]),
  closeHovers: vi.fn(),
  showHover: vi.fn(),
  fileStore: {
    req: {
      items: [] as Array<{
        url: string;
        name: string;
        size: number;
        isDir: boolean;
        modified: string;
      }>,
    },
    selected: [] as number[],
    selectedCount: 0,
    reload: false,
  },
}));

vi.mock("@/stores/auth", () => ({
  useAuthStore: () => ({ user: { perm: { rename: true } } }),
}));
vi.mock("@/stores/file", () => ({
  useFileStore: () => harness.fileStore,
}));
vi.mock("@/stores/layout", () => ({
  useLayoutStore: () => ({
    showHover: harness.showHover,
    closeHovers: harness.closeHovers,
  }),
}));
vi.mock("@/utils/constants", () => ({ enableThumbs: false }));
vi.mock("@/api", () => ({
  files: {
    move: harness.move,
    copy: harness.copy,
    getPreviewURL: vi.fn(),
  },
}));
vi.mock("@/utils/upload", () => ({
  checkConflict: harness.checkConflict,
}));
vi.mock("vue-router", () => ({
  useRouter: () => ({ push: vi.fn() }),
}));
vi.mock("vue", async (importOriginal) => ({
  ...(await importOriginal<typeof import("vue")>()),
  inject: () => harness.showError,
  useSSRContext: () => ({ modules: new Set<string>() }),
}));

// Vue SFC setup() is a compiler-generated internal; its shape isn't exported
// as a public type, so the test harness takes the component loosely.
function setupItem() {
  // eslint-disable-next-line @typescript-eslint/no-explicit-any
  return (ListingItem as any).setup(
    {
      name: "target",
      isDir: true,
      url: "/files/target/",
      type: "dir",
      size: 0,
      modified: "2026-01-01T00:00:00Z",
      index: 0,
    },
    { expose: vi.fn() }
  );
}

const folderTarget = {
  classList: { contains: (cls: string) => cls === "item" },
  dataset: { url: "/files/target/" },
  parentElement: null,
};

describe("ListingItem drop target handling", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    harness.move.mockResolvedValue(undefined);
    harness.copy.mockResolvedValue(undefined);
    harness.checkConflict.mockResolvedValue([]);
    harness.fileStore.req.items = [
      {
        url: "/files/target/",
        name: "target",
        size: 0,
        isDir: true,
        modified: "",
      },
      {
        url: "/files/a.txt",
        name: "a.txt",
        size: 1,
        isDir: false,
        modified: "",
      },
    ];
    harness.fileStore.selected = [1];
    harness.fileStore.selectedCount = 1;
    harness.fileStore.reload = false;
  });

  it("does not move selected files when OS files are dropped on a folder", async () => {
    const bindings = setupItem();
    const preventDefault = vi.fn();

    await bindings.drop({
      preventDefault,
      dataTransfer: {
        files: [new File(["x"], "x.txt")],
        items: [],
        types: ["Files"],
      },
      target: folderTarget,
    });

    expect(harness.move).not.toHaveBeenCalled();
    expect(harness.copy).not.toHaveBeenCalled();
    expect(harness.checkConflict).not.toHaveBeenCalled();
    expect(preventDefault).not.toHaveBeenCalled();
  });

  it("does not move selected files when a dropped folder reports empty files", async () => {
    const bindings = setupItem();

    await bindings.drop({
      preventDefault: vi.fn(),
      dataTransfer: {
        files: [],
        items: [{ kind: "file" }],
        types: ["Files"],
      },
      target: folderTarget,
    });

    expect(harness.move).not.toHaveBeenCalled();
    expect(harness.checkConflict).not.toHaveBeenCalled();
  });

  it("still moves selected files for an internal listing drag", async () => {
    const bindings = setupItem();
    const preventDefault = vi.fn();

    await bindings.drop({
      preventDefault,
      ctrlKey: false,
      metaKey: false,
      dataTransfer: {
        files: [],
        items: [],
        types: ["text/plain"],
      },
      target: folderTarget,
    });

    expect(preventDefault).toHaveBeenCalled();
    expect(harness.checkConflict).toHaveBeenCalledTimes(1);
    expect(harness.move).toHaveBeenCalledTimes(1);
    expect(harness.move).toHaveBeenCalledWith(
      [
        {
          from: "/files/a.txt",
          to: "/files/target/a.txt",
          name: "a.txt",
          size: 1,
          isDir: false,
          modified: "",
          overwrite: false,
          rename: false,
        },
      ],
      false,
      false
    );
  });
});
