// A presentation's View › Mode, as the original's: Editing, Commenting or Viewing, each with what it does under its name, the one
// the deck is in ticked (the deck read in the other two: deckModes.tsx). Apart from the menus of those two (deckModes.ts), which
// are made of the editor's (slides.ts), whose View has these lines first.
import type { MessageKey } from "../i18n";
import type { Line, ToolIcon } from "./types";

export type DeckMode = "editing" | "commenting" | "viewing";

const modes: [DeckMode, MessageKey, MessageKey, ToolIcon][] = [
  ["editing", "mode.editing", "mode.deckEditingNote", "editing"],
  ["commenting", "mode.commenting", "mode.deckCommentingNote", "comment"],
  ["viewing", "mode.reading", "mode.deckReadingNote", "viewing"],
];
export const deckModeLines: Line[] = modes.map(([mode, label, note, mark]): Line => ({
  label, note, mark, endCheck: true, on: (_, page) => (page.deckMode?.now() ?? "editing") === mode, do: ({ page }) => page.deckMode?.set(mode),
}));
/** View › Mode, its mark the mode's. */
export const deckModeLine = (mode: DeckMode): Line => ({ label: "menu.mode", sub: deckModeLines, mark: modes.find(([one]) => one === mode)?.[3] });
