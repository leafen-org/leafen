import { request } from "@/apiTransport";
import type { Session } from "@/types";

// The ways back that hold their pages rather than stop part way — a page's
// move to another workspace, and a block move whose database is still on
// the page it went to — once one has failed for about a day: for the
// server's administrators, who keep waiting or let it go split, and for the
// readers of the pages one let go left split (internal/app/undo_holds.go), or
// a block move given up after its retries did (block_move_left_split.go).

/** A page or a workspace a move came from or went to; unnamed where the reader can't read it. */
export type UndoHoldPlace = { kind: "page" | "workspace"; id: string; title: string; workspaceId?: string };

/** A kind of thing on one side of a split, how many where counted (0: some), and its database's name. */
export type UndoHoldPart = {
  what: "blocks" | "database" | "views" | "properties" | "rows" | "databaseParts" | "pages" | "content" | "comments" | "databases" | "files" | "other";
  count?: number;
  name?: string;
};

/** Where a way back's data stays if let go where it stands; a copy of blocks (`copy`) left only what it copied, where it went. */
export type UndoHoldSplit = { back: UndoHoldPlace; away: UndoHoldPlace; backParts: UndoHoldPart[]; awayParts: UndoHoldPart[]; copy?: boolean };

export type UndoHoldKind = "block-move" | "page-workspace-move";

export type UndoHold = {
  jobId: string;
  kind: UndoHoldKind;
  /** The page it is about: the page a workspace move moves, or the one a block move took from. */
  page: UndoHoldPlace;
  heldSince: number;
  toldAt: number;
  failures: number;
  waitingAt?: number;
  waitingBy?: string;
  /** The code the move went back for. */
  reason: string;
  /** Its last failure's reference in the server's log. */
  reference: string;
  split: UndoHoldSplit;
  /** Its page or what stays where couldn't be read: `split` then says nothing, and the rest is as read. */
  splitUnread?: boolean;
};

const holdPath = (jobId: string) => `/admin/held-undos/${encodeURIComponent(jobId)}`;

export function listUndoHolds(session: Session, signal?: AbortSignal) {
  return request<{ items: UndoHold[] }>("/admin/held-undos", { method: "GET", signal }, session);
}

export function waitUndoHold(session: Session, jobId: string) {
  return request<{ jobId: string; waitingAt: number }>(`${holdPath(jobId)}/wait`, { method: "POST", body: "{}" }, session);
}

export function letGoUndoHold(session: Session, jobId: string) {
  return request<{ jobId: string }>(`${holdPath(jobId)}/let-go`, { method: "POST", body: "{}" }, session);
}

/**
 * A split a page was left in, by the move's job, let go by an administrator
 * or given up by the server itself; the page's own read says them
 * (lib/pageSplits.ts).
 */
export type UndoSplitNote = { jobId: string; kind: UndoHoldKind; letGoAt: number; byAdministrator?: boolean; split: UndoHoldSplit };
