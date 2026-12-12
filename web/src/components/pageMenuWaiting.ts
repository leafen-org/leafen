import { useConnectionKnownLost } from "@/lib/offlinePill";

/**
 * The rows of a page's "⋯" that wait for the server: true dims a row, so it
 * does nothing pressed, and leaves out "연결 ›".
 */
export type PageMenuWaiting = {
  duplicate?: boolean; export?: boolean; wiki?: boolean; updates?: boolean; history?: boolean; readLog?: boolean; connections?: boolean;
};

const WAITING: PageMenuWaiting = { duplicate: true, export: true, wiki: true, updates: true, history: true, readLog: true, connections: true };
const NONE: PageMenuWaiting = {};

/**
 * Which rows of a page's "⋯" wait for the server while the connection is
 * known lost — as the foot notice says it, once Leafen's quiet seconds have
 * passed (offlinePill.ts) — and none the moment it is back: duplicating, the
 * export, turning into a wiki or back, the page's updates, its history and
 * Leafen's read log, which the server keeps as it does the history, dimmed,
 * and "연결 ›" left out, with no reason beside them.
 */
export function usePageMenuWaiting(): PageMenuWaiting {
  return useConnectionKnownLost() ? WAITING : NONE;
}
