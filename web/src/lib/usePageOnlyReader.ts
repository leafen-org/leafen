import { useEffect, useState, useSyncExternalStore } from "react";
import { PUBLIC_CONTENT_CHANGED_EVENT } from "@/components/page/pageShareEvents";
import { publicMutationService } from "./publicMutationService";
import type { PublicMutationState } from "@/publicMutationWire.generated";
import { LeafenApiError } from "@/apiTransport";
import { answeredUnlessAway, isServerUnreachable } from "./serverReach";
import { onServerAnswersAgain, serverAskSignal } from "./serverAnswers";
import { usePageSharingRevision } from "./pageSharingEvents";
import { keepRowPageReads, readKeptRowPage } from "./keptRowPage";
import type { KeptRowPage } from "./localFirstProductCache";
import { afterNextPaint } from "./afterPress";
import { pageMapOf } from "./pageIndex";
import { parentChain } from "./parentChain";
import { useProductPagesSelect } from "@/components/product/productPagesStore";
import type { Page, Session } from "@/types";
import { webLinkOpens } from "./pageTurnedOff";

/** How far a page reaches, for its share button: only its reader, people it is shared with, everyone in its workspace, anyone with a web link, or a published site. */
export type PageReach = "private" | "people" | "workspace" | "web" | "site";

// What this tab last heard, for a page come back to while the server is
// silent; and kept with the page's copy here (keptRowPage.ts), for a page
// opened without the server (2026-11-11: offline, a page's top bar lost the
// lock beside "공유" and its "개인 페이지" once the tab was reloaded).
const lastKnown = new Map<string, PageReach>();

// The pages, as their summary last said, that are another person's private
// pages — shared with the reader, or under one shared with them: moved among
// the reader's private pages, such a page becomes the reader's alone
// (heldByAnotherNow).
const anothersPrivate = new Map<string, boolean>();

// Each page's address on the site it is on the web by, its own or that of a page above it, "" for none, as its
// summary last said, for each person: the bar over the page reads it here (usePageSiteHeard).
const sitesHeard = new Map<string, string>();
const siteListeners = new Set<() => void>();
const siteKey = (session: Session, pageId: string) => `${session.user.id}\u0000${pageId}`;

function noteSummary(session: Session, state: PublicMutationState) {
  anothersPrivate.set(state.pageId, Boolean(state.accessOwner?.privatePage && !state.accessOwner.isCurrent));
  const key = siteKey(session, state.pageId), path = state.sitePath ?? "";
  if (sitesHeard.get(key) === path) return;
  sitesHeard.set(key, path);
  for (const listener of siteListeners) listener();
}

const followSites = (listener: () => void) => {
  siteListeners.add(listener);
  return () => { siteListeners.delete(listener); };
};

/**
 * A page's address on the site it is on the web by, as the summary its share
 * button reads last said it: undefined until it has, "" for a page on none.
 */
export function usePageSiteHeard(session: Session, pageId: string): string | undefined {
  return useSyncExternalStore(followSites, () => sitesHeard.get(siteKey(session, pageId)), () => undefined);
}

/** A page's reach as its sharing summary says: how far it opens now, a web link kept shut by the organization or its teamspace opening it to no one. */
function reachOf(state: PublicMutationState): PageReach {
  return state.published ?? state.site?.published ? "site" : webLinkOpens(state) ? "web"
    : state.workspacePermission || state.workspaceInheritedRole ? "workspace" : state.onlyReaderOpens === true ? "private" : "people";
}

// Pages moved from this tab, counted: a page's reach goes with its place —
// under a page only its mover opens, only its mover's; at a teamspace's top,
// its members' — and every page's under it with it, so what shows a page's
// reach reads it again, so the top bar shows the lock beside "공유" as such a
// move lands (before, a teamspace's page moved under a private page kept its
// teamspace's face until the tab was reloaded).
let movedHere = 0;
const moveListeners = new Set<() => void>();
// The pages' reach as this tab heard it since its last move (movedHere then).
const heardAt = new Map<string, number>();

/** Says a page's place changed from this tab (lib/pagePlaceEdits.ts tellPlaceEditedHere). */
export function notePageMovedHere() {
  movedHere += 1;
  for (const listener of moveListeners) listener();
}

const followMoves = (listener: () => void) => {
  moveListeners.add(listener);
  return () => { moveListeners.delete(listener); };
};

/**
 * A page made on this device reaches, until the server says, as far as it
 * was made to: its parent's reach, or only its maker for a page made among
 * their private pages; its top bar shows that at once, "개인 페이지" and the
 * lock beside "공유" with it (2026-11-12: on a stalled network a
 * page made here showed neither until the server could answer). Kept with its
 * copy here, as any page's reach (keptRowPage.ts).
 */
export function notePageMadeHereReach(session: Session, page: { id: string; parentId?: string | null; teamspaceId?: string | null }) {
  const reach = page.parentId ? lastKnown.get(page.parentId) : page.teamspaceId ? undefined : "private";
  if (!reach || lastKnown.has(page.id)) return;
  lastKnown.set(page.id, reach);
  heardAt.set(page.id, movedHere);
  keepRowPageReads(session, page.id, { reach });
}

/**
 * Whether only the reader opens a page — a private page no one else can
 * see — from the page's access summary: undefined until it is known, false
 * when it can't be read (a reader who may not see the audience). A server that
 * doesn't answer says nothing about it, and it is read again once it does.
 * `revision` reads it again (the share window closing).
 */
export function usePageOnlyReader(session: Session | undefined | null, pageId: string | undefined, revision = 0) {
  const reach = usePageReach(session, pageId, revision);
  return reach === undefined ? undefined : reach === "private";
}

/** The page's reach from the same summary, read and kept as usePageOnlyReader says. */
export function usePageReach(session: Session | undefined | null, pageId: string | undefined, revision = 0) {
  const [onlyReader, setOnlyReaderNow] = useState<{ pageId: string; value: PageReach } | null>(null);
  const setOnlyReader = (answer: { pageId: string; value: PageReach }) => { lastKnown.set(answer.pageId, answer.value); setOnlyReaderNow(answer); };
  // The server's answer to a read asked after `asked` moves here, kept with the page's copy when it says something new.
  const heard = (session: Session, answer: { pageId: string; value: PageReach }, asked: number) => {
    if (lastKnown.get(answer.pageId) !== answer.value) keepRowPageReads(session, answer.pageId, { reach: answer.value });
    heardAt.set(answer.pageId, asked);
    setOnlyReader(answer);
  };
  // A share or a publish changes the answer at once, with the window still open; one made elsewhere — by an
  // agent, in another tab or on another device — as the workspace's change socket says (pageSharingEvents.ts).
  // Read only as the page opened, a page shared with everyone by an agent kept "개인 페이지" and the lock over it
  // until the tab was reloaded (2026-12-02), while its open share window already followed the change.
  const sharedElsewhere = usePageSharingRevision();
  // And once a page moved from this tab (notePageMovedHere), or it, or one above it, from anywhere else.
  const moved = useSyncExternalStore(followMoves, () => movedHere, () => 0), place = usePlaceMoves(pageId);
  const [changes, setChanges] = useState(0);
  useEffect(() => {
    const changed = () => setChanges(count => count + 1);
    window.addEventListener(PUBLIC_CONTENT_CHANGED_EVENT, changed);
    const stop = onServerAnswersAgain(changed);
    return () => {
      window.removeEventListener(PUBLIC_CONTENT_CHANGED_EVENT, changed);
      stop();
    };
  }, []);
  useEffect(() => {
    if (!session || !pageId) return undefined;
    const controller = new AbortController();
    const asked = movedHere;
    let answered = false;
    // Until the server answers, what this device kept.
    if (!lastKnown.has(pageId)) {
      void readKeptReach(session, pageId).then((kept) => {
        if (!controller.signal.aborted && !answered && kept?.reach && !lastKnown.has(pageId)) setOnlyReader({ pageId, value: kept.reach });
      });
    }
    // With the people, which its share window opens with (publicMutationService.lastKnown).
    publicMutationService.summary(session, pageId, controller.signal, true).then(
      ({ state }) => {
        if (controller.signal.aborted) return;
        answered = true;
        noteSummary(session, state);
        heard(session, { pageId, value: reachOf(state) }, asked);
      },
      (error: unknown) => {
        if (controller.signal.aborted || isServerUnreachable(error)) return;
        if (error instanceof LeafenApiError && error.status === 429) return;
        answered = true;
        heard(session, { pageId, value: "people" }, asked);
      },
    );
    return () => controller.abort();
  }, [session, pageId, revision, changes, sharedElsewhere, moved, place]);
  return onlyReader && onlyReader.pageId === pageId ? onlyReader.value : pageId ? lastKnown.get(pageId) : undefined;
}

/**
 * A page and the pages above it, nearest first, as the page list has them, "/"
 * after the one at the top; it stops short at one the list hasn't brought yet,
 * and is "" for a page it doesn't list.
 */
function placeOf(pages: readonly Page[] | undefined, pageId: string | undefined) {
  if (!pages || !pageId) return "";
  const byId = pageMapOf(pages), climb = parentChain(pageId), place: string[] = [];
  for (let at = byId.get(pageId); at; at = byId.get(at.parentId ?? "")) {
    place.push(at.id);
    if (!at.parentId) place.push("/");
    else if (!climb(at.parentId)) break;
    else if (!byId.has(at.parentId)) place.push(at.parentId);
  }
  return place.join(" ");
}

/**
 * How many times a page, or a page above it, was put elsewhere while it was
 * shown: a page put under a published one, or one open to its workspace, by
 * an agent or on another device reaches as far as that one from then on. The
 * pages above it coming with the rest of the list are no move of it.
 */
function usePlaceMoves(pageId: string | undefined) {
  const place = useProductPagesSelect((pages) => placeOf(pages?.pages, pageId));
  const [seen, setSeen] = useState({ pageId, place, moves: 0 });
  if (seen.pageId !== pageId || (place && seen.place !== place)) {
    const more = seen.pageId !== pageId || !seen.place || place.startsWith(seen.place) || seen.place.startsWith(place);
    setSeen({ pageId, place, moves: more ? seen.moves : seen.moves + 1 });
  }
  return seen.moves;
}

// What this device kept of a page, read once for the readers of its reach
// that open with it (the top bar, the published site's band), not by each.
const keptReading = new Map<string, Promise<KeptRowPage | null>>();

function readKeptReach(session: Session, pageId: string): Promise<KeptRowPage | null> {
  const key = `${session.user.id}\u0000${pageId}`;
  const under = keptReading.get(key);
  if (under) return under;
  const read = readKeptRowPage(session, pageId);
  keptReading.set(key, read);
  void read.finally(() => { if (keptReading.get(key) === read) keptReading.delete(key); });
  return read;
}

/**
 * A page's reach for a question asked at a press, as it is now: what this
 * tab heard from the server since its last move (movedHere), else the
 * server's summary read now — what was heard before only where the server
 * doesn't answer, known to be away or silent past a few of its round trips;
 * undefined where neither says. A move changes the reach of the page and
 * every page under it (2026-12-02: a teamspace's page moved under a private
 * page and dragged back to its teamspace was asked about as shared, though
 * shared with no one, for the reach its top bar had read before the move).
 * Heard since, it answers at once, as the press asks of it.
 */
export async function pageReachNow(session: Session, pageId: string): Promise<PageReach | undefined> {
  const known = lastKnown.get(pageId);
  if (known && heardAt.get(pageId) === movedHere) return known;
  // One read at a time for a page, the one asked ahead (usePageReachAhead) joined by the press.
  const under = reading.get(pageId);
  if (under?.asked === movedHere) return under.reach;
  const asked = movedHere;
  const reach = readReach(session, pageId, asked, known);
  reading.set(pageId, { asked, reach });
  void reach.finally(() => { if (reading.get(pageId)?.reach === reach) reading.delete(pageId); });
  return reach;
}

// The reads under way, by page, with the moves here they were asked after.
const reading = new Map<string, { asked: number; reach: Promise<PageReach | undefined> }>();

async function readReach(session: Session, pageId: string, asked: number, known: PageReach | undefined) {
  try {
    const { state } = await answeredUnlessAway(publicMutationService.summary(session, pageId, serverAskSignal(), true));
    const reach = reachOf(state);
    noteSummary(session, state);
    lastKnown.set(pageId, reach);
    heardAt.set(pageId, asked);
    return reach;
  } catch {
    return known;
  }
}

/**
 * Whether a page is another person's private page as it is now, read as
 * its reach is (pageReachNow): false where the server says nothing of it.
 */
export async function heldByAnotherNow(session: Session, pageId: string): Promise<boolean> {
  await pageReachNow(session, pageId);
  return anothersPrivate.get(pageId) ?? false;
}

/**
 * Reads a page's reach ahead of a press whose question reads it
 * (pageReachNow), past the next frame, and again after each move made here
 * while it is wanted: the move window reads the page it moves as it opens,
 * so choosing a teamspace there answers at once. Nothing for no page.
 */
export function usePageReachAhead(session: Session, pageId: string | undefined) {
  const moved = useSyncExternalStore(followMoves, () => movedHere, () => 0);
  useEffect(() => pageId ? afterNextPaint(() => void pageReachNow(session, pageId)) : undefined, [session, pageId, moved]);
}
