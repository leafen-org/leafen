import { useMemo, useSyncExternalStore } from "react";
import { pageHref } from "@/lib/navigation";
import { openedPagesNewestFirst, PAGES_PATH, routeInfoFromPath } from "@/lib/router";
import type { Page } from "@/types";
import { pageLookup } from "./pageIndex";
import { knownPathPage, pagePathsVersion, subscribePagePaths } from "./pagePathPieces";

/**
 * The trashed page that holds a page in the trash: the page itself or its
 * nearest ancestor in the trash. A sub-page goes to the trash with the page
 * that holds it, as the server reads it — a database's page among them,
 * which the reader's page list doesn't hold: past the list, the walk goes on
 * through the pieces the path read above a page names, each in the trash
 * itself or not (page_path_trash.go), so a page under a database item in the
 * trash opens under the trash's banner, and its links to the pages under it
 * read "휴지통에 있음".
 */
export function pageTrashRoot<P extends { id: string; parentId?: string | null; inTrash?: boolean }>(
  page: P,
  pageById: (id: string) => P | undefined,
): P | Page | null {
  // Up to the top however deep; each page once, so a chain that comes back
  // on itself ends.
  let current: P | Page | undefined = page;
  const seen = new Set<string>();
  while (current) {
    if (seen.has(current.id)) return null;
    seen.add(current.id);
    if (current.inTrash) return current;
    current = current.parentId ? pageById(current.parentId) ?? knownPathPage(current.parentId) : undefined;
  }
  return null;
}

/**
 * Whether restoring a page in the trash takes it alone to the top of the
 * reader's private pages, as the trash window and the page's band both ask
 * first: one sent to the trash with a page above it, and one sent there on
 * its own whose parent went there after it — its place under the parent is
 * gone, which the server reads the same way (page_trash_state.go).
 */
export function restoresToPrivatePages<P extends { id: string; parentId?: string | null; inTrash?: boolean }>(
  page: P,
  pageById: (id: string) => P | undefined,
): boolean {
  const root = pageTrashRoot(page, pageById);
  if (!root) return false;
  if (root.id !== page.id) return true;
  const parent = page.parentId ? pageById(page.parentId) ?? knownPathPage(page.parentId) : undefined;
  return Boolean(parent && pageTrashRoot(parent, pageById));
}

/**
 * What keeps the reader from bringing a page in the trash back
 * (restoreClosedBy, read with it), none when they may: their access to it,
 * its own or that of the page it went there with, or the teamspace whose top
 * it goes back to, where they may not put a page. Its band's restore is dim
 * with why; the trash window leaves out one closed by access, which isn't
 * theirs to list, and keeps one closed by its place, dim. A page under the
 * one it went there with comes back to their private pages, which that
 * page's place doesn't keep from them.
 */
export function restoreClosedFor(page: Pick<Page, "restoreClosed" | "restoreClosedBy">,
  trashRoot: Pick<Page, "restoreClosed" | "restoreClosedBy"> | null | undefined): Page["restoreClosedBy"] {
  if (page.restoreClosed) return page.restoreClosedBy ?? "access";
  return trashRoot?.restoreClosed && trashRoot.restoreClosedBy !== "place" ? "access" : undefined;
}

/** What a dim restore says (restoreClosedFor), a key of the trash's words. */
export function restoreClosedWords(closed: NonNullable<Page["restoreClosedBy"]>) {
  return closed === "place" ? "trashView:restorePlaceNotAllowed" as const : "trashView:restoreNotAllowed" as const;
}

/**
 * What keeps the reader from deleting a page in the trash for good
 * (deleteClosed, read with it; the server's page_permanent_delete_access.go),
 * none when they may: its band's and its line's delete are dim with why then.
 * A page under the one it went there with has that page's access, so it is
 * kept from them as that page is; where that page alone may not leave its
 * place, the ones under it still go.
 */
export function deleteClosedFor(page: Pick<Page, "deleteClosed">, trashRoot: Pick<Page, "deleteClosed"> | null | undefined): Page["deleteClosed"] {
  return page.deleteClosed ?? (trashRoot?.deleteClosed === "access" ? "access" : undefined);
}

/**
 * pageTrashRoot of a page drawn here among the reader's pages, drawn again
 * as the paths read above pages come (usePagePathsAbove).
 */
export function usePageTrashRoot(page: Page | null | undefined, pages: readonly Page[] | undefined): Page | null {
  const version = useSyncExternalStore(subscribePagePaths, pagePathsVersion, pagePathsVersion);
  return useMemo(() => (page && pages ? pageTrashRoot(page, pageLookup(pages)) : null), [page, pages, version]);
}

/** Whether the page is the given one or under it. */
function pageWithin(page: Page, ancestorId: string, pageById: (id: string) => Page | undefined): boolean {
  let current: Page | undefined = page;
  const seen = new Set<string>();
  while (current && !seen.has(current.id)) {
    if (current.id === ancestorId) return true;
    seen.add(current.id);
    current = current.parentId ? pageById(current.parentId) : undefined;
  }
  return false;
}

/**
 * Where the reader goes when a page goes to the trash: from the page itself,
 * to the page that holds it — a database's page too, which their list of
 * pages doesn't hold and the path read above it names — or, when none does,
 * to the page they viewed before in its workspace, outside the trash (a page of another workspace
 * viewed since is passed over) — its home where there is none. From a page
 * under it they stay, the page drawn under the trash's band however long it
 * is, and from anywhere else too.
 */
export function routeAfterTrashing(
  trashed: Page,
  openPageId: string | null,
  pageById: (id: string) => Page | undefined,
  opened: readonly string[] = openedPagesNewestFirst(),
): string | null {
  if (openPageId !== trashed.id || !pageById(openPageId)) return null;
  if (trashed.parentId) {
    const parent = pageById(trashed.parentId) ?? knownPathPage(trashed.parentId);
    return parent && !pageTrashRoot(parent, pageById) ? pageHref(parent.id) : PAGES_PATH;
  }
  for (const id of opened) {
    const before = pageById(id);
    if (before && before.workspaceId === trashed.workspaceId && !pageWithin(before, trashed.id, pageById) &&
      !pageTrashRoot(before, pageById)) return pageHref(before.id);
  }
  return PAGES_PATH;
}

/**
 * Where the reader goes as a page goes to the trash from where they are now
 * (routeAfterTrashing), and where they were, which a restore brings them
 * back to: both none when they stay. `holdsOpen`: the page open is the one
 * going or one under it, which then shows its going at once.
 */
export function routeLeavingTrashed(trashed: Page, pageById: (id: string) => Page | undefined) {
  const route = routeInfoFromPath(window.location.pathname);
  const openPageId = route.kind === "page" ? route.pageId : route.kind === "database" ? route.databaseId : null;
  const next = routeAfterTrashing(trashed, openPageId, pageById);
  const open = openPageId ? pageById(openPageId) : undefined;
  return {
    next, left: next ? `${window.location.pathname}${window.location.search}` : null,
    holdsOpen: Boolean(open && pageWithin(open, trashed.id, pageById)),
  };
}
