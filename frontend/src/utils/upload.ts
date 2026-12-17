import { useLayoutStore } from "@/stores/layout";
import { useUploadStore } from "@/stores/upload";
import url from "@/utils/url";
import buttons from "@/utils/buttons";
import { files as api } from "@/api";
import { removePrefix } from "@/api/utils";

/**
 * Build the source→destination entries for a copy/move batch.
 */
export function collectMoveItems(
  selected: number[],
  req: Resource,
  dest: string,
  renameOnSameDir: boolean
): MoveItem[] {
  const items: MoveItem[] = [];
  for (const index of selected) {
    items.push({
      from: req.items[index].url,
      to: dest + encodeURIComponent(req.items[index].name),
      name: req.items[index].name,
      size: req.items[index].size,
      isDir: req.items[index].isDir,
      modified: req.items[index].modified,
      overwrite: false,
      rename: renameOnSameDir,
    });
  }
  return items;
}

/**
 * Check the destination for name conflicts before a copy/move proceeds.
 * When conflicts exist, show the resolve-conflict prompt and defer `onProceed`
 * until the user confirms; otherwise proceed immediately.
 *
 * Extracted from the Copy/Move prompts so the "detect conflicts before acting"
 * contract is testable without mounting either component.
 */
export async function resolveCopyMoveConflicts(
  items: MoveItem[],
  dest: string,
  onProceed: () => void,
  showHover: (props: PopupProps) => void,
  closeHovers: () => void,
  extraProps: Record<string, unknown> = {},
  checkConflictFn: typeof checkConflict = checkConflict
): Promise<void> {
  const conflict = await checkConflictFn(items as UploadList, dest, true);
  if (conflict.length === 0) {
    onProceed();
    return;
  }

  showHover({
    prompt: "resolve-conflict",
    props: { conflict, ...extraProps },
    confirm: (event: Event, result: ConflictingResource[]) => {
      event.preventDefault();
      closeHovers();
      for (let i = result.length - 1; i >= 0; i--) {
        const item = result[i];
        if (item.checked.length == 2) {
          items[item.index].rename = true;
        } else if (item.checked.length == 1 && item.checked[0] == "origin") {
          items[item.index].overwrite = true;
        } else {
          items.splice(item.index, 1);
        }
      }
      if (items.length > 0) onProceed();
    },
  });
}

/**
 * Handle a file/folder `<input type="file">` change event: build the upload
 * list for `basePath`, resolve name conflicts through the shared hover prompt,
 * then start the upload. Shared by the Upload prompt and FileListing toolbar
 * so both entry points behave identically.
 */
export async function uploadFromInput(
  event: Event,
  basePath: string,
  layoutStore: ReturnType<typeof useLayoutStore>
): Promise<void> {
  const inputFiles = (event.currentTarget as HTMLInputElement)?.files;
  if (!inputFiles || inputFiles.length === 0) return;

  const folderUpload = !!inputFiles[0].webkitRelativePath;
  const uploadFiles: UploadList = [];
  for (let i = 0; i < inputFiles.length; i++) {
    const file = inputFiles[i];
    uploadFiles.push({
      file,
      name: file.name,
      size: file.size,
      isDir: false,
      fullPath: folderUpload ? file.webkitRelativePath : undefined,
    });
  }

  // Hitting the server to check the destination keeps the button visibly
  // busy instead of looking inert until the actual upload starts.
  buttons.loading("upload");
  const conflict = await checkConflict(uploadFiles, basePath);

  if (conflict.length > 0) {
    buttons.done("upload");
    layoutStore.showHover({
      prompt: "resolve-conflict",
      props: { conflict, isUploadAction: true },
      confirm: (event: Event, result: Array<ConflictingResource>) => {
        event.preventDefault();
        layoutStore.closeHovers();
        for (let i = result.length - 1; i >= 0; i--) {
          const item = result[i];
          if (item.checked.length == 2) {
            continue;
          } else if (item.checked.length == 1 && item.checked[0] == "origin") {
            uploadFiles[item.index].overwrite = true;
          } else {
            uploadFiles.splice(item.index, 1);
          }
        }
        if (uploadFiles.length > 0) {
          handleFiles(uploadFiles, basePath);
        }
      },
    });
    return;
  }

  handleFiles(uploadFiles, basePath);
}

/**
 * The path used to detect conflicts against the server's recursive listing.
 *
 * It MUST be the raw, un-encoded path relative to the destination:
 *  - `fullPath` is set for folder uploads and drag & drop (e.g. "sub/file.txt").
 *  - `name` is the leaf for every other case (copy/move/paste/single upload),
 *    which is always a flat top-level entry.
 *
 * We never key on `item.to`: it is URL-encoded (`dest + encodeURIComponent(name)`)
 * and would miss conflicts for any name with encodable characters (spaces, "#",
 * non-ASCII, ...), surfacing a raw 409 error instead of the conflict modal.
 * @param item
 */
function conflictKey(item: UploadEntry): string {
  return (item.fullPath || item.name).replace(/^\/+/, "");
}

type ServerConflictEntry = {
  path: string;
  name: string;
  size: number;
  modified: string;
};

async function fetchConflictEntries(
  basePath: string,
  recursive: boolean
): Promise<ServerConflictEntry[]> {
  if (recursive) {
    return await api.fetchAll(basePath);
  }

  const destination = await api.fetch(basePath);
  return destination.items ?? [];
}

/**
 * Whether any entry lands below the destination rather than directly in it.
 * Only then does conflict detection need the whole destination tree.
 */
function hasNestedEntries(files: UploadList): boolean {
  return files.some((file) => conflictKey(file).includes("/"));
}

function conflictPath(entry: ServerConflictEntry): string {
  return entry.path.replace(/\\/g, "/");
}

function decodePath(path: string): string {
  return path
    .split("/")
    .map((segment) => {
      try {
        return decodeURIComponent(segment);
      } catch {
        return segment;
      }
    })
    .join("/");
}

function buildConflictMap(
  serverEntries: ServerConflictEntry[],
  basePath: string,
  includeDirectories: boolean
): Map<string, ServerConflictEntry> {
  const serverMap = new Map<string, ServerConflictEntry>();
  const normBase = decodePath(removePrefix(basePath)).replace(/\/+$/, "");
  for (const entry of serverEntries) {
    // A Windows server may return OS-native backslash separators; normalize to
    // forward slashes so the prefix strip and key lookup line up.
    const path = conflictPath(entry);
    const key = includeDirectories
      ? entry.name
      : path.startsWith(normBase)
        ? path.slice(normBase.length)
        : path;
    serverMap.set(key.replace(/^\/+/, ""), entry);
  }

  return serverMap;
}

/**
 * Return the entries from `files` that already exist under `basePath` on the
 * server, so the caller can prompt the user to overwrite/rename/skip.
 *
 * Directory handling differs by action, hence `includeDirectories`:
 *  - Upload (false): existing folders are silently merged, so only files count.
 *  - Copy/move (true): these move flat top-level selections, so a same-named
 *    direct child is the only preflight conflict the backend will reject.
 *
 * The destination tree is only walked recursively when an entry actually lands
 * below the destination (a folder upload). Walking it for a flat upload made
 * pressing Upload wait on a full server-side walk of the whole subtree before
 * a single byte was sent, which reads as a frozen UI on a large destination.
 *
 * @param files              - flat upload list to check
 * @param basePath           - server destination path (e.g. "/files/uploads/")
 * @param includeDirectories - report directories as conflicts (copy/move)
 */
export async function checkConflict(
  files: UploadList,
  basePath: string,
  includeDirectories = false
): Promise<ConflictingResource[]> {
  if (files.length === 0) return [];

  const recursive = !includeDirectories && hasNestedEntries(files);

  let serverEntries: ServerConflictEntry[];
  try {
    serverEntries = await fetchConflictEntries(basePath, recursive);
  } catch {
    // The destination doesn't exist yet, so nothing can conflict.
    return [];
  }

  const serverMap = buildConflictMap(
    serverEntries,
    basePath,
    includeDirectories
  );

  const conflicts: ConflictingResource[] = [];
  files.forEach((file, index) => {
    if (file.isDir && !includeDirectories) return; // see directory note above

    const server = serverMap.get(conflictKey(file));
    if (!server) return;

    conflicts.push({
      index,
      name: conflictPath(server),
      origin: { lastModified: file.file?.lastModified, size: file.size },
      dest: { lastModified: server.modified, size: server.size },
      checked: ["origin"],
      isSmallerOnServer: file.size > server.size,
    });
  });

  return conflicts;
}

function filesToUploadEntries(files: ArrayLike<File>): UploadList {
  const entries: UploadList = [];
  for (let i = 0; i < files.length; i++) {
    const file = files[i];
    entries.push({
      file,
      name: file.name,
      size: file.size,
      isDir: false,
      fullPath: file.name,
    });
  }
  return entries;
}

export function scanFiles(dt: DataTransfer): Promise<UploadList | FileList> {
  return new Promise((resolve, reject) => {
    let reading = 0;
    let settled = false;
    const contents: UploadList = [];

    // Without items (legacy engines), or when items is present but empty while
    // files carries the dropped data, fall back to the flat file list.
    if (
      !dt.items ||
      (dt.items.length === 0 && dt.files && dt.files.length > 0)
    ) {
      resolve(dt.files ? filesToUploadEntries(dt.files) : []);
      return;
    }

    const finish = () => {
      if (settled) return;
      settled = true;
      resolve(contents);
    };

    // File/directory callbacks are asynchronous in browsers, but tests (and a
    // few browser implementations) can invoke them synchronously while the
    // current loop has not queued the remaining entries yet. Deferring the
    // zero-check to a microtask keeps `reading` accurate before resolving.
    const maybeFinish = () => {
      queueMicrotask(() => {
        if (!settled && reading === 0) finish();
      });
    };

    const fail = (name: string, error: unknown) => {
      if (settled) return;
      settled = true;
      const reason =
        error instanceof Error ? error.message : String(error ?? "unknown");
      reject(new Error(`Failed to read "${name}": ${reason}`));
    };

    for (let i = 0; i < dt.items.length; i++) {
      const item = dt.items[i];
      if (item.kind !== "file") continue;

      let entry: FileSystemEntry | null = null;

      if (typeof item.webkitGetAsEntry === "function") {
        try {
          entry = item.webkitGetAsEntry();
        } catch (error) {
          fail(item.type || "dropped item", error);
          return;
        }
      }

      if (entry) {
        readEntry(entry);
        continue;
      }

      // Older implementations may not expose webkitGetAsEntry; fall back to
      // the plain File so drag-and-drop upload still works for flat files.
      const file =
        typeof item.getAsFile === "function" ? item.getAsFile() : null;
      if (file) {
        contents.push({
          file,
          name: file.name,
          size: file.size,
          isDir: false,
          fullPath: file.name,
        });
      }
    }

    maybeFinish();

    function readEntry(entry: FileSystemEntry, directory = ""): void {
      if (entry.isFile) {
        reading++;
        (entry as FileSystemFileEntry).file(
          (file) => {
            if (settled) return;
            reading--;

            contents.push({
              file,
              name: file.name,
              size: file.size,
              isDir: false,
              fullPath: `${directory}${file.name}`,
            });

            maybeFinish();
          },
          (error) => fail(`${directory}${entry.name}`, error)
        );
      } else if (entry.isDirectory) {
        const dir = {
          isDir: true,
          size: 0,
          fullPath: `${directory}${entry.name}`,
          name: entry.name,
        };

        contents.push(dir);

        readReaderContent(
          (entry as FileSystemDirectoryEntry).createReader(),
          `${directory}${entry.name}`
        );
      }
    }

    function readReaderContent(
      reader: FileSystemDirectoryReader,
      directory: string
    ): void {
      reading++;

      reader.readEntries(
        (entries) => {
          if (settled) return;
          reading--;
          if (entries.length > 0) {
            const dirWithSlash = directory.endsWith("/")
              ? directory
              : `${directory}/`;
            for (const entry of entries) {
              readEntry(entry, dirWithSlash);
            }

            readReaderContent(reader, dirWithSlash);
          }

          maybeFinish();
        },
        (error) => fail(directory, error)
      );
    }
  });
}

function detectType(mimetype: string): ResourceType {
  if (mimetype.startsWith("video")) return "video";
  if (mimetype.startsWith("audio")) return "audio";
  if (mimetype.startsWith("image")) return "image";
  if (mimetype.startsWith("pdf")) return "pdf";
  if (mimetype.startsWith("text")) return "text";
  return "blob";
}

export function handleFiles(
  files: UploadList,
  base: string,
  overwrite = false
) {
  const uploadStore = useUploadStore();
  const layoutStore = useLayoutStore();

  layoutStore.closeHovers();

  for (const file of files) {
    let path = base;

    if (file.fullPath !== undefined) {
      path += url.encodePath(file.fullPath);
    } else {
      path += url.encodeRFC5987ValueChars(file.name);
    }

    if (file.isDir) {
      path += "/";
    }

    const type = file.isDir ? "dir" : detectType((file.file as File).type);

    uploadStore.upload(
      path,
      file.name,
      file.file ?? null,
      file.overwrite || overwrite,
      type
    );
  }
}
