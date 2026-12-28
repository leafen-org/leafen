import type { EditorView } from "@tiptap/pm/view";
import { chordLetter, detectKeyboardShortcutPlatform } from "@/lib/keyboardShortcuts";
import { lineArrowStep } from "@/lib/readingDirection";

/** What a key moves the caret by, read at the caret. */
export type CaretStep = {
  dir: 1 | -1;
  vertical: boolean;
  /** An arrow alone: one letter or one line. */
  plain: boolean;
  /** ⌘← and ⌘→: to the line's edge and no further. */
  inLine: boolean;
};

// A Mac's own keys for the arrows.
const MAC_LETTERS: Record<string, Pick<CaretStep, "dir" | "vertical"> | undefined> = {
  f: { dir: 1, vertical: false }, b: { dir: -1, vertical: false }, n: { dir: 1, vertical: true }, p: { dir: -1, vertical: true },
};

/**
 * The step a key is: an arrow, alone or by a word or a line (⌥, ⌘, Ctrl), or
 * a Mac's ⌃F ⌃B ⌃N ⌃P. Null for any other key, for one choosing words (Shift)
 * and for ⌘↑ and ⌘↓, which go to the page's ends.
 */
export function caretStep(view: EditorView, event: KeyboardEvent): CaretStep | null {
  if (event.shiftKey) return null;
  const mac = detectKeyboardShortcutPlatform() === "mac";
  if (event.key === "ArrowUp" || event.key === "ArrowDown") {
    return mac && event.metaKey ? null : { dir: event.key === "ArrowDown" ? 1 : -1, vertical: true, plain: !(event.metaKey || event.ctrlKey || event.altKey), inLine: false };
  }
  if (event.key === "ArrowLeft" || event.key === "ArrowRight") {
    // ← and → step the way the line reads, one with no letter left to right (lineArrowStep).
    const { $head } = view.state.selection;
    return { dir: lineArrowStep(event.key, view.domAtPos($head.pos).node.parentElement ?? view.dom, $head.parent.textContent), vertical: false,
      plain: !(event.metaKey || event.ctrlKey || event.altKey), inLine: event.metaKey };
  }
  const letter = mac && event.ctrlKey && !event.metaKey && !event.altKey ? MAC_LETTERS[chordLetter(event)] : undefined;
  return letter ? { ...letter, plain: false, inLine: false } : null;
}

/** Whether the caret stands at its text's edge that way, where the step leaves it. */
export function stepLeavesText(view: EditorView, { dir, vertical }: CaretStep) {
  return view.endOfTextblock(vertical ? (dir > 0 ? "down" : "up") : dir > 0 ? "forward" : "backward");
}
