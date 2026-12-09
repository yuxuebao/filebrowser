import { describe, it, expect, vi } from "vitest";

// upload.ts pulls in constants.ts at module load, which reads window.FileBrowser.
vi.hoisted(() => {
  Object.defineProperty(globalThis, "window", {
    value: {
      FileBrowser: {},
      location: {
        origin: "http://localhost",
        href: "http://localhost/",
        pathname: "/",
      },
      history: { state: null, pushState: () => {}, replaceState: () => {} },
      addEventListener: () => {},
      removeEventListener: () => {},
    },
    configurable: true,
  });
});

vi.mock("@/router", () => ({
  default: { push: () => {}, replace: () => {} },
}));

import { scanFiles } from "../upload";

function fileEntry(name: string): FileSystemFileEntry {
  const file = new File(["content"], name);
  return {
    isFile: true,
    isDirectory: false,
    name,
    file: (callback: (file: File) => void) => callback(file),
  } as unknown as FileSystemFileEntry;
}

function dirEntry(
  name: string,
  batches: FileSystemEntry[][]
): FileSystemDirectoryEntry {
  let index = 0;
  return {
    isFile: false,
    isDirectory: true,
    name,
    createReader: () => ({
      readEntries: (callback: (entries: FileSystemEntry[]) => void) => {
        callback(batches[index++] ?? []);
      },
    }),
  } as unknown as FileSystemDirectoryEntry;
}

function dataTransferWith(root: FileSystemEntry): DataTransfer {
  return {
    items: [{ kind: "file", webkitGetAsEntry: () => root }],
    files: [],
  } as unknown as DataTransfer;
}

describe("scanFiles path construction", () => {
  it("does not produce double slashes when readEntries returns multiple batches", async () => {
    const root = dirEntry("TestFolder", [
      [fileEntry("file1.xlsx"), fileEntry("file2.xlsx")],
      [fileEntry("file3.xlsx")],
    ]);

    const result = await scanFiles(dataTransferWith(root));
    const paths = Array.isArray(result)
      ? result.filter((item) => !item.isDir).map((item) => item.fullPath)
      : [];

    expect(paths).toEqual([
      "TestFolder/file1.xlsx",
      "TestFolder/file2.xlsx",
      "TestFolder/file3.xlsx",
    ]);
    for (const path of paths) {
      expect(path, `path "${path}" contains double slash`).not.toContain("//");
    }
  });

  it("keeps a single-batch directory path intact", async () => {
    const root = dirEntry("TestFolder", [[fileEntry("file1.xlsx")]]);
    const result = await scanFiles(dataTransferWith(root));

    const paths = Array.isArray(result)
      ? result.filter((item) => !item.isDir).map((item) => item.fullPath)
      : [];
    expect(paths).toEqual(["TestFolder/file1.xlsx"]);
  });
});
