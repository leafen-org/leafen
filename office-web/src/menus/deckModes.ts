// The menus and toolbar of a presentation in Commenting or Viewing (deckModeLines.ts), the deck read (deckModes.tsx), as the
// original's: those of one who reads it (reading.tsx) with what changes the file itself greyed in File, Mode first in View, the
// editor's Insert greyed but Comment while commenting and none while viewing, the editor's Tools
// greyed but Q&A history and Notification settings while commenting, and Accessibility.
import type { MessageKey } from "../i18n";
import { deckModeLine, type DeckMode } from "./deckModeLines";
import { slideMenus } from "./slides";
import type { Line, Menu, Tool } from "./types";

/** A line, and the lines under it, greyed. */
const greyed = (line: Line): Line => (line === "line" ? line : { ...line, ...(line.sub ? { sub: [] } : {}), off: () => true });
const labelOf = (line: Line): MessageKey | null => (line === "line" ? null : line.label);
const editorMenu = (label: MessageKey) => slideMenus.find((menu) => menu.label === label)?.lines ?? [];
/** File's lines the original greys in these modes, as for one who may only comment. */
const fileGreyed = new Set<MessageKey | null>(["menu.labels", "menu.rename", "menu.move", "menu.trash", "menu.versions", "menu.details", "menu.approvals", "menu.restrictions"]);
/** The editor's Tools lines the original's modes have no line for. */
const toolsLeft = new Set<MessageKey | null>(["tools.voiceNotes", "tools.accessibility"]);
/** And while viewing, its Q&A history too. */
const viewingLeft = new Set<MessageKey | null>([...toolsLeft, "qa.history"]);

/** The menus of a deck read in a mode, out of those of one who reads it. */
export function deckModeMenus(mode: Exclude<DeckMode, "editing">, read: Menu[]): Menu[] {
  const insert = editorMenu("menu.insert").map((line): Line => (labelOf(line) === "insert.comment" ? { label: "insert.comment", keys: "Mod+Alt+M", do: ({ page }) => page.comment() }
    : greyed(line)));
  const kept = new Set<MessageKey | null>(mode === "commenting" ? ["qa.history", "tools.notifications", "tools.accessibilitySettings"] : ["tools.accessibilitySettings"]);
  const tools = editorMenu("menu.tools").filter((line) => !(mode === "viewing" ? viewingLeft : toolsLeft).has(labelOf(line))).map((line) => (line === "line" || kept.has(labelOf(line)) ? line : greyed(line)));
  return read.flatMap((menu): Menu[] => {
    if (menu.label === "menu.file") return [{ ...menu, lines: menu.lines.map((line) => (fileGreyed.has(labelOf(line)) ? greyed(line) : line)) }];
    if (menu.label === "menu.view") {
      // As the original's in both modes: the reader's View with the editor's Previous Slides recordings after the slideshow,
      // which Leafen keeps none of (greyed), and its Guides, greyed, set apart before the live pointers.
      const lines = menu.lines.flatMap((line): Line[] => labelOf(line) === "editor.present" ? [line, greyed({ label: "slides.recordings", do: () => undefined })]
        : labelOf(line) === "slides.sorter" ? [line, "line", greyed({ label: "view.guidesMenu", sub: [] })] : [line]);
      return [{ ...menu, lines: [deckModeLine(mode), "line", ...lines] }];
    }
    if (menu.label !== "menu.help") return [menu];
    return [...(mode === "commenting" ? [{ label: "menu.insert", lines: insert } as Menu] : []), { label: "menu.tools", lines: tools }, menu];
  });
}

/** Their toolbar, as the original's: the menus' search, print, the zoom, picking, and a comment while commenting. */
export const deckModeTools = (mode: Exclude<DeckMode, "editing">, read: Tool[]): Tool[] => [
  ...read.filter((tool) => !(typeof tool === "object" && "told" in tool)), "line",
  { icon: "select", label: "tool.select", do: () => undefined, on: () => true },
  ...(mode === "commenting" ? [{ icon: "comment", label: "tool.addComment", keys: "Mod+Alt+M", do: ({ page }) => page.comment() } as Tool] : []),
];
