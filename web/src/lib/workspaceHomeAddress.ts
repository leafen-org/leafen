import { useRef } from "react";
import { pagesAddress, pagesPageAt, pagesPagePath, rootPagesPath } from "./pagesAddressSpace.mjs";

// Each workspace's Home has an address of its own: /p/ and the workspace's
// ID, where a page's address has the page's. A new tab, a reload, a bookmark
// or a copied link there opens that workspace's Home, whichever workspace the
// app showed last, and back and forward go between two workspaces' Homes as
// between their pages: two tabs on two workspaces' Homes each reload as
// their own. Pages go by UUIDs and workspaces by the server's record IDs,
// and an address naming a workspace of the person's is read as its Home
// before it would be as a page's. Which /p/ addresses are a Home is known
// from the person's workspaces as the app reads them: one they are not in —
// left, deleted or another's — names nothing they may open, as a page's
// address they may not open does. Such an address is still no page's: one
// that named a Home here, of a workspace since left or deleted, and, till
// the server has said which workspaces they are in, one whose ID could be a
// workspace's is not asked about as a page's (mayBeHomeAddress) — a Home's
// address opened anew, before any list or with a cached one that lacks it.

// A workspace's ID as the server makes one, a page's never being so.
const WORKSPACE_ID = /^[a-z0-9]{15}$/u;

/**
 * Home's one address for every workspace. It goes on to the Home of the
 * workspace shown (AuthenticatedProductRoute), so a link or bookmark made to
 * it opens Home still; so does the pages' entrance where no start page is
 * opened (PAGES_PATH, lib/pagesEntrance.ts).
 */
export const HOME_PATH = "/home";

let known: ReadonlySet<string> = new Set();
let knownFrom: readonly { id: string }[] | null = null;
// Every workspace known here, those since left or deleted too.
const knownHere = new Set<string>();

/** The person's workspaces as last read, whose Homes their addresses open. */
export function knowWorkspaceHomes(workspaces: readonly { id: string }[]): void {
  if (workspaces === knownFrom) return;
  knownFrom = workspaces;
  known = new Set(workspaces.map(({ id }) => id));
  for (const id of known) knownHere.add(id);
}

/** A workspace's Home's own address; with no workspace, Home's one address — each in the form the app makes the pages' addresses in. */
export function workspaceHomeHref(workspaceId: string | null | undefined): string {
  return workspaceId ? pagesPagePath(encodeURIComponent(workspaceId)) : pagesAddress(HOME_PATH);
}

// The ID a page's address names, in either form (pagesAddressSpace.mjs), or null.
function addressedId(pathname: string): string | null {
  const match = /^([^/?#]+)\/?$/u.exec(pagesPageAt(pathname) ?? "");
  if (!match) return null;
  try {
    return decodeURIComponent(match[1]);
  } catch {
    return null;
  }
}

/** The workspace of the person's whose Home a path is the address of, or null. */
export function homeWorkspaceAt(pathname: string): string | null {
  const id = addressedId(pathname);
  return id !== null && known.has(id) ? id : null;
}

/**
 * Whether a /p/ address none of the person's workspaces names may be a
 * Home's all the same, and so is no page's to ask about (usePageLinkRoute):
 * it named one here, of a workspace since left or deleted, or its ID is
 * shaped as a workspace's while their workspaces are not yet read from the
 * server (`workspacesRead`), a cached list lacking those made or joined
 * since. Asked, the server answered each Home's address reloaded or opened
 * in a new tab as no page it knows.
 */
export function mayBeHomeAddress(pathname: string, workspacesRead: boolean): boolean {
  const id = addressedId(pathname);
  if (id === null || known.has(id)) return false;
  return knownHere.has(id) || (!workspacesRead && WORKSPACE_ID.test(id));
}

/** Whether a path opens Home: its one address or a workspace's own. */
export function homeAddressAt(path: string): boolean {
  const pathname = rootPagesPath(path);
  return pathname === HOME_PATH || pathname === `${HOME_PATH}/` || homeWorkspaceAt(pathname) !== null;
}

/**
 * Keeps the Homes' addresses known from the person's workspaces, and shows
 * the workspace a Home's address names as the address or the workspaces
 * change: worked out as the app draws, as the page an address names is, so
 * no drawing shows another workspace's Home at it. A workspace chosen while
 * the address stays — the switcher's, before its start page opens — stays.
 */
export function useHomeAddressWorkspace(pathname: string, workspaces: readonly { id: string }[], shown: string | null,
  show: (workspaceId: string) => void): void {
  knowWorkspaceHomes(workspaces);
  const picked = useRef("");
  const at = `${pathname} ${workspaces.map(({ id }) => id).join(" ")}`;
  if (picked.current === at) return;
  picked.current = at;
  const home = homeWorkspaceAt(pathname);
  if (home && home !== shown) show(home);
}
