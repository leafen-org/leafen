import { useCallback, useEffect, useRef, useState, useSyncExternalStore } from "react";
import type { CommentQuotePlaces } from "./commentQuotePlaces";
import { askCaretForNewComment } from "../editor/openedFieldCaret";
import { startNewComment } from "./keptDraftQuestion";

export const OPEN_COMMENTS_EVENT = "leafen:open-comments";

export type OpenCommentsDetail = {
  activeCommentId?: string;
  /** Opened at the comment's address (a notice, a link): its thread opens with no ring on it. */
  quiet?: boolean;
  /** Every discussion of the page, resolved ones too ("All discussions"). */
  all?: boolean;
  blockId?: string | null;
  /** Starts a new comment on the block — its handle's or the selected text's "Comment". */
  compose?: boolean;
  /** The words it quotes take no pending mark while it is written, as from a phone's tools. */
  unmarked?: boolean;
  /**
   * The new comment's field opens under the words with the caret left where
   * it is, what is typed going on there: asked as the last reaction is taken
   * back from a discussion's chips beside its words (MarginReactionEntry).
   */
  keepCaret?: boolean;
  /** It takes up the draft kept there, and asks nothing about it (keptNewComment.ts). */
  resumed?: boolean;
  /** The threads on the text that was pressed: only they show, and the caret stays in the text. */
  threadIds?: readonly string[];
  /** Opened by the block's 💬 mark: the one discussion there takes the caret in its reply field (markCardReply.ts). */
  toReply?: boolean;
  /** A simple table's rows, whose discussions its own mark opens with its own. */
  tableRowIds?: readonly string[];
  /** The discussion a comment's address (a notice, a link) or the bar's list opened: a wide page opens its margin card alone. */
  linkedThreadId?: string;
  /**
   * Opened at a copied link, or at the address the page was loaded with: its
   * block is chosen and its card gives no field the caret (commentLinks.ts).
   */
  chosen?: boolean;
  /** Words of a database value pressed (`threadIds`): their margin card is marked, not opened. */
  pressedOnly?: boolean;
  /** The discussion's words all went while its margin card was open: it stays open in a card under where they stood (wordsGoneCard.ts). */
  wordsGone?: boolean;
  initialQuote?: string;
  initialQuoteEnd?: number;
  initialQuoteStart?: number;
  /** Where the quote lies beyond the block's own text: its caption, the blocks it runs on into. */
  initialQuotePlaces?: CommentQuotePlaces;
  pageId: string;
};

// The asks a wide page's margin took, its card opening beside the block (useMarginCompose).
const takenBeside = new WeakSet<OpenCommentsDetail>();
// Whether the last opening at each comment's address chose its block (`chosen`), for the card under the block.
const addressChosen = new Map<string, boolean>();

// "모든 토론" docked beside its page, which opens a discussion pressed in the page in itself (useDockedDiscussions).
let dockedTake: ((detail: OpenCommentsDetail) => boolean) | null = null;
export function dockDiscussions(take: (detail: OpenCommentsDetail) => boolean) {
  dockedTake = take;
  return () => { if (dockedTake === take) dockedTake = null; };
}

/** Whether "모든 토론" docked beside the page took what `detail` asks, showing the discussion there. */
export function dockedDiscussionsShow(detail: OpenCommentsDetail): boolean {
  return dockedTake?.(detail) ?? false;
}

/**
 * Opens what `detail` asks; whether something beside the page took it, over which nothing
 * else shows it: "모든 토론" docked there, or a wide page's margin, its card beside the block.
 */
export function openComments(detail: OpenCommentsDetail): boolean {
  if (dockedDiscussionsShow(detail)) return true;
  if (!detail.compose || !detail.blockId || detail.keepCaret || detail.resumed) return opened(detail);
  // With a draft kept, a new comment asks about it first (keptDraftQuestion.tsx).
  let beside = false;
  startNewComment(() => { beside = opened(detail); }, detail);
  return beside;
}

function opened(detail: OpenCommentsDetail): boolean {
  // A new comment's box: what is typed from now until it has the caret waits for it (openedFieldCaret).
  if (detail.compose && !detail.keepCaret) askCaretForNewComment();
  if (detail.quiet && detail.activeCommentId) addressChosen.set(detail.activeCommentId, detail.chosen === true);
  window.dispatchEvent(new CustomEvent<OpenCommentsDetail>(OPEN_COMMENTS_EVENT, { detail }));
  return takenBeside.has(detail);
}

/**
 * What an opening asks of the discussion panel, the same wherever a page or
 * a database page draws it: the block, the threads on the words pressed and
 * a simple table's rows, a new comment and the words it quotes, and the
 * comment it opens at — `quiet` when its address opened it, its thread then
 * without a ring and, with `chosen`, its block chosen and no field given the
 * caret (commentLinks.ts).
 */
export function commentsPanelAsks(detail: OpenCommentsDetail) {
  return {
    blockId: detail.blockId, all: detail.all, compose: detail.compose, unmarked: detail.unmarked, keepCaret: detail.keepCaret,
    activeCommentId: detail.activeCommentId, activeQuiet: detail.quiet, threadIds: detail.threadIds, tableRowIds: detail.tableRowIds,
    toReply: detail.toReply,
    initialQuote: detail.initialQuote, initialQuoteStart: detail.initialQuoteStart, initialQuoteEnd: detail.initialQuoteEnd,
    initialQuotePlaces: detail.initialQuotePlaces,
  };
}

/** The panel is drawn anew for an opening that asks another thing of it. */
export function commentsPanelKey(detail: OpenCommentsDetail) {
  return `${detail.pageId}:${detail.all ? "all" : detail.blockId ?? "page"}:${detail.activeCommentId ?? ""}:${detail.threadIds?.join(",") ?? ""}:${detail.compose ? "new" : ""}`;
}

/** Whether the comment's discussion was last opened at its address with its block chosen (`chosen`). */
export function addressOpenChose(commentId: string | undefined) {
  return Boolean(commentId && addressChosen.get(commentId));
}

// The kinds whose block "댓글" marks none of their words (openBlockComment).
const UNMARKED_BLOCK_COMMENTS: ReadonlySet<string> = new Set(["code", "callout"]);

/**
 * A block's own "Comment" is a comment on all its text; a
 * block without text has none to mark.
 *
 * A code block's or a callout's is on the block itself: its words are the
 * quote, none of them marked.
 */
export function openBlockComment(pageId: string, blockId: string, text: string, unmarked = false, kind?: string) {
  const words = !text.trim() ? {} : kind && UNMARKED_BLOCK_COMMENTS.has(kind) ? { initialQuote: text }
    : { initialQuote: text, initialQuoteStart: 0, initialQuoteEnd: text.length };
  openComments({ pageId, blockId, compose: true, ...(unmarked ? { unmarked } : {}), ...words });
}

// The discussions whose cards are open: their text is marked darker.
const NO_THREADS: readonly string[] = [];
let activeThreads = NO_THREADS;
const activeThreadListeners = new Set<() => void>();

export function setActiveCommentThreads(ids: readonly string[]) {
  if (activeThreads.length === ids.length && activeThreads.every((id, index) => id === ids[index])) return;
  activeThreads = ids.length ? ids : NO_THREADS;
  activeThreadListeners.forEach((listener) => listener());
}

export function useActiveCommentThreads() {
  return useSyncExternalStore((listener) => {
    activeThreadListeners.add(listener);
    return () => activeThreadListeners.delete(listener);
  }, () => activeThreads);
}

/**
 * The text these threads were left on. A press there isn't a press outside
 * their card: it reaches the text, so its caret lands and a double press
 * selects a word with the card still open, and it can open another card in
 * one go.
 */
export function discussionMarks(threadIds: readonly string[]) {
  return threadIds.flatMap((id) => [...document.querySelectorAll(
    `:is([data-rt-editable], [data-rich-cell-text], [data-rich-cell-editor]) [data-comment-id~="${CSS.escape(id)}"]`)]);
}

// The discussions a wide page's margin shows as cards: pressing the words of
// a database value they are on marks the card instead of opening a window
// under the value.
let marginThreads: ReadonlySet<string> = new Set();
export function setMarginThreads(ids: readonly string[]) { marginThreads = new Set(ids); }
export function marginShowsThread(id: string) { return marginThreads.has(id); }

// A database page's property comment being written, or kept with words in
// it, has its page make room beside its text for it as a block's new comment
// does, by its row (MarginDiscussions), though its card opens under the value
const propertyDrafts = new Map<string, number>();
const propertyDraftListeners = new Set<() => void>();
export function holdPropertyDraftRoom(rowId: string) {
  propertyDrafts.set(rowId, (propertyDrafts.get(rowId) ?? 0) + 1);
  propertyDraftListeners.forEach((listener) => listener());
  return () => {
    const left = (propertyDrafts.get(rowId) ?? 1) - 1;
    if (left > 0) propertyDrafts.set(rowId, left); else propertyDrafts.delete(rowId);
    propertyDraftListeners.forEach((listener) => listener());
  };
}
export function usePropertyDraftRoom(rowId: string | undefined) {
  return useSyncExternalStore((listener) => {
    propertyDraftListeners.add(listener);
    return () => propertyDraftListeners.delete(listener);
  }, () => Boolean(rowId && propertyDrafts.has(rowId)), () => false);
}

/**
 * A wide page's new comments, written beside their block where the card will
 * stand: `room` is whether the page's margin has room, and the page sends a new
 * comment, or text pressed to read its discussion, there through `compose`.
 */
export function useMarginCompose() {
  const [compose, setCompose] = useState<OpenCommentsDetail | null>(null);
  const closeCompose = useCallback(() => setCompose(null), []);
  const room = useRef(false);
  const setRoom = useCallback((value: boolean) => { room.current = value; }, []);
  /**
   * Takes a new comment or pressed text on a block where the margin has room,
   * which `allowed` may rule out, and a block's discussion opened at its
   * address, or a database page's property's from the bar's list: its card
   * opens beside its block or line, and nothing over the block shows it again.
   */
  const take = useCallback((detail: OpenCommentsDetail, allowed: boolean) => {
    const taken = room.current && !detail.wordsGone && !detail.keepCaret && Boolean(detail.blockId || detail.pressedOnly || detail.linkedThreadId) && (Boolean(detail.linkedThreadId)
      || (allowed && (detail.compose === true || Boolean(detail.threadIds?.length))));
    if (taken) takenBeside.add(detail);
    setCompose(taken ? detail : null);
    return taken;
  }, []);
  return { compose, closeCompose, setRoom, take };
}

// A line of the inbox standing for comments on several discussions opens its
// page with the top bar's "토론" list open.
let askedDiscussions: string | null = null;
const askedDiscussionsListeners = new Set<() => void>();

export function askPageDiscussions(pageId: string) {
  askedDiscussions = pageId;
  askedDiscussionsListeners.forEach((listener) => listener());
}

/** Opens a page's "토론" list when it was asked for, once its button stands (`ready`). */
export function usePageDiscussionsAsked(pageId: string | undefined, ready: boolean, open: () => void) {
  const asked = useSyncExternalStore((listener) => {
    askedDiscussionsListeners.add(listener);
    return () => askedDiscussionsListeners.delete(listener);
  }, () => askedDiscussions, () => null);
  const latest = useRef(open); latest.current = open;
  useEffect(() => {
    if (!pageId || !ready || asked !== pageId) return;
    askedDiscussions = null;
    latest.current();
  }, [asked, pageId, ready]);
}
