import { TextSelection, type Transaction } from "@tiptap/pm/state";

/**
 * Where writing goes on once an inline equation's window closes, however it
 * closes — Done, Escape or a press beside it: right after the equation, or
 * after the words left as they were, nothing chosen. `end` is their end. A
 * letter typed next goes in there: neither where the caret stood before the
 * press that opened the window, nor in the place of an equation left chosen.
 * One rule for a page's line, a table's cell, a caption, a comment's box, a
 * database's text and a title.
 */
export function caretAfterEquation(tr: Transaction, end: number): Transaction {
  return tr.setSelection(TextSelection.create(tr.doc, end));
}
