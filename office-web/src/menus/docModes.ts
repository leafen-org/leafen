// A document's menus in Viewing (editorModes.tsx), its pages read: those of one who reads it (reading.tsx) with Mode first in View, to go
// back to Editing or Suggesting by, no comments, and what changes the file greyed; an editor's still, it may be sent to be signed.
import type { MessageKey } from "../i18n";
import type { EditorMode, Line, Menu, ToolIcon } from "./types";

const modes: [EditorMode & ToolIcon, MessageKey, MessageKey][] = [
  ["editing", "mode.editing", "mode.editingNote"], ["suggesting", "mode.suggesting", "mode.suggestingNote"], ["viewing", "mode.reading", "mode.readingNote"],
];
/** The modes, each with what it does under its name, the one the document is read in ticked. */
export const docModeLines: Line[] = modes.map(([mode, label, note]): Line => ({
  label, note, mark: mode, endCheck: true, on: (_, page) => page.mode?.now() === mode, do: ({ page }) => page.mode?.set(mode),
}));

const greyed = (line: Line): Line => (line === "line" ? line : { ...line, ...(line.sub ? { sub: [] } : {}), off: () => true });
/** What changes the file, or goes through its suggestions, which none of are shown. */
const off = new Set<MessageKey>(["menu.rename", "menu.versions", "tools.suggestions", "tools.notifications"]);
const left = new Set<MessageKey>(["menu.comments"]);
const signed: Line = { label: "tools.esign", do: ({ page }) => page.sign?.(), off: (_, page) => !page.sign };

export const docViewMenus = (read: Menu[]): Menu[] => read.map((menu) => ({
  ...menu,
  lines: menu.lines.flatMap((line): Line[] => line === "line" ? [line] : left.has(line.label) ? []
    : line.label === "menu.mode" ? [{ label: "menu.mode", sub: docModeLines, mark: "viewing" }] : line.label === "tools.citations" ? [line, signed]
    : [off.has(line.label) ? greyed(line) : line]),
}));
