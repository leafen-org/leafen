import { useState } from "react";
import { usePageVisitsRead, withDatabaseVisits, type PageVisitsRead } from "@/components/library/useLibraryData";
import { visitsHereNow, withVisitsHere } from "@/lib/pageVisitsHere";
import { HOME_PATH, usePathname } from "@/lib/router";
import type { Session } from "@/types";

type RecentsRead = {
  workspaceId: string;
  /** Whether what the app first shows is known: "/" waits for its start page (AuthenticatedProductRoute). */
  settled: boolean;
  homeShown: boolean;
  /** How many times Home has shown since the sidebar came up; each reads the list again. */
  homeShows: number;
  /** The page open as the list was read, put at its top. */
  open: string | null;
};

/**
 * The sidebar's "최근 항목" as Notion's keeps it (seen 2026-11-22 in Chrome
 * at 1440 in its test workspace, two tabs at two times): read as the sidebar
 * comes up, with the page the app opens on at its top whatever its visit
 * says (a page loaded by its address heads the list though the server had
 * another visited later), and read again each time Home is shown. Pages
 * opened in between leave it as it is — 30 seconds and more on one, two in a
 * row — and come in at the next read (a page opened from Home heads the list
 * once Home shows again, however soon). Removing visits from the library
 * reads it again too (usePageVisitsRead). The databases pages' bodies hold
 * that the reader opened alone are among them by when (withDatabaseVisits),
 * one the app opens on alone at the top, not its page (Notion's, seen
 * 2026-12-08 in Chrome: "qzxgivo" and "qzxdomb", each loaded by its address)
 * — `openPage` is the row open, that database's then (sidebarOpenRowId).
 * Returns the visits read, the IDs in the order the section lists them,
 * those databases' visits by their IDs, and when each listed was visited.
 */
export function useSidebarRecentsRead(session: Session, workspaceId: string, openPage: string | null) {
  const pathname = usePathname();
  const homeShown = pathname === HOME_PATH || pathname === `${HOME_PATH}/`;
  const settled = pathname !== "/";
  const [read, setRead] = useState<RecentsRead>(() => ({
    workspaceId, settled, homeShown, homeShows: 0, open: settled && !homeShown ? openPage : null,
  }));
  // Worked out as it draws: another workspace starts over, what the app first
  // shows is taken once known, and Home shown anew reads with no page open.
  if (read.workspaceId !== workspaceId) {
    setRead({ workspaceId, settled, homeShown, homeShows: read.homeShows, open: settled && !homeShown ? openPage : null });
  } else if (!read.settled && settled) {
    setRead({ ...read, settled, homeShown, open: homeShown ? null : openPage });
  } else if (read.settled && read.homeShown !== homeShown) {
    setRead({ ...read, homeShown, homeShows: read.homeShows + (homeShown ? 1 : 0), open: homeShown ? null : read.open });
  }
  const visitsRead: PageVisitsRead = usePageVisitsRead(session, workspaceId, `home:${read.homeShows}`);
  // With the visits made here by the time it was asked for that the server
  // may not have kept yet (lib/pageVisitsHere.ts): a page opened just before
  // Home shows is in; one opened after waits for the next read.
  const asked = visitsHereNow().filter((visit) => visit.at <= visitsRead.readAt);
  const visits = withDatabaseVisits(withVisitsHere(visitsRead.list, visitsRead.readAt, session.user.id, workspaceId, asked), visitsRead.databases);
  const ids = visits.map((visit) => visit.pageId);
  const order = read.open ? [read.open, ...ids.filter((id) => id !== read.open)] : ids;
  const openedAlone = new Map(visits.flatMap((visit) => (visit.openedAlone ? [[visit.pageId, visit.openedAlone] as const] : [])));
  const visitedAt = new Map(visits.map((visit) => [visit.pageId, visit.visitedAt] as const));
  return { visitsRead, order, openedAlone, visitedAt };
}
