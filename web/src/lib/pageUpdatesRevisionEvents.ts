import { useEffect, useState } from "react";
import { onRoomReturn } from "./commentRefreshEvents";

// A page's updates panel reads its updates when it opens. Once something it
// lists is committed — the person's typing in another tab, another person,
// the API, an agent through MCP — the server tells the page's room the
// updates' revision (page_updates_room_word.go), and a panel open on the
// page reads its updates again, as the page itself takes the change: the new
// ones come in (pageUpdatesReadAgain.ts) within seconds — an API edit, another
// tab's edit, a lock (the panel once kept what it read until it was opened
// again).

const PAGE_UPDATES_REVISION_EVENT = "leafen:page-updates-revision";

type PageUpdatesRevision = { pageId: string; revision: number };

/** The updates' revision the server's own awareness state tells the room, if it tells one. */
export function announcedPageUpdatesRevision(state: unknown) {
  const revision = (state as { leafenUpdates?: { revision?: unknown } } | null)?.leafenUpdates?.revision;
  return typeof revision === "number" && Number.isSafeInteger(revision) && revision > 0 ? revision : 0;
}

/** Tells a panel open on a page's updates that they moved on. */
export function announcePageUpdatesRevision(pageId: string, revision: number) {
  if (typeof window === "undefined") return;
  window.dispatchEvent(new CustomEvent<PageUpdatesRevision>(PAGE_UPDATES_REVISION_EVENT, { detail: { pageId, revision } }));
}

/**
 * How many times a page's updates moved on since its panel opened: told by
 * its room, or its room back after it closed, which was told nothing meanwhile.
 */
export function usePageUpdatesTurn(pageId: string) {
  const [turn, setTurn] = useState(0);
  useEffect(() => {
    if (typeof window === "undefined") return;
    const next = () => setTurn((current) => current + 1);
    const handle = (event: Event) => {
      if ((event as CustomEvent<PageUpdatesRevision>).detail?.pageId === pageId) next();
    };
    window.addEventListener(PAGE_UPDATES_REVISION_EVENT, handle);
    const stopReturns = onRoomReturn(pageId, next);
    return () => {
      window.removeEventListener(PAGE_UPDATES_REVISION_EVENT, handle);
      stopReturns();
    };
  }, [pageId]);
  return turn;
}
