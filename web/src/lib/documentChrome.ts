import { useSyncExternalStore } from "react";
import type { Page } from "@/types";
import { safeStoredFileUrl } from "./urls";
import { nativeWorkspaceFileIdFromLocator } from "./workspaceFileTransport";
import { namesReadNow, titleWithClosedMentions } from "./closedMentions";
import { subscribePeopleDirectory } from "./peopleDirectory";
import type { TextSpan } from "./types";
import { APP_FAVICON_HREF } from "./appIcons";

const FAVICON_MARKER = "leafen-dynamic-favicon";

function escapeXml(value: string) {
  return value
    .replace(/&/g, "&amp;")
    .replace(/</g, "&lt;")
    .replace(/>/g, "&gt;")
    .replace(/"/g, "&quot;");
}

function svgDataUrl(svg: string) {
  return `data:image/svg+xml,${encodeURIComponent(svg)}`;
}

function emojiFaviconHref(emoji: string) {
  return svgDataUrl(
    `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 32 32"><text x="16" y="23" text-anchor="middle" font-size="24">${escapeXml(emoji)}</text></svg>`
  );
}

// The app's own mark, which the page head loads with (its marked address,
// appIcons.ts): a page or database with no icon of its own, and one whose
// picture is yet to be read, shows it, so its tab, history and bookmarks say
// Leafen rather than an icon it lacks.

/**
 * A page's icon as the window's, where it needs nothing read: an emoji, a
 * linked picture, else the app's own mark. A built-in icon and a picture
 * read signed in are drawn by usePageFaviconHref
 * (components/page/pageFavicon.ts), which every screen names its icon by.
 */
export function pageFaviconHref(page: Pick<Page, "icon" | "iconType"> | undefined | null) {
  if (!page) return APP_FAVICON_HREF;
  if (page.iconType === "image") {
    if (nativeWorkspaceFileIdFromLocator(page.icon)) return APP_FAVICON_HREF;
    return safeStoredFileUrl(page.icon, ["data:image/"]) || APP_FAVICON_HREF;
  }
  if (page.iconType === "emoji" && page.icon) return emojiFaviconHref(page.icon);
  return APP_FAVICON_HREF;
}

// The window's title: the inbox's unread count first, then the screen's name
// and " | Leafen"; a screen with no name of its own is "Leafen". A page shown
// to the public (a shared page, a published site, a view link, an app's
// guest screen) is named alone, as its own site. Every screen hands
// its name here and nothing else makes the title (2026-10-19: pages read
// "… - Leafen", the library and apps their name alone, and no count showed).
let shown: { title: string; plain: boolean; titleSpans?: readonly TextSpan[]; pageId?: string; opening?: boolean } = { title: "Leafen", plain: false };
// A first run's step over the whole window names the window and its tab
// after itself while it shows, whatever the screen behind it names
// (2026-11-13: a first run's tabs read "Leafen", or the welcome page's name
// behind it).
let cover: { name: string } | null = null;
let unreadCount = 0;
// A full-page database's view, once chosen among two or more, follows its
// name ("DB | 보드 | Leafen"); when a view counts
// as chosen is useDatabaseDocumentViewName's one rule.
let viewName: string | null = null;

// A window or tab names its page by the title's first 100 UTF-16 units, so a
// very long title can't swell the window's name.
const NAME_UNITS = 100;

function namedFor(name: string) {
  if (name.length <= NAME_UNITS) return name;
  const high = name.charCodeAt(NAME_UNITS - 1);
  return name.slice(0, high >= 0xd800 && high <= 0xdbff ? NAME_UNITS - 1 : NAME_UNITS);
}

function windowTitle() {
  if (shown.plain && !cover) return namedFor(titleWithClosedMentions(shown.title, shown.titleSpans));
  // Past nine it says "9+", so the title keeps its room, while the sidebar's
  // badge shows the whole count ("(9+)" beside a badge of 44).
  const count = unreadCount > 9 ? "(9+) " : unreadCount > 0 ? `(${unreadCount}) ` : "";
  if (cover) return `${count}${namedFor(cover.name)} | Leafen`;
  // Its mentions as a plain title says them (closedMentions.ts).
  const name = namedFor(titleWithClosedMentions(shown.title, shown.titleSpans));
  if (!name || name === "Leafen") return `${count}Leafen`;
  return viewName ? `${count}${name} | ${viewName} | Leafen` : `${count}${name} | Leafen`;
}

// The icon the window shows now, kept through a reload of the address.
let shownIcon = "";

/**
 * Names the window and its tab after a first run's step covering the app
 * while it shows (`name`, its title), whatever the screen behind names;
 * returns the way to end it, which names them after that screen again.
 */
export function coverDocumentChrome(name: string): () => void {
  const mine = { name };
  cover = mine;
  keptThroughReload = false;
  if (typeof document !== "undefined") document.title = windowTitle();
  return () => {
    if (cover !== mine) return;
    cover = null;
    if (typeof document !== "undefined") document.title = windowTitle();
  };
}

/** The view a full-page database shows, named in the window's title after the page; null when none. */
export function setDocumentViewName(name: string | null) {
  viewName = name?.trim() || null;
  if (typeof document !== "undefined" && !keptThroughReload) document.title = windowTitle();
}

const unreadListeners = new Set<() => void>();

/** The inbox's unread count, shown before the window's title and on the top bar's sidebar button. */
export function setDocumentUnread(count: number) {
  const next = Math.max(0, Math.floor(count));
  const changed = next !== unreadCount;
  unreadCount = next;
  if (typeof document !== "undefined" && !keptThroughReload) document.title = windowTitle();
  if (changed) unreadListeners.forEach((listener) => listener());
}

/** Calls `listener` whenever the inbox's unread count changes. */
export function onDocumentUnread(listener: () => void): () => void {
  unreadListeners.add(listener);
  return () => { unreadListeners.delete(listener); };
}

/** The inbox's unread count, as the sidebar's inbox reads it. */
export function useDocumentUnread() {
  return useSyncExternalStore(onDocumentUnread, () => unreadCount, () => 0);
}

// A title mentioning a page, a database or a person names it as it is now:
// renamed, the window and its tab follow (closedMentions.ts).
if (typeof document !== "undefined") {
  subscribePeopleDirectory(() => {
    if (cover || keptThroughReload || shown.opening || !namesReadNow(shown.titleSpans)) return;
    const title = windowTitle();
    if (document.title === title) return;
    document.title = title;
  });
}

export function setDocumentChrome({ title, titleSpans, iconHref, plain = false, pageId, opening = false }: {
  title: string;
  /** The title's spans, which say its mentions (closedMentions.ts). */
  titleSpans?: readonly TextSpan[];
  iconHref?: string;
  plain?: boolean;
  /** The page whose own name and icon these are. */
  pageId?: string;
  /** The screen that comes has yet to name itself (resetDocumentChrome). */
  opening?: boolean;
}) {
  shown = { title, plain, titleSpans, pageId, opening };
  // The name kept through a reload of the address stays while the screen opens.
  if (opening && keptThroughReload) return;
  keptThroughReload = false;
  document.title = windowTitle();
  showIcon(iconHref || APP_FAVICON_HREF);
}

// The window's icon is the page head's own icon link, its address changed.
// Chrome and Edge
// keep for an address the icon of the link the page had as it loaded and
// follow its changes, but took nothing from a second link added after: the
// icon they kept for the page — its history's and a bookmark's — stayed
// Leafen's mark under a page's emoji (Chrome 158 on a
// Mac and Edge 158 on Windows, nothing attached to them).
function showIcon(href: string) {
  let link = document.head.querySelector<HTMLLinkElement>(`link[data-${FAVICON_MARKER}="true"]`)
    ?? document.head.querySelector<HTMLLinkElement>('link[rel~="icon"]');
  if (!link) {
    link = document.createElement("link");
    link.rel = "icon";
    document.head.appendChild(link);
  }
  link.dataset.leafenDynamicFavicon = "true";
  shownIcon = href;
  link.href = href;
  link.type = href.startsWith("data:image/svg+xml") ? "image/svg+xml" : "";
}

// The same address loaded again — a new build's reload behind other tabs
// (reloadAtRest.ts), a stale screen's, a language's, the person's own —
// keeps the window's name and icon until the screen that comes names
// itself: tabs behind others that a new build reloaded read "Leafen" in the
// tab strip for minutes while they started on a busy machine (2026-11-12,
// 25 tabs).
const KEPT_CHROME_KEY = "leafen:window-chrome";
let keptThroughReload = false;
if (typeof window !== "undefined" && typeof document !== "undefined") {
  try {
    const kept = JSON.parse(window.sessionStorage.getItem(KEPT_CHROME_KEY) ?? "null") as { href?: unknown; title?: unknown; icon?: unknown } | null;
    window.sessionStorage.removeItem(KEPT_CHROME_KEY);
    if (kept?.href === window.location.href && typeof kept.title === "string" && kept.title) {
      keptThroughReload = true;
      document.title = kept.title;
      // A picture read signed in was this page's own object, gone with it.
      if (typeof kept.icon === "string" && kept.icon && !kept.icon.startsWith("blob:")) showIcon(kept.icon);
    }
  } catch {
    // No session storage: the page loads named as a new one.
  }
  window.addEventListener("pagehide", () => {
    try {
      window.sessionStorage.setItem(KEPT_CHROME_KEY, JSON.stringify({ href: window.location.href, title: document.title, icon: shownIcon }));
    } catch {
      // Named as a new page when it comes back.
    }
  });
}

/**
 * Names the window after `next` while it is held, as a database row opened
 * full names the window; the release puts back the
 * title, view and icon it showed before.
 */
export function holdDocumentChrome(next: { title: string; titleSpans?: readonly TextSpan[]; iconHref?: string }) {
  const before = shown, view = viewName, iconBefore = shownIcon;
  viewName = null;
  setDocumentChrome(next);
  return () => {
    viewName = view;
    setDocumentChrome({ title: before.title, titleSpans: before.titleSpans, iconHref: iconBefore, plain: before.plain, pageId: before.pageId,
      opening: before.opening });
  };
}

/**
 * The window named "Leafen", as a screen with no name of its own; `opening`
 * while the screen that comes has yet to name itself.
 */
export function resetDocumentChrome(opening = false) {
  setDocumentChrome({ title: "Leafen", iconHref: APP_FAVICON_HREF, opening });
}
