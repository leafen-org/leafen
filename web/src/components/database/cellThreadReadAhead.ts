"use client";

import { useEffect } from "react";
import { api } from "@/api";
import { databaseRowCommentServiceFor } from "@/lib/commentService";
import type { Session } from "@/types";
import type { CellCommentsShownStore } from "./cellCommentsContext";

// How long the pointer stays on a row before its discussions are read: one
// passing over rows on its way elsewhere reads none of theirs.
const REST_MS = 60;
const RETRY_MS = 1000;

// A row as each view draws it, and where it names its row.
const ROW = "[data-table-row-id], [data-timeline-table-row-id], [data-list-row-id], [data-row-id]";
const rowIdOf = (row: HTMLElement) => row.dataset.tableRowId ?? row.dataset.timelineTableRowId ?? row.dataset.listRowId ?? row.dataset.rowId ?? "";
const MARKED_WORDS = ":is([data-rich-cell-text], [data-rich-cell-editor]) [data-comment-id]";

/**
 * A row's discussions read once the pointer rests on a row that holds an
 * open one — on a value, on some of a value's words, or on the row as a
 * page — so the window its value's "💬 N", its count or its marked words
 * open shows the threads at the press. Read at the press instead, the
 * threads came a round trip after the window (about 200–400 ms under a
 * NAS's network). The pointer always comes onto the row first: a value's
 * "💬 N" shows only under it. The window then reads them again as it opens
 * (commentService subscribe), so what was read ahead is never what stays.
 */
export function useCellThreadReadAhead(session: Session | null, shown: CellCommentsShownStore, openWordThreads: () => readonly string[]) {
  useEffect(() => {
    if (!session) return;
    const service = databaseRowCommentServiceFor(session, api);
    let pointed = "", timer = 0;
    const discussed = (row: HTMLElement, rowId: string) => {
      const now = shown.get();
      if (now.discussedIn.has(rowId) || (now.rowCounts.get(rowId) ?? 0) > 0) return true;
      const open = openWordThreads();
      return open.length > 0 && [...row.querySelectorAll<HTMLElement>(MARKED_WORDS)]
        .some((words) => (words.dataset.commentId ?? "").split(" ").some((id) => open.includes(id)));
    };
    const over = (event: PointerEvent) => {
      const row = event.target instanceof Element ? event.target.closest<HTMLElement>(ROW) : null;
      const rowId = row ? rowIdOf(row) : "";
      if (rowId === pointed) return;
      pointed = rowId;
      window.clearTimeout(timer);
      if (!row || !rowId) return;
      timer = window.setTimeout(() => {
        if (!row.isConnected || !discussed(row, rowId)) return;
        // Refused, the read is made once more a little later: a refusal no one
        // saw would otherwise be told as the window opens, though its own read
        // then shows the threads. A read already on its way is waited for.
        void service.load(rowId).catch(() => {
          window.setTimeout(() => void service.load(rowId).catch(() => undefined), RETRY_MS);
        });
      }, REST_MS);
    };
    document.addEventListener("pointerover", over, true);
    return () => {
      window.clearTimeout(timer);
      document.removeEventListener("pointerover", over, true);
    };
  }, [openWordThreads, session, shown]);
}
