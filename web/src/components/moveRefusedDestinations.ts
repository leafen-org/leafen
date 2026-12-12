import type { Page } from "@/types";
import { lockedForMeHere } from "@/lib/pageUnlockSession";

// What a move window offers no choice of, and what a lock keeps from moving.

/**
 * Whether a page is no choice because a database moves: a database — one a
 * page's body holds, opened alone or among favorites, a full-page one's page
 * or its block — goes into no database. Every "옮기기" dims them in
 * a search and leaves them out of its suggestions and tree.
 */
export function databaseRefused(page: Page, databaseMoving: boolean | undefined) {
  return Boolean(databaseMoving) && page.kind === "database";
}

/**
 * Whether a page's lock leaves it no choice: a page locked for the reader
 * (lockedForMeHere) takes nothing in, and lists it
 * once they unlock it for themselves. Where what
 * moves goes into a database as its items (asItems), a locked database takes
 * them as it takes new ones, and is listed in the search and
 * suggestions, moving them there.
 */
export function lockRefused(page: Page, asItems: boolean | undefined) {
  return lockedForMeHere(page) && !(asItems && page.kind === "database");
}

/**
 * Whether the lock of the page a page is under keeps it where it is: a page
 * under a page locked for the reader (lockedForMeHere) has no "옮기기" in its
 * "…", its "더 보기" or ⌘⇧P, and its sidebar row's menu neither "옮기기" nor
 * "이름 바꾸기", its duplicate, archive and trash staying; unlocked for the reader in this tab, they come back and it moves.
 * The Notion-compatible API moves it all the same, and so do Leafen's API and MCP.
 */
export function parentLockHolds(page: Pick<Page, "parentId">, pageOf: (id: string) => Page | undefined) {
  return Boolean(page.parentId) && lockedForMeHere(pageOf(page.parentId ?? ""));
}
