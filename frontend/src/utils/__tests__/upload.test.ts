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
import { isExternalFileDrop } from "../dragDrop";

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

function failingFileEntry(name: string, message: string): FileSystemFileEntry {
  return {
    isFile: true,
    isDirectory: false,
    name,
    file: (
      _callback: (file: File) => void,
      errorCallback?: (error: DOMException) => void
    ) => errorCallback?.(new Error(message) as unknown as DOMException),
  } as unknown as FileSystemFileEntry;
}

describe("scanFiles error and edge handling", () => {
  it("rejects instead of hanging when a file entry cannot be read", async () => {
    const root = dirEntry("Folder", [
      [failingFileEntry("locked.txt", "permission denied")],
    ]);

    await expect(scanFiles(dataTransferWith(root))).rejects.toThrow(
      /locked\.txt.*permission denied/
    );
  });

  it("rejects instead of hanging when a directory cannot be read", async () => {
    const root = dirEntry("Folder", []);
    (root as unknown as { createReader: () => unknown }).createReader = () => ({
      readEntries: (
        _callback: (entries: FileSystemEntry[]) => void,
        errorCallback?: (error: DOMException) => void
      ) => errorCallback?.(new Error("read failed") as unknown as DOMException),
    });

    await expect(scanFiles(dataTransferWith(root))).rejects.toThrow(
      /Folder.*read failed/
    );
  });

  it("resolves an empty directory with the directory entry", async () => {
    const root = dirEntry("EmptyFolder", [[]]);
    const result = await scanFiles(dataTransferWith(root));

    expect(Array.isArray(result)).toBe(true);
    const entries = result as UploadList;
    expect(entries).toHaveLength(1);
    expect(entries[0]).toMatchObject({
      isDir: true,
      fullPath: "EmptyFolder",
      name: "EmptyFolder",
    });
  });

  it("resolves an empty list when no file items are dropped", async () => {
    const dt = {
      items: [],
      files: [],
      types: [],
    } as unknown as DataTransfer;

    await expect(scanFiles(dt)).resolves.toEqual([]);
  });

  it("falls back to getAsFile when webkitGetAsEntry is unavailable", async () => {
    const file = new File(["data"], "plain.txt");
    const dt = {
      items: [{ kind: "file", getAsFile: () => file }],
      files: [file],
      types: ["Files"],
    } as unknown as DataTransfer;

    const result = (await scanFiles(dt)) as UploadList;
    expect(result).toHaveLength(1);
    expect(result[0]).toMatchObject({
      name: "plain.txt",
      size: 4,
      isDir: false,
      fullPath: "plain.txt",
    });
  });

  it("normalizes a FileList fallback into upload entries", async () => {
    const file = new File(["data"], "legacy.txt");
    const dt = { files: [file] } as unknown as DataTransfer;

    const result = (await scanFiles(dt)) as UploadList;
    expect(result).toHaveLength(1);
    expect(result[0]).toMatchObject({
      file,
      name: "legacy.txt",
      size: 4,
      isDir: false,
      fullPath: "legacy.txt",
    });
  });

  it("recognizes folder-only drops with an empty files list as external", () => {
    const dt = {
      items: [{ kind: "file", webkitGetAsEntry: () => null }],
      files: [],
      types: ["Files"],
    } as unknown as DataTransfer;

    expect(isExternalFileDrop(dt)).toBe(true);
  });
});
