"use client";

import { useCallback, useEffect, useId, useLayoutEffect, useMemo, useRef, useState, type ReactNode } from "react";
import { api } from "@/api";
import { onCommentRevision } from "@/lib/commentRevisionEvents";
import { keyCameLast } from "@/lib/lastPress";
import type { Session } from "@/types";
import { commentPropertyId, quoteRange } from "../comments/commentModel";
import { dropNewValueCommentKept, type NewValueCommentPlace } from "../comments/commentDraftsKept";
import { keepCommentDraft, startNewComment } from "../comments/keptDraftQuestion";
import { dockedDiscussionsShow, marginShowsThread, openComments } from "../comments/commentPanelEvents";
import { usePageCommentSummary } from "../page/usePageCommentSummary";
import { CellCommentsContext, cellCommentsShownStore, type CellComments, type CellCommentsShown } from "./cellCommentsContext";
import { CellCommentMarks } from "./CellCommentMarks";
import { useCellThreadReadAhead } from "./cellThreadReadAhead";
import { RowPropertyCommentsPopover } from "./RowPropertyComments";
import { onSameValue, useValueCommentKept } from "./useValueCommentKept";
import { pageReadAlone } from "@/lib/pageReadAlone";

type CellProperty = { id: string; name: string; type?: string; config?: unknown };

// A window opened from a table stands 4px under what it opens from, its
// middle under that one's middle, moved in from the window's edge as far as
// it needs: a value's under its cell's own room inside the cell's end and
// bottom borders, some words' under them, a row's under its count.
// A row's page opens its line's the same (rowPropertyDiscussion.ts).
const WINDOW_GAP = 4;

/** A cell's own room: its box inside its borders. */
function ownRoom(cell: HTMLElement) {
  const box = cell.getBoundingClientRect();
  return new DOMRect(box.left + cell.clientLeft, box.top + cell.clientTop, cell.clientWidth, cell.clientHeight);
}

/** Under what a kept draft's window opens: the words or the cell marked for it, else — its row out of sight — the middle of the window. */
function keptRect(kept: NewValueCommentPlace) {
  if (kept.start !== undefined) {
    const words = document.querySelector('[data-comment-pending="kept"]')?.getBoundingClientRect();
    if (words) return words;
  }
  const cell = document.querySelector<HTMLElement>('[data-table-cell][data-cell-discussing="kept"]');
  return cell ? ownRoom(cell) : new DOMRect(window.innerWidth / 2, window.innerHeight / 3, 0, 0);
}

type NewThread = { kind: "new"; rowId: string; property: CellProperty; quote: string; range: { start: number; end: number }; rect: DOMRect };

type Active =
  | NewThread
  | { kind: "property"; rowId: string; property: CellProperty; quote: string; rect: DOMRect; replyCaret: boolean;
    /** The value had no open discussion as it was pressed: its new thread's field shows at once. */
    fresh: boolean }
  | { kind: "thread"; rowId: string; property: CellProperty; commentId: string; rect: DOMRect }
  | { kind: "row"; rowId: string; rect: DOMRect };

/**
 * The cell comments a database view's cells and row page share
 * (cellCommentsContext.ts). A thread on some of a value's words is marked
 * there by the server, as no edit of the row (comment_cell_anchors.go); the
 * cells show the open threads' marks alone (CellCommentMarks).
 */
export function CellCommentsProvider({ session, containerPageId, workspaceId, canEditPage, canComment, rowId, children }: {
  session: Session | null;
  containerPageId: string;
  workspaceId?: string;
  canEditPage: boolean;
  /** Whether the reader may start or answer discussions here. */
  canComment: boolean;
  /**
   * One row's page opened on its own, whose open discussions are read from
   * the row's own, as its reader may not open the page holding it.
   */
  rowId?: string;
  children: ReactNode;
}) {
  const [active, setActive] = useState<Active | null>(null);
  // A new thread's field left with words in it — by Escape, a press
  // elsewhere, the page left or loaded again — keeps them (commentDraftsKept.ts):
  // started again on the same value or words it is that draft, and anywhere
  // else it asks first whether to go back to it or delete it
  // (keptDraftQuestion.tsx); deleted, nothing new opens. Its words, or its
  // value's cell, stay marked, fainter, until it is taken back up or deleted.
  // On one row's page its list keeps those of whole values (rowPropertyDiscussion.ts).
  const owner = useId(), userId = canComment ? session?.user.id : undefined;
  const lastKept = useValueCommentKept(userId, rowId ? { rowId, on: "words" } : { containerPageId });
  const kept = lastKept && !((active?.kind === "new" || active?.kind === "property") && onSameValue(lastKept, { range: undefined, ...active })) ? lastKept : null;
  const latestKept = useRef(kept); latestKept.current = kept;
  useEffect(() => {
    if (!kept || !userId) return undefined;
    keepCommentDraft(owner, {
      back: () => {
        const at = { rowId: kept.rowId, property: kept.property, quote: kept.quote, rect: keptRect(kept) };
        setActive(kept.start === undefined || kept.end === undefined ? { kind: "property", ...at, replyCaret: true, fresh: true }
          : { kind: "new", ...at, range: { start: kept.start, end: kept.end } });
      },
      drop: () => dropNewValueCommentKept(userId, kept),
    });
    return () => keepCommentDraft(owner, null);
  }, [kept, owner, userId]);
  // The words of the comment last sent from here stay marked until the
  // value they are in brings the thread's own mark.
  const [sentAt, setSentAt] = useState<NewThread | null>(null);
  // Whether something on the page had the focus — a chosen cell, a field —
  // as the last press went down: a value's discussion opened by its cell's
  // "💬 N" then gives its first thread's reply box the caret, and with
  // nothing focused none, the next letter going nowhere. Opened by a key,
  // the focus was on what the key pressed.
  const focusedAtPress = useRef(false);
  useEffect(() => {
    const note = () => {
      const focused = document.activeElement;
      focusedAtPress.current = focused instanceof HTMLElement && focused !== document.body && focused.isConnected;
    };
    document.addEventListener("pointerdown", note, true);
    return () => document.removeEventListener("pointerdown", note, true);
  }, []);
  const begin = useCallback((next: Extract<Active, { kind: "new" | "property" }>) => {
    setSentAt(null);
    if (latestKept.current && onSameValue(latestKept.current, { range: undefined, ...next })) setActive(next);
    else startNewComment(() => setActive(next));
  }, []);
  // The open value discussions of the page's rows, read at once; again when
  // the page's comments move on and when a discussion here closes.
  const [marks, setMarks] = useState<ReadonlyMap<string, { count: number; commentId: string }>>(new Map());
  const [rowCounts, setRowCounts] = useState<ReadonlyMap<string, number>>(new Map());
  // The open threads on some of a value's words, whose marks show.
  const [wordThreads, setWordThreads] = useState<readonly string[]>([]);
  const [marksTurn, setMarksTurn] = useState(0);
  // Whether the open discussions have been read once, so a value without one is known to have none.
  const [marksRead, setMarksRead] = useState(false);
  const own = useRowDiscussionMarks(session, rowId);
  useEffect(() => {
    if (!session || !containerPageId || rowId || pageReadAlone(containerPageId)) return; // none asked of a page read for its databases alone
    const controller = new AbortController();
    void api.listPropertyDiscussions(session, containerPageId, controller.signal).then((result) => {
      setMarks(new Map(result.marks.map((mark) => [`${mark.rowId}:${mark.propertyId}`, { count: mark.count, commentId: mark.commentId }])));
      setRowCounts(new Map((result.rows ?? []).map(({ rowId, count }) => [rowId, count])));
      setWordThreads(result.threads ?? []);
      setMarksRead(true);
    }, () => undefined);
    return () => controller.abort();
  }, [containerPageId, marksTurn, rowId, session]);
  useEffect(() => onCommentRevision((change) => {
    if (change.pageId === containerPageId) setMarksTurn((turn) => turn + 1);
  }), [containerPageId]);
  const shownMarks = own?.marks ?? marks;
  const shownWordThreads = own?.wordThreads ?? wordThreads;
  // A new comment written on a value in its row's page over the view marks
  // the value's cell as its own discussion does: a text's words darker, the
  // page's own words not; its draft kept, as a discussed value is.
  const [draftedBeside, setDraftedBeside] = useState<{ rowId: string; propertyId: string; kept: boolean } | null>(null);
  // The words a new comment is being written on, or its kept draft's.
  const writing = active?.kind === "new" ? active : null;
  const keptOn = kept?.start !== undefined && kept.end !== undefined ? { rowId: kept.rowId, property: kept.property, range: { start: kept.start, end: kept.end } } : null;
  const pendingAt = writing ?? keptOn ?? sentAt;
  const keptValue = kept && !keptOn ? kept : null;
  // What the cells show, each cell reading its own (cellCommentsContext.ts):
  // a press that opens a value's discussion redraws that cell and the window,
  // not the table.
  const shown = useMemo<CellCommentsShown>(() => {
    const discussedIn = new Map<string, string>();
    for (const key of shownMarks.keys()) {
      const at = key.indexOf(":");
      const rowId = key.slice(0, at), propertyId = key.slice(at + 1);
      const before = discussedIn.get(rowId);
      discussedIn.set(rowId, before ? `${before}\n${propertyId}` : propertyId);
    }
    return {
      active: active?.kind === "property" ? { rowId: active.rowId, propertyId: active.property.id }
        : draftedBeside ?? (keptValue && { rowId: keptValue.rowId, propertyId: keptValue.property.id, kept: true }),
      pending: pendingAt ? { rowId: pendingAt.rowId, propertyId: pendingAt.property.id, start: pendingAt.range.start, end: pendingAt.range.end,
        kept: pendingAt === keptOn, sent: pendingAt === sentAt } : null,
      marks: shownMarks,
      discussedIn,
      rowCounts,
    };
  // eslint-disable-next-line react-hooks/exhaustive-deps -- kept says keptOn and keptValue
  }, [active, draftedBeside, kept, rowCounts, sentAt, shownMarks]);
  const [store] = useState(() => cellCommentsShownStore(shown));
  useLayoutEffect(() => store.set(shown), [shown, store]);
  // The ways in stay the same while discussions open and close, reading what they need as it is now.
  const now = useRef({ marksRead, own, shownMarks, shownWordThreads });
  now.current = { marksRead, own, shownMarks, shownWordThreads };
  // A discussed row's threads read as the pointer comes onto it, for its window to show them at the press.
  const openWordThreads = useCallback(() => now.current.shownWordThreads, []);
  useCellThreadReadAhead(session, store, openWordThreads);
  const signedIn = Boolean(session);
  const value = useMemo<CellComments | null>(() => signedIn ? {
    start: (at) => begin({ kind: "new", rowId: at.rowId, property: at.property, quote: at.quote, range: { start: at.start, end: at.end }, rect: at.rect }),
    property: ({ cell, ...at }) => {
      const { marksRead, own, shownMarks } = now.current;
      begin({ kind: "property", ...at, rect: ownRoom(cell), replyCaret: keyCameLast() || focusedAtPress.current,
        fresh: marksRead && !own && !shownMarks.has(`${at.rowId}:${at.property.id}`) });
    },
    drafting: setDraftedBeside,
    // A resolved or deleted thread's words keep its mark unseen: pressed, they
    // open the open thread they share, or nothing.
    // On a wide database page the thread's card beside it is marked instead
    // of a window opening under the words; "모든 토론" docked there opens it.
    open: ({ commentIds, ...at }) => {
      const commentId = commentIds.find((id) => now.current.shownWordThreads.includes(id));
      if (commentId && dockedDiscussionsShow({ pageId: at.rowId, threadIds: [commentId] })) return;
      if (commentId && marginShowsThread(commentId)) openComments({ pageId: at.rowId, threadIds: [commentId], pressedOnly: true });
      else if (commentId) setActive({ kind: "thread", ...at, commentId });
    },
    openRow: (at) => setActive({ kind: "row", ...at }),
    wordsOpen: (commentIds) => commentIds.some((id) => now.current.shownWordThreads.includes(id)),
    canComment,
    shown: store,
  } : null, [begin, canComment, signedIn, store]);
  return (
    <CellCommentsContext.Provider value={value}>
      <CellCommentMarks threadIds={shownWordThreads} />
      {children}
      {active && session ? (
        <RowPropertyCommentsPopover key={active.kind === "new" ? `${active.rowId}:${active.range.start}`
          : active.kind === "property" ? `${active.rowId}:${active.property.id}` : active.kind === "row" ? active.rowId : active.commentId}
          comments={{ containerPageId, rowId: active.rowId, session, workspaceId, canEditPage, canComment, openByProperty: new Map() }}
          property={active.kind === "row" ? undefined : active.property} quote={active.kind === "thread" || active.kind === "row" ? "" : active.quote}
          anchor={{ left: active.rect.left + active.rect.width / 2, top: active.rect.bottom + WINDOW_GAP }} centered
          range={active.kind === "new" ? active.range : undefined} threadId={active.kind === "thread" ? active.commentId : undefined}
          fromWords={active.kind === "thread"} replyCaret={active.kind !== "property" || active.replyCaret} fresh={active.kind === "property" && active.fresh}
          escapeLeaves={active.kind === "new"} onSent={active.kind === "new" ? () => setSentAt(active) : undefined}
          onClose={() => { setActive(null); setMarksTurn((turn) => turn + 1); }} />
      ) : null}
    </CellCommentsContext.Provider>
  );
}

/**
 * One row's open value discussions from its own: the first open one on each
 * whole value, which pressing the value opens, and those on some of a text's
 * words, whose marks show.
 */
function useRowDiscussionMarks(session: Session | null, rowId: string | undefined) {
  const summary = usePageCommentSummary({ pageId: rowId, row: true, session: session ?? undefined });
  return useMemo(() => {
    if (!rowId) return null;
    const marks = new Map<string, { count: number; commentId: string }>();
    const wordThreads: string[] = [];
    const open = summary.threads.filter((thread) => commentPropertyId(thread.body) && !thread.resolved)
      .sort((left, right) => (left.createdAt ?? "").localeCompare(right.createdAt ?? ""));
    for (const thread of open) {
      if (quoteRange(thread.body)) {
        wordThreads.push(thread.id);
        continue;
      }
      const key = `${rowId}:${commentPropertyId(thread.body)}`;
      const mark = marks.get(key);
      marks.set(key, { count: (mark?.count ?? 0) + 1 + (summary.replies.get(thread.id)?.length ?? 0), commentId: mark?.commentId ?? thread.id });
    }
    return { marks: marks as ReadonlyMap<string, { count: number; commentId: string }>, wordThreads: wordThreads as readonly string[] };
  }, [rowId, summary.replies, summary.threads]);
}
