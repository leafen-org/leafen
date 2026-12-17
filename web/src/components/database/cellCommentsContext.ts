"use client";

import { createContext, useContext, useSyncExternalStore } from "react";

/** A value's property: its type and settings give its icon where a thread quotes the value. */
type CellProperty = { id: string; name: string; type?: string; config?: unknown };

/** The cell whose value is being discussed now, and whether only its draft is kept there. */
type CellDiscussing = { rowId: string; propertyId: string; kept?: boolean };

/**
 * The words a new comment is being written on, or its draft was put away
 * for, which show marked until its draft is deleted, and once it is sent
 * until the value brings its thread's mark.
 */
export type CellCommentPending = { rowId: string; propertyId: string; start: number; end: number; kept: boolean; sent?: boolean };

/**
 * What a database's cells show of their comments, which changes as
 * discussions open, close and are read: each cell reads only its own
 * (useCellDiscussing and the hooks beside it), so a "댓글" pressed redraws the
 * cell it marks and the window it opens, never the whole table.
 */
export type CellCommentsShown = {
  /**
   * The cell whose value is being discussed now, which shows it marked: its
   * own discussion open, or a new comment written on the value in its row's
   * page opened beside or over the view, or its draft kept there (`kept`,
   * marked as a discussed value is; `drafting`).
   */
  active: CellDiscussing | null;
  pending: CellCommentPending | null;
  /**
   * A value's open discussions — how many comments, and the first thread,
   * which pressing the value opens — by `rowId:propertyId`, while any is open.
   */
  marks: ReadonlyMap<string, { count: number; commentId: string }>;
  /**
   * The values with an open discussion, by row, their properties' ids one a
   * line, as a cell keeps its mark while any is open.
   */
  discussedIn: ReadonlyMap<string, string>;
  /** How many comments, replies too, a row's open discussions as a page hold, not those on one of its values. */
  rowCounts: ReadonlyMap<string, number>;
};

/** The shown comments as they are now, and a call each time they change. */
export type CellCommentsShownStore = { get(): CellCommentsShown; subscribe(listener: () => void): () => void; set(next: CellCommentsShown): void };

export function cellCommentsShownStore(first: CellCommentsShown): CellCommentsShownStore {
  let shown = first;
  const listeners = new Set<() => void>();
  return {
    get: () => shown,
    subscribe(listener) {
      listeners.add(listener);
      return () => { listeners.delete(listener); };
    },
    set(next) {
      if (next === shown) return;
      shown = next;
      for (const listener of [...listeners]) listener();
    },
  };
}

/**
 * A database cell's comments: "댓글" in a text cell's selection bar opens a
 * field under the chosen words that starts a thread on the property quoting
 * them; the server marks the words with the thread in the cell's value
 * (comment_cell_anchors.go), which show marked while the thread is open
 * (CellCommentMarks), and pressing them opens that thread under them. The row
 * page's property discussions mark them the same way. It stays the same while
 * discussions open and close; what the cells show of them is in `shown`.
 */
export type CellComments = {
  start(at: { rowId: string; property: CellProperty; quote: string; start: number; end: number; rect: DOMRect }): void;
  /** A cell's "댓글" under the pointer: a discussion on the whole value, under the cell pressed. */
  property(at: { rowId: string; property: CellProperty; quote: string; cell: HTMLElement }): void;
  /** A new comment is being written on a value in its row's page over the view, or its draft kept there, or neither now. */
  drafting(at: CellDiscussing & { kept: boolean } | null): void;
  /**
   * Words pressed that threads were left on: the first of them still open,
   * as the open one opens where a resolved one overlaps it; with
   * none open, nothing.
   */
  open(at: { rowId: string; property: CellProperty; commentIds: readonly string[]; rect: DOMRect }): void;
  /** A row's comment count pressed: its discussions, under the count. */
  openRow(at: { rowId: string; rect: DOMRect }): void;
  /** Whether any of these threads is open on some of a value's words, which then show marked. */
  wordsOpen(commentIds: readonly string[]): boolean;
  /** Whether this reader may start a discussion here. */
  canComment: boolean;
  shown: CellCommentsShownStore;
};

export const CellCommentsContext = createContext<CellComments | null>(null);

const NONE: CellCommentsShown = { active: null, pending: null, marks: new Map(), discussedIn: new Map(), rowCounts: new Map() };
const unwatched = () => () => undefined;

/** What a cell reads of the shown comments, drawn again only when that changes. */
function useShown<T>(read: (shown: CellCommentsShown) => T): T {
  const store = useContext(CellCommentsContext)?.shown;
  return useSyncExternalStore(store ? store.subscribe : unwatched, () => read(store ? store.get() : NONE));
}

/** The row's cell whose value is being discussed now, if any is. */
export function useRowDiscussing(rowId: string): CellDiscussing | null {
  return useShown((shown) => shown.active?.rowId === rowId ? shown.active : null);
}

/** Whether a cell's value is being discussed now: "kept" while only its draft is kept. */
export function useCellDiscussing(rowId: string, propertyId: string): "true" | "kept" | undefined {
  return useShown((shown) => shown.active?.rowId === rowId && shown.active.propertyId === propertyId ? shown.active.kept ? "kept" : "true" : undefined);
}

/** The row's values with an open discussion, their properties' ids one a line (discussedValue). */
export function useDiscussedIn(rowId: string): string {
  return useShown((shown) => shown.discussedIn.get(rowId) ?? "");
}

/** Whether a property is among a row's values with an open discussion (useDiscussedIn). */
export function discussedValue(discussed: string, propertyId: string) {
  return discussed.split("\n").includes(propertyId);
}

/** Whether a value has an open discussion, as a card marks it as a table's cell. */
export function useCellDiscussed(rowId: string, propertyId: string): boolean {
  return useShown((shown) => discussedValue(shown.discussedIn.get(rowId) ?? "", propertyId));
}

/** How many comments a value's open discussions hold, which its "댓글" shows; none while none is open. */
export function useCellDiscussionCount(rowId: string, propertyId: string): number | undefined {
  return useShown((shown) => shown.marks.get(`${rowId}:${propertyId}`)?.count);
}

/** How many comments, replies too, a row's open discussions as a page hold. */
export function useRowCommentCount(rowId: string): number {
  return useShown((shown) => shown.rowCounts.get(rowId) ?? 0);
}

/** The words of a cell's value a new comment is being written on, or its draft kept for. */
export function useCellCommentPending(rowId: string, propertyId: string): CellCommentPending | null {
  return useShown((shown) => shown.pending?.rowId === rowId && shown.pending.propertyId === propertyId ? shown.pending : null);
}

/**
 * Whether the reader may comment on the database's page, read only or not:
 * a reader who may only read gets no "댓글" on its cells, as cells don't
 * answer a read-only guest's press. Without a page that says, a
 * read-only database takes no comments.
 */
export const DatabaseCommentAccessContext = createContext(false);
