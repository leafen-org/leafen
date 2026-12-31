import { useEffect, useState } from "react";
import { newValueCommentsKept, onNewValueCommentsKept, type NewValueCommentPlace } from "../comments/commentDraftsKept";

/** Which values' new comments: of one row or of the rows on a page, and on whole values or on words of them alone. */
type Where = { rowId?: string; containerPageId?: string; on?: "value" | "words" };

/**
 * The new comment kept on a database's value, the last written of those
 * `where` says, whether it is written on now or was left with words or files
 * in it — by a press beside its field, the page left or loaded again; none
 * for null. It stays the same while its words are typed.
 */
export function useValueCommentKept(userId: string | undefined, { rowId, containerPageId, on }: Where): NewValueCommentPlace | null {
  const read = () => userId ? newValueCommentsKept(userId).find((place) => (!rowId || place.rowId === rowId)
    && (!containerPageId || place.containerPageId === containerPageId) && (!on || (place.start === undefined) === (on === "value"))) ?? null : null;
  const [kept, setKept] = useState(read);
  useEffect(() => {
    const again = () => setKept((now) => {
      const next = read();
      return JSON.stringify(next) === JSON.stringify(now) ? now : next;
    });
    again();
    return onNewValueCommentsKept(again);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [containerPageId, on, rowId, userId]);
  return kept;
}

/** Whether a comment is written on the value, or the words of it, a draft is kept for. */
export const onSameValue = (kept: NewValueCommentPlace, at: { rowId: string; property: { id: string }; range?: { start: number; end: number } }) => kept.rowId === at.rowId
  && kept.property.id === at.property.id && kept.start === at.range?.start && kept.end === at.range?.end;
