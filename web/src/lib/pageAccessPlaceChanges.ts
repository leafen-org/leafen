import type { Page } from "@/types";
import type { PageActionAccessReader } from "./pageActionAccess";
import { pageMapOf } from "./pageIndex";

/** Whether the page stands elsewhere than it did: in or out of the trash, or under another page, teamspace or workspace. */
function placeChanged(was: Page, page: Page) {
  return Boolean(was.inTrash) !== Boolean(page.inTrash) || (was.parentId || "") !== (page.parentId || "")
    || (was.teamspaceId || "") !== (page.teamspaceId || "") || was.workspaceId !== page.workspaceId;
}

/**
 * Follows the reader's pages to where they stand, which no new snapshot
 * tells the page access reader: what a person may do with a page follows
 * the trash (a page takes edits only outside it, the server's
 * pageAcceptsContentEdits) and the pages it is under, whose access it
 * inherits. So what was read of a page that went into the trash or came
 * back, moved, came into the list or left it — with the pages under it, and
 * the pages read past the list (a database's row pages, which may stand
 * under it) — is forgotten, to be read again by those showing them. Every
 * way such a change is made — the trash's restore, the page's banner, undo,
 * the settings' deleted pages, the library, a move, another tab or device —
 * reaches the list. A change made here shows in the list before the server
 * has it, so a read it starts may answer for the old place (a restored page
 * read again at the restore's press was still in the trash): `settling`
 * keeps the pages that changed place, with the cursor of the copy that
 * showed it, and the first copy of each with another cursor — the server's
 * answer to the change, which moved it — has them forgotten once more. A copy
 * the screen shows meanwhile keeps that cursor and settles nothing: the
 * trash window's restore put the page back in the list and the change put
 * it there again before the server had it, so the page was read again before
 * the server's answer and kept the trash's answer (2026-12-17). `before` is
 * the list the last call saw (null or empty at first: nothing is
 * forgotten as the list is first read). A list
 * changed otherwise — a title kept, a page placed among its siblings — is
 * told apart by its pages alone, in one pass comparing each with the one in
 * its place.
 */
export function forgetPlaceChanges(access: Pick<PageActionAccessReader, "forget">, pages: readonly Page[], before: readonly Page[] | null,
  settling: Map<string, number>) {
  if (!before?.length || before === pages) return;
  const changed = new Set<string>();
  // Whether a listed page moved or left, which a page past the list may be under.
  let moved = false;
  const changedFrom = (was: Page | undefined, page: Page) => {
    if (!was || placeChanged(was, page)) {
      changed.add(page.id);
      settling.set(page.id, page.cursor);
      moved ||= Boolean(was);
    } else if (settling.has(page.id) && settling.get(page.id) !== page.cursor) {
      settling.delete(page.id);
      changed.add(page.id);
      moved = true;
    }
  };
  // The places whose page is a new copy, while each holds the same page.
  const renewed: number[] = [];
  let samePlaces = before.length === pages.length;
  for (let index = 0; samePlaces && index < pages.length; index += 1) {
    const page = pages[index], was = before[index];
    if (page === was) continue;
    if (page.id === was.id) renewed.push(index);
    else samePlaces = false;
  }
  if (samePlaces) for (const index of renewed) changedFrom(before[index], pages[index]);
  else {
    // Pages came, left or changed order: by id.
    const wasById = pageMapOf(before), nowById = pageMapOf(pages);
    for (const page of pages) {
      const was = wasById.get(page.id);
      if (was !== page) changedFrom(was, page);
    }
    for (const was of before) {
      if (nowById.has(was.id)) continue;
      changed.add(was.id);
      moved = true;
    }
  }
  if (changed.size === 0) return;
  const pageById = pageMapOf(pages);
  access.forget((pageId) => {
    let current = pageById.get(pageId);
    if (!current) return moved;
    // Up from the page, each once: is it one that changed, or under one?
    const seen = new Set<string>();
    while (current && !seen.has(current.id)) {
      if (changed.has(current.id)) return true;
      seen.add(current.id);
      current = current.parentId ? pageById.get(current.parentId) : undefined;
    }
    return false;
  });
}
