import type { Editor } from "@tiptap/core";
import type * as Y from "yjs";
import { nativeTiptapRangeSelection, projectedBlocks, type NativeRelativeSelection } from "./nativeTiptapBinding";

/** What a step of the page's history holds as it begins, for its Undo to give back (the controller's own). */
type Held = { text?: NativeRelativeSelection; caret: boolean; chosen: readonly string[] };

/** Sets what the Undo of a step gives back in place of what the step began holding. */
export type UndoGivesBack = <T extends Held>(held: T) => T;

/** The lines a page held as a phone sheet's change began, by its editor (sheetChangeTakenBack). */
const sheetStarts = new WeakMap<Editor, string>();

/** The page's lines as they stand, in order. */
export function pageLines(editor: Editor) {
  return projectedBlocks(editor.state.doc).map((block) => block.nativeId).join("\n");
}

/**
 * The Undo of a change made from a phone's "작업" sheet gives back a caret at
 * the start of the line the sheet acted on, the keyboard staying. The sheet
 * opened from a caret in that line and took the focus as it opened, so the
 * step began holding no caret, and its Undo left the page with none and the
 * keyboard down — the person's next letters had nowhere to go. A phone's
 * "↑" gives back so the start of the line its line went past
 * (NativePhoneToolbar).
 */
export function caretAtLineStart(editor: Editor | undefined, document: Y.Doc | null, blockId: string, sheet = false): UndoGivesBack {
  return (held) => {
    if (!editor || editor.isDestroyed || !document) return held;
    if (sheet) sheetStarts.set(editor, pageLines(editor));
    const line = projectedBlocks(editor.state.doc).find((block) => block.nativeId === blockId && block.node.isTextblock);
    const text = line && nativeTiptapRangeSelection(editor.state, document, line.contentFrom, line.contentFrom);
    return text ? { ...held, text, caret: true, chosen: [] } : held;
  };
}

/**
 * Whether an Undo just took the page back to the lines a phone sheet's change
 * began from (the page's lines before the Undo, `before`, being others): the
 * sheet's change itself taken back, not a change made after it. Then the
 * strip's tools go away, the keyboard and the caret given back staying, until
 * the next letter typed or press in the page (NativePhoneToolbar).
 */
export function sheetChangeTakenBack(editor: Editor, before: string) {
  const start = sheetStarts.get(editor);
  if (start === undefined || before === start || pageLines(editor) !== start) return false;
  sheetStarts.delete(editor);
  return true;
}
