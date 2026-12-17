import { pageIdFromPageHref as sharedPageIdFromPageHref } from "./pageReferencePath.mjs";
import { blockIsPageItself, blockLinkTarget } from "./blockAddress";
import { fullPageDatabasePage, pageAtAddress } from "./inlineDatabaseAddress";
import { isActiveServerOrigin, isLinkedServerOrigin } from "./serverOrigin";
import { knownPageName } from "./pageNames";
import { pagesAddress, pagesPagePath } from "./pagesAddressSpace.mjs";

/**
 * Whether a web address's origin is this server's: the page's own, the
 * server's public address or an earlier one that forwards to it, so a link
 * copied on another of one's own devices names the same page — or another
 * a link names it by: a quick tunnel's it had before, which a link pasted
 * then still names, or its computer's 127.0.0.1 (isLinkedServerOrigin).
 */
function ownOrigin(origin: string) {
  return (typeof window !== "undefined" && origin === window.location.origin) || isActiveServerOrigin(origin)
    || isLinkedServerOrigin(origin);
}

/** Whether an ID names a page here: a page whose name is known, or a database's address. */
function knownHere(id: string) {
  return knownPageName(id) !== undefined || pageAtAddress(id) !== id;
}

/**
 * The page of this server a link names: leafen://page/<ID>, /p/<ID>, or a
 * web address of this server at /p/<ID> — the ID also as the API and agents
 * write it, its 32 digits after the page's title or alone, the pages and
 * databases known here telling which a part names (pageReferencePath.mjs);
 * a full-page database's address names its page (pageHref) — null for any other, a
 * Notion page's or another Leafen server's address among them — those stay
 * links.
 */
export function pageIdFromPageHref(href: unknown) {
  const id = sharedPageIdFromPageHref(href, ownOrigin, knownHere);
  return id === null ? null : fullPageDatabasePage(id) ?? id;
}

/**
 * The path in the app a page's own address leafen://page/<ID> stands for:
 * the page's and its anchor as written, so one at a block (#block-<id>, or
 * Notion's #<32 hex>) goes to that block as the page's path with it does — but an
 * anchor at the page itself (blockAddress.ts), which opens the page; null for
 * any other link. Every reader of the address goes by it: a paste, a link the
 * packaged app is opened with, a link pressed in the app or its text menu.
 */
export function leafenPagePath(href: string): string | null {
  const value = href.trim();
  if (!/^leafen:\/\/page\//iu.test(value)) return null;
  const pageId = pageIdFromPageHref(value);
  if (!pageId) return null;
  const hash = value.includes("#") ? value.slice(value.indexOf("#")) : "";
  const block = blockLinkTarget(hash);
  return `${pagesPagePath(encodeURIComponent(pageId))}${block && blockIsPageItself(pageId, block) ? "" : hash}`;
}

/**
 * Where in the app a link to this server goes: one at the page's own address
 * or at the server's (ownOrigin) — a packaged app's page is not at its
 * server's address, and its server may be another profile's — as the same
 * path at the page's address, a page's leafen: address as its path
 * (leafenPagePath); null for any other link.
 */
export function ownLinkInApp(href: string): URL | null {
  try {
    const address = new URL(leafenPagePath(href) ?? href, window.location.href);
    return ownOrigin(address.origin) ? new URL(`${address.pathname}${address.search}${address.hash}`, window.location.href) : null;
  } catch {
    return null;
  }
}

/**
 * Where a text link written as a page's whole address at one of this
 * server's addresses (ownOrigin) opens: the page's path in the app, as the
 * app makes it (pagesAddress), its query and anchor kept, at the address the
 * server has now — a link pasted at a
 * quick tunnel's address before a restart, or at the app's 127.0.0.1, led to
 * an address that answered nothing (2026-12-02). Null for any other link,
 * a path in the app among them; the link stays stored as written.
 */
export function ownPageLinkPath(href: string): string | null {
  if (!/^https?:\/\//iu.test(href.trim()) || !pageIdFromPageHref(href)) return null;
  try {
    const address = new URL(href.trim());
    return pagesAddress(`${address.pathname}${address.search}${address.hash}`);
  } catch {
    return null;
  }
}

export function decodePathPart(value: string) {
  try {
    return decodeURIComponent(value);
  } catch {
    return value;
  }
}
