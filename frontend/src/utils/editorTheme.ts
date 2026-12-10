import { getTheme } from "./theme";

// Kept out of utils/theme.ts on purpose: this module is only used by the
// editor, and utils/theme.ts is imported by App.vue, i.e. it is part of the
// first-load bundle even for users who never open the editor.
//
// Nothing here imports ace: the editor core belongs to the editor chunk, and
// pulling it in from a module on the boot path used to put ~460kB of ace into
// the first load. Ace itself falls back to its default theme when the name is
// not recognised, so validating against ace's theme registry is not needed.
export const getEditorTheme = (themeName: string) => {
  if (!themeName) {
    return getTheme() === "dark" ? "ace/theme/twilight" : "ace/theme/chrome";
  }
  if (!themeName.startsWith("ace/theme/")) {
    return `ace/theme/${themeName}`;
  }
  return themeName;
};
