import type { MouseEvent } from "react";
import type { CellComments } from "./cellCommentsContext";
import { commentMarkAt } from "./RichTextCellShown";

/**
 * A press on a value that only shows here — a reader's, a locked row's —
 * opens the thread on the words it landed on, as a press on them in a value
 * being written does (pressedCommentMark): in a text value's box
 * (ReadOnlyValueBox), and on a title's words in a table at once. Words that
 * take no press themselves (cellReadOnly.ts) are found under the press's
 * point. Returns whether it opened one.
 */
export function openShownCellMark(event: MouseEvent<HTMLElement>, comments: CellComments | null, rowId: string,
  property: { id: string; name: string; type?: string; config?: unknown }) {
  if (!comments || event.button !== 0 || event.shiftKey || event.metaKey || event.ctrlKey || event.altKey) return false;
  // Words chosen by a drag open nothing, as in a written cell.
  if (window.getSelection()?.isCollapsed === false) return false;
  const marked = commentMarkAt(event.currentTarget, event.clientX, event.clientY);
  if (!marked) return false;
  comments.open({ rowId, property: { id: property.id, name: property.name, type: property.type, config: property.config },
    commentIds: marked.ids, rect: marked.mark.getBoundingClientRect() });
  return true;
}
