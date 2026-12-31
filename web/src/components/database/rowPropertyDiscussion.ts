import { useCallback, useContext, useEffect, useId, useLayoutEffect, useRef, useState, type RefObject } from "react";
import { giveFocusBack } from "@/lib/focusGiveBack";
import { keyCameLast } from "@/lib/lastPress";
import { holdPropertyDraftRoom } from "../comments/commentPanelEvents";
import { dropNewValueCommentKept } from "../comments/commentDraftsKept";
import { keepCommentDraft, startNewComment } from "../comments/keptDraftQuestion";
import { CellCommentsContext } from "./cellCommentsContext";
import { useValueCommentKept } from "./useValueCommentKept";

// How far under its line a property's discussion opens.
const DISCUSSION_GAP = 4;

/** A property's discussion open under its line. */
export type RowPropertyDiscussion = { propertyId: string; quote: string; left: number; top: number };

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
 * it, by a press elsewhere or Escape, it is kept (commentDraftsKept.ts), and
 * is still as the page is left or loaded again: the card goes, the value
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
export function useRowPropertyDiscussion(listRef: RefObject<HTMLElement | null>, rowId: string, userId: string | undefined,
  openThreads: (propertyId: string) => number) {
  const [discussion, setDiscussion] = useState<RowPropertyDiscussion | null>(null);
  // Whether the open discussion is a new thread's field alone: so it starts
  // where the property has no open threads, as its window then says.
  const [writing, setWriting] = useState(false);
  const lastKept = useValueCommentKept(userId, { rowId, on: "value" });
  const kept = lastKept && !(writing && discussion?.propertyId === lastKept.property.id) ? lastKept : null;
  // Where the last one opened: its draft opens there again.
  const opened = useRef<RowPropertyDiscussion | null>(null);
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
  const placeOf = useCallback((propertyId: string): RowPropertyDiscussion | null => {
    const line = listRef.current?.querySelector<HTMLElement>(`[data-row-property-id="${CSS.escape(propertyId)}"]`);
    const value = line?.querySelector<HTMLElement>("[data-row-property-value]");
    if (!line || !value) return null;
    const box = value.getBoundingClientRect();
    const inset = getComputedStyle(value);
    const left = box.left + (parseFloat(inset.paddingLeft) || 0);
    const right = box.right - (parseFloat(inset.paddingRight) || 0);
    return {
      propertyId,
      quote: (value.innerText || "").replace(/\s+/gu, " ").trim().slice(0, 200),
      left: (left + right) / 2,
      top: line.getBoundingClientRect().bottom + DISCUSSION_GAP,
    };
  }, [listRef]);
  const show = useCallback((place: RowPropertyDiscussion, fresh: boolean) => {
    opened.current = place;
    setWriting(fresh);
    setDiscussion(place);
  }, []);
  const latestKept = useRef(kept); latestKept.current = kept;
  // Opens the kept draft's field again, under the list where its line is folded away.
  const takeUp = useCallback(() => {
    const draft = latestKept.current, list = listRef.current?.getBoundingClientRect();
    if (!draft || !list) return;
    const place = placeOf(draft.property.id) ?? { propertyId: draft.property.id, quote: draft.quote, left: (list.left + list.right) / 2, top: list.bottom };
    show(opened.current?.propertyId === place.propertyId ? { ...opened.current, top: place.top } : place, true);
  }, [listRef, placeOf, show]);
  useEffect(() => {
    if (!kept || !userId) return undefined;
    keepCommentDraft(owner, { back: takeUp, drop: () => dropNewValueCommentKept(userId, kept) });
    return () => keepCommentDraft(owner, null);
  }, [kept, owner, takeUp, userId]);
  useEffect(() => {
    opened.current = null;
    setDiscussion(null);
  }, [rowId]);
  const drafted = writing && discussion !== null || kept !== null;
  useLayoutEffect(() => drafted ? holdPropertyDraftRoom(rowId) : undefined, [drafted, rowId]);
  // Written or kept in a page over the view, the value's cell behind it is marked (CellComments).
  const markCell = useContext(CellCommentsContext)?.drafting;
  const draftedOn = writing && discussion ? discussion.propertyId : kept?.property.id;
  const draftKept = !(writing && discussion);
  useLayoutEffect(() => {
    if (!markCell || !draftedOn) return;
    markCell({ rowId, propertyId: draftedOn, kept: draftKept });
    return () => markCell(null);
  }, [draftKept, draftedOn, markCell, rowId]);

  const open = useCallback((propertyId: string) => {
    const place = placeOf(propertyId);
    if (!place) return false;
    caretBack.current = keyCameLast() ? null : caretAtPress.current;
    caretAtPress.current = null;
    if (latestKept.current?.property.id === propertyId) { takeUp(); return true; }
    const fresh = openThreads(propertyId) === 0;
    if (fresh) startNewComment(() => show(place, true)); else show(place, false);
    return true;
  }, [openThreads, placeOf, show, takeUp]);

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
    /** The property a new comment is being written on (`"writing"`) or kept for (`"kept"`). */
    drafting: (propertyId: string) => writing && discussion?.propertyId === propertyId ? "writing" as const
      : kept?.property.id === propertyId ? "kept" as const : null,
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
