import type { Editor } from "@tiptap/core";
import { projectedBlocks } from "./nativeTiptapBinding";
import { nativeOffsetAt } from "./nativeTiptapInline";
import { nativeTiptapTextFields, type NativeTextField } from "./nativeTiptapTextFields";

/** Where the caret stood in a block's field — its code or its caption — by the line's place and its own offset. */
export type HeldCodeCaret = { projection: string; field: NativeTextField; at: number };

/**
 * The caret a code block's language button is pressed over, if it stands in
 * that block's own field — its code or its caption — while the page's editor
 * has the focus; read at the press, before the button takes the focus.
 * It goes back to that place once a language is picked (the code; the
 * caption when the pick turns the block into a diagram or back, CodeBlock).
 */
export function heldCodeCaret(editor: Editor | undefined, blockId: string): HeldCodeCaret | null {
  if (!editor || editor.isDestroyed || !editor.view.hasFocus()) return null;
  const { head } = editor.state.selection;
  const field = nativeTiptapTextFields(projectedBlocks(editor.state.doc)).find((candidate) => candidate.block.nativeId === blockId
    && head >= candidate.contentFrom && head <= candidate.contentFrom + candidate.node.content.size);
  return field ? { projection: field.block.id, field: field.field, at: nativeOffsetAt(field.node.content, head - field.contentFrom) } : null;
}

/** The field `heldCodeCaret` read the caret in, as drawn now; none once it is gone. */
export function heldCodeCaretField(editor: Editor | undefined, held: HeldCodeCaret): HTMLElement | null {
  if (!editor || editor.isDestroyed) return null;
  const field = nativeTiptapTextFields(projectedBlocks(editor.state.doc))
    .find((candidate) => candidate.block.id === held.projection && candidate.field === held.field);
  if (!field) return null;
  const node = editor.view.domAtPos(field.contentFrom).node;
  return (node instanceof HTMLElement ? node : node.parentElement)?.closest<HTMLElement>("[data-rt-editable]") ?? null;
}
