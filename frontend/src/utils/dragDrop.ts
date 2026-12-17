/**
 * Whether a drop event carries files or folders dragged in from outside the
 * page (the OS file manager) rather than items dragged inside the listing.
 *
 * `dataTransfer.items` is checked before `dataTransfer.files` because some
 * browsers (notably Firefox) report an empty `files` list when a directory is
 * dropped, leaving only the `items` entries with `webkitGetAsEntry()`.
 */
export function isExternalFileDrop(
  dt: DataTransfer | null | undefined
): boolean {
  if (!dt) return false;

  const items = dt.items;
  if (items) {
    for (let i = 0; i < items.length; i++) {
      if (items[i].kind === "file") return true;
    }
  }

  if (dt.files && dt.files.length > 0) return true;

  if (dt.types) {
    for (let i = 0; i < dt.types.length; i++) {
      if (dt.types[i] === "Files") return true;
    }
  }

  return false;
}
