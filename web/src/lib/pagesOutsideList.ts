import { api } from "@/api";
import { LeafenApiError } from "@/apiTransport";
import type { Bootstrap, Page, Session } from "@/types";
import { upsertBootstrapPage } from "./bootstrapPageProjection";
import { inlineDatabaseAddressPage } from "./inlineDatabaseAddress";
import { inlineDatabaseOpenedAlone } from "./inlineDatabaseFullPage";
import { openPageAsRow } from "./pageBecomingRow";
import { notePageRead } from "./pageReadAlone";
import { HELD_READ_AGAIN_MS, isPageBusyRefusal } from "./pageBusy";

// A page the reader may open that their list doesn't hold — an open
// teamspace's page they haven't joined — opens from search or by its
// address as any page does,
// read from the server when the list lacks it. It stays through the list's
// later reads, as it is shown, and stands in no section of the sidebar
// (pageTreeModel's inPageTree), as search opens a page the sidebar doesn't
// list (2026-11-14: its address said "이 페이지에 대한 사용 권한
// 없음", and opened from search it stood under "개인 페이지" until the list
// was read again). Once a list holds it, it is the list's. Open, it is read
// again as the list is and when its page says it changed, so what became of
// it meanwhile shows as on a page the list holds (recheckPageOutsideList).
// A database's page read so is no page of the list: it opens as its row's
// page (pageBecomingRow.ts).

const kept = new Set<string>();
// Counts the changes to which pages are kept so: a result worked out from a
// list stands for a list made from it only while this is the same (pageTreeModel.ts).
let keptChanges = 0;

type ListChange = (change: (current: Bootstrap) => Bootstrap) => void;

/**
 * The list with a page being opened: one the list holds keeps the list's own
 * record, since what asked to open it may hold a copy made for showing (a
 * favorite under a trashed page is marked trashed for the sidebar, without
 * its trash time, so opening it lost the trash banner, 2026-11-09); one it
 * lacks (a search result's, or one read by its address) comes in, kept.
 */
export function withOpenedPage(current: Bootstrap, page: Page): Bootstrap {
  if (current.pages.some(({ id }) => id === page.id)) return current;
  kept.add(page.id);
  keptChanges += 1;
  return upsertBootstrapPage(current, page);
}

// The open pages a list's changes took away, by the workspace they were
// listed in (notePagesTakenAway).
const takenFrom = new Map<string, string>();
// A page held a while — moved to another workspace, copied — is read again
// past its hold, a second apart, for up to two minutes; one whose blocks are
// on their way opens meanwhile as any page does then (lib/blocksMoving.ts).
const heldReadTries = 120;

/**
 * Notes the open pages a list's changes took away (listFollowReads.ts), by
 * the workspace the list held them in, for the screen that reads them again.
 */
export function notePagesTakenAway(listed: Bootstrap, removedPageIds: readonly string[]) {
  for (const id of removedPageIds) {
    const page = listed.pages.find((item) => item.id === id);
    if (page) takenFrom.set(id, page.workspaceId);
  }
}

/**
 * Reads a page the list doesn't hold, for the screen of a page not in it
 * (AuthenticatedProductRoute's PageProblem): one the reader may open comes
 * in, kept; a database's page — the open page moved into a database in
 * another tab or by someone else — opens as its row's page. One an
 * operation holds (a move to another workspace, page_workspace_move.go) is
 * read again once it lets go, rather than said to be closed to the reader
 * (2026-11-23: a page moved by an agent while open here said "회사 A에서 이
 * 페이지에 대한 사용 권한 없음" until reloaded). One the list took away that
 * now reads in another workspace of the person's moved there: that
 * workspace's list, which the list's changes of the first didn't follow, is
 * read again whole, so the page stands in its sidebar there with its pages.
 */
export async function readPageOutsideList(session: Session, pageId: string, change: ListChange, readList?: () => Promise<unknown>) {
  const page = await readPastHold(session, pageId);
  if (page.databaseRow) return openPageAsRow(session, page.id);
  const from = takenFrom.get(pageId);
  takenFrom.delete(pageId);
  change((current) => withOpenedPage(current, page));
  if (from && from !== page.workspaceId) await readList?.();
}

// How many pages a list's changes took away at once are asked after (readWholeWhereMoved).
const movedAwayReads = 5;

/**
 * The pages a list's changes took away, asked after behind the screen: one
 * that now reads in another workspace of the person's was moved there — by
 * an agent, another screen — while this one followed the first, whose
 * changes don't follow the other's part of the list, so the list is read
 * again whole once and the page stands in that workspace's sidebar as the
 * person goes there (2026-12-02: the app's sidebar of the workspace a page
 * was moved to lacked it till the app was reloaded). A page put in the
 * trash, or no longer the person's, reads in the same workspace or not at
 * all and asks nothing more.
 */
export function readWholeWhereMoved(session: Session, pageIds: readonly string[], from: string,
  workspaces: ReadonlySet<string>, readWhole: () => Promise<unknown>) {
  void (async () => {
    for (const id of pageIds.slice(0, movedAwayReads)) {
      const page = await readPastHold(session, id).catch(() => null);
      if (page && page.workspaceId !== from && workspaces.has(page.workspaceId)) {
        await readWhole();
        return;
      }
    }
  })().catch(() => undefined);
}

async function readPastHold(session: Session, pageId: string) {
  for (let tries = 1; ; tries += 1) {
    try {
      const page = await api.readPage(session, pageId, undefined, databaseAloneOn(pageId), true);
      notePageRead(page);
      return page;
    } catch (error) {
      if (!isPageBusyRefusal(error) || tries >= heldReadTries) throw error;
      await new Promise((resolve) => setTimeout(resolve, HELD_READ_AGAIN_MS));
    }
  }
}

/**
 * Reads the open page kept here again: put in the trash, it shows its
 * banner; no longer the reader's or gone, it leaves, and its screen says so
 * (PageProblem); a database's page now, it opens as its row's page. Not
 * reached, it stays as shown (2026-11-14: kept as shown through every later
 * list read, it stayed open after its trash or its access taken away).
 */
export function recheckPageOutsideList(session: Session, pageId: string | null, change: ListChange) {
  if (!pageId || !kept.has(pageId)) return;
  const leave = () => {
    kept.delete(pageId);
    keptChanges += 1;
    change((current) => ({ ...current, pages: current.pages.filter(({ id }) => id !== pageId) }));
  };
  // Read again as it was: for its database alone where the address opens that (database_share_access.go).
  void api.readPage(session, pageId, undefined, databaseAloneOn(pageId)).then(async (page) => {
    if (!kept.has(pageId)) return;
    notePageRead(page);
    if (page.databaseRow) return openPageAsRow(session, pageId).then(leave);
    change((current) => current.pages.some(({ id }) => id === pageId) ? upsertBootstrapPage(current, page) : current);
  }, (error: unknown) => {
    if (kept.has(pageId) && error instanceof LeafenApiError && error.status === 404) leave();
  });
}

/** Whether the page is open here though the list doesn't hold it. */
export function pageOutsideList(pageId: string) {
  return kept.has(pageId);
}

/** How many times which pages are kept outside the list changed. */
export function pagesOutsideListChanges() {
  return keptChanges;
}

/** A list read afresh, with the pages kept here it lacks as `shown` holds them now, in its workspaces. */
export function withPagesOutsideList(list: Bootstrap, shown: readonly Page[]): Bootstrap {
  if (!kept.size) return list;
  const listed = new Set(list.pages.map(({ id }) => id));
  for (const id of [...kept]) {
    if (listed.has(id)) {
      kept.delete(id);
      keptChanges += 1;
    }
  }
  const workspaces = new Set(list.workspaces.map(({ id }) => id));
  const adding = shown.filter((page) => kept.has(page.id) && workspaces.has(page.workspaceId));
  return adding.length ? { ...list, pages: [...list.pages, ...adding] } : list;
}

/**
 * A list read afresh, as the shown parts it is the same as made it
 * (bootstrapSameParts.ts), new where a page kept here went into it as it was
 * read (withPagesOutsideList, the kept pages' changes `since` before it): what
 * is worked out once for a list — the sidebar's trees — left that page out
 * while it was kept, and is worked out again for it to stand in its section
 * (2026-12-02: a page moved to another organization's workspace, read
 * while its move held it, was missing from that workspace's sidebar till
 * the app was reloaded).
 */
export function withPagesLetIn(list: Bootstrap, shown: Bootstrap, since: number): Bootstrap {
  return since !== keptChanges && list.pages === shown.pages ? { ...list, pages: [...list.pages] } : list;
}

/** The database of the page the address opens on its own, which the page's read names for a reader it is closed to. */
export function databaseAloneOn(pageId: string) {
  const block = inlineDatabaseOpenedAlone();
  return block && inlineDatabaseAddressPage(block) === pageId ? block : undefined;
}
