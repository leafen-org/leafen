import { useCallback, useContext, useEffect, useId, useLayoutEffect, useRef, useState, type RefObject } from "react";
import { giveFocusBack } from "@/lib/focusGiveBack";
import { keyCameLast } from "@/lib/lastPress";
import type { TextSpan } from "@/lib/types";
import { holdPropertyDraftRoom } from "../comments/commentPanelEvents";
import { keepCommentDraft, startNewComment } from "../comments/keptDraftQuestion";
import { CellCommentsContext } from "./cellCommentsContext";

// How far under its line a property's discussion opens.
const DISCUSSION_GAP = 4;

type Place = { propertyId: string; quote: string; left: number; top: number };
/** A property's discussion open under its line, a new thread's draft put away before back in its field. */
export type RowPropertyDiscussion = Place & { draft?: readonly TextSpan[] };

/**
 * The discussion a database page's property list opens under one of its
 * properties, and the new comment written there and kept.
 *
 * It opens 4px under the property's line, its middle under the middle of the
 * value's own room (the value's cell inside its insets), a new thread quoting
 * the value as it shows. Started at the value's own start, it lay
 * over the next line's value: the last property of a page couldn't be pressed
 * under it.
 *
 * A new comment being written there counts as a discussion of the property:
 * its value is marked — a text's words darker, any other value as a discussed
 * one; in a peek over the view a text not at all, its cell behind marked
 * instead — its line's mark "💬 1" has a yellow dot, and a page wide enough
 * for discussions beside its text makes room for it as for a block's — its
 * text moving left while the card stays where it opened. Left with words in
 * it, by a press elsewhere or Escape, it is kept: the card goes, the value
 * stays marked as a discussed one (a text in a peek not, its cell behind it
 * is), the mark keeps its dot and the page its room, and its mark, its
 * value's "댓글" or its name's menu's opens it again where it opened, its words
 * back; emptied and left, it goes with them all. It is the one draft a new
 * comment anywhere asks about (keptDraftQuestion.tsx).
 *
 * A new thread sent on a page with room beside its text gives the caret back
 * where it stood as the press that opened it went down — the title's end, a
 * line of the page's text — and one sent from a card under the line, on a
 * narrower page or in a side peek, leaves it on nothing.
 */
export function useRowPropertyDiscussion(listRef: RefObject<HTMLElement | null>, rowId: string,
  openThreads: (propertyId: string) => number) {
  const [discussion, setDiscussion] = useState<RowPropertyDiscussion | null>(null);
  // Whether the open discussion is a new thread's field alone: so it starts
  // where the property has no open threads, as its window then says.
  const [writing, setWriting] = useState(false);
  const [kept, setKept] = useState<Place & { draft: readonly TextSpan[] } | null>(null);
  const owner = useId();
  // The caret as the last press on the list went down, before the press's
  // control took the focus, and the one a sent thread gives it back to.
  const caretAtPress = useRef<HTMLElement | null>(null);
  const caretBack = useRef<HTMLElement | null>(null);
  useEffect(() => {
    const note = (event: PointerEvent) => {
      const list = listRef.current;
      if (list && event.target instanceof Node && list.contains(event.target)) caretAtPress.current = caretOutside(list);
    };
    document.addEventListener("pointerdown", note, true);
    return () => document.removeEventListener("pointerdown", note, true);
  }, [listRef]);
  const lineBottom = useCallback((propertyId: string) => listRef.current
    ?.querySelector<HTMLElement>(`[data-row-property-id="${CSS.escape(propertyId)}"]`)?.getBoundingClientRect().bottom, [listRef]);
  const takeUp = useCallback((draft: Place & { draft: readonly TextSpan[] }) => {
    const bottom = lineBottom(draft.propertyId);
    keepCommentDraft(owner, null);
    setKept(null);
    setWriting(true);
    setDiscussion({ ...draft, top: bottom === undefined ? draft.top : bottom + DISCUSSION_GAP });
  }, [lineBottom, owner]);
  const keep = useCallback((place: Place, draft: TextSpan[]) => {
    const next = { ...place, draft };
    setKept(next);
    setDiscussion(null);
    keepCommentDraft(owner, { back: () => takeUp(next), drop: () => setKept(null) });
  }, [owner, takeUp]);
  useEffect(() => () => keepCommentDraft(owner, null), [owner]);
  useEffect(() => {
    setDiscussion(null);
    setKept(null);
    keepCommentDraft(owner, null);
  }, [owner, rowId]);
  const drafted = writing && discussion !== null || kept !== null;
  useLayoutEffect(() => drafted ? holdPropertyDraftRoom(rowId) : undefined, [drafted, rowId]);
  // Written or kept in a page over the view, the value's cell behind it is marked (CellComments).
  const markCell = useContext(CellCommentsContext)?.drafting;
  const draftedOn = writing && discussion ? discussion.propertyId : kept?.propertyId;
  const draftKept = !(writing && discussion);
  useLayoutEffect(() => {
    if (!markCell || !draftedOn) return;
    markCell({ rowId, propertyId: draftedOn, kept: draftKept });
    return () => markCell(null);
  }, [draftKept, draftedOn, markCell, rowId]);

  const latestKept = useRef(kept); latestKept.current = kept;
  const open = useCallback((propertyId: string) => {
    const line = listRef.current?.querySelector<HTMLElement>(`[data-row-property-id="${CSS.escape(propertyId)}"]`);
    const value = line?.querySelector<HTMLElement>("[data-row-property-value]");
    if (!line || !value) return false;
    caretBack.current = keyCameLast() ? null : caretAtPress.current;
    caretAtPress.current = null;
    const draft = latestKept.current;
    if (draft?.propertyId === propertyId) { takeUp(draft); return true; }
    const box = value.getBoundingClientRect();
    const inset = getComputedStyle(value);
    const left = box.left + (parseFloat(inset.paddingLeft) || 0);
    const right = box.right - (parseFloat(inset.paddingRight) || 0);
    const place = {
      propertyId,
      quote: (value.innerText || "").replace(/\s+/gu, " ").trim().slice(0, 200),
      left: (left + right) / 2,
      top: line.getBoundingClientRect().bottom + DISCUSSION_GAP,
    };
    const fresh = openThreads(propertyId) === 0;
    const show = () => { setWriting(fresh); setDiscussion(place); };
    if (fresh) startNewComment(show); else show();
    return true;
  }, [listRef, openThreads, takeUp]);

  return {
    discussion,
    open,
    close: useCallback(() => setDiscussion(null), []),
    /** A new thread was sent from it. */
    sent: useCallback(() => {
      const back = caretBack.current;
      caretBack.current = null;
      if (back && listRef.current?.closest('[data-margin-discussions="true"]')) giveFocusBack({ to: back, keepScroll: true, when: focusOnNothing });
    }, [listRef]),
    /** The window says whether it is a new thread's field alone, once it knows. */
    setWriting,
    /** Its words left in the field as it goes. */
    keep: useCallback((draft: TextSpan[]) => { if (discussion) keep(discussion, draft); }, [discussion, keep]),
    /** The property a new comment is being written on (`"writing"`) or kept for (`"kept"`). */
    drafting: (propertyId: string) => writing && discussion?.propertyId === propertyId ? "writing" as const
      : kept?.propertyId === propertyId ? "kept" as const : null,
  };
}

// The field holding the caret outside the list: the title, the page's text.
function caretOutside(list: HTMLElement): HTMLElement | null {
  const active = document.activeElement;
  return active instanceof HTMLElement && !list.contains(active) && active.isContentEditable ? active : null;
}

function focusOnNothing() {
  const active = document.activeElement;
  return !active || active === document.body || !active.isConnected;
}
