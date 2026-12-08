import { useEffect, useSyncExternalStore } from "react";
import { searchWorkspaceAfterProjection } from "@/lib/workspaceSearchService";
import type { Page, Session } from "@/types";
import type { CrumbMenuList } from "./TopBarCrumbMenu";

/**
 * A database's page as a piece of a path — the page's own on its page, a
 * page's above one under it — lists its database's other pages as the pointer
 * rests on it, as Notion's does (seen 2026-12-07 in Chrome at 1440, dpr 1, two
 * tabs at two times, a database of 25 pages and an inline one of three):
 * "〈database〉의 기타 페이지" over the piece's page first, then four more, then
 * "페이지 더 보기", which opens the database; its view's filter and sorts
 * don't apply, the view's own order neither. They are one search of its
 * source, whose order past the piece's page differed between seven hovers;
 * here it is search's order of a database's pages, the last edited first.
 * Six are read: the menu shows five and, with any left, the way to the rest.
 */
const READ = 6;

const reads = new Map<string, readonly Page[]>();
/** A source's read under way, with how many open menus wait for it. */
const reading = new Map<string, { controller: AbortController; holders: number }>();
const listeners = new Set<() => void>();
let version = 0;

function subscribe(listener: () => void) {
  listeners.add(listener);
  return () => void listeners.delete(listener);
}

/**
 * Reads a source's pages again — as the pointer comes to its piece too, so
 * they are there by the time the menu opens — the last read standing till
 * then. Templates aren't its pages. The read goes through the workspace
 * search, which asks on while the server's index is still catching up, so a
 * busy server's first "still indexing" answer doesn't leave the menu with its
 * own row only. The returned call lets the read go: once no open menu waits
 * for it, it is stopped.
 */
export function readCrumbRows(session: Session | undefined, workspaceId: string, dataSourceId: string): () => void {
  const key = `${workspaceId}:${dataSourceId}`;
  if (!session) return () => undefined;
  let read = reading.get(key);
  if (read) {
    read.holders += 1;
  } else {
    const controller = new AbortController();
    const started = { controller, holders: 1 };
    read = started;
    reading.set(key, started);
    void searchWorkspaceAfterProjection(session, workspaceId, "", {
      limit: READ, filterParams: { dataSource: dataSourceId, sort: "edited_desc" }, signal: controller.signal,
    })
      .then((answer) => {
        if (controller.signal.aborted) return;
        reads.set(key, answer.results.filter(({ row }) => row?.dataSourceId === dataSourceId && !row.template).map(({ page }) => page));
        version += 1;
        for (const listener of listeners) listener();
      }, () => undefined)
      .finally(() => {
        if (reading.get(key) === started) reading.delete(key);
      });
  }
  const held = read;
  let released = false;
  return () => {
    if (released) return;
    released = true;
    held.holders -= 1;
    if (held.holders > 0) return;
    if (reading.get(key) === held) reading.delete(key);
    held.controller.abort();
  };
}

/** A source's pages as last read, the read asked again as the menu opens and let go as it closes; none while `dataSourceId` is. */
export function useCrumbRows(session: Session | undefined, workspaceId: string, dataSourceId: string | undefined) {
  useSyncExternalStore(subscribe, () => version, () => version);
  useEffect(() => {
    if (dataSourceId) return readCrumbRows(session, workspaceId, dataSourceId);
  }, [dataSourceId, session, workspaceId]);
  return dataSourceId ? reads.get(`${workspaceId}:${dataSourceId}`) : undefined;
}

/**
 * The menu of a database's page's piece: its database's other pages, under
 * the name of the piece its page is listed under, the piece's own page first
 * — an empty one's blank page mark as read, which the path's piece doesn't
 * know. Past five, its last row opens that piece's database.
 */
export function crumbRowsList(piece: Page, read: readonly Page[] | undefined, head: string, href: string): CrumbMenuList {
  const own = read?.find(({ id }) => id === piece.id);
  const others = (read ?? []).filter((page) => page !== own);
  const first = own?.hasContent === undefined ? piece : { ...piece, hasContent: own.hasContent };
  return { head, rows: [first, ...others].map((page) => ({ id: page.id, page })), database: { href } };
}
