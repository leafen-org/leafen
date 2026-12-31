import { createContext, useContext } from "react";
import { pageHref } from "./navigation";

// A published page opens its page links inside the share link or site it was
// opened from, so the visitor stays on the site. The server projects each link:
// a target the visitor can open carries its current title, and one that is
// not published carries only the "unavailable" mark.

/** Where a link to a page goes, or empty where it goes nowhere (opensNoPage). */
export type PublicPageHref = (pageId: string) => string;

/**
 * A view link's: it shows its one page, so what names another page, its
 * databases' rows among them, opens nothing there and is drawn as something
 * that can't be pressed.
 */
export const opensNoPage: PublicPageHref = () => "";

export const PublicPageHrefContext = createContext<PublicPageHref | null>(null);

/** The public page's link builder, or null outside published pages. */
export function usePublicPageHref() {
  return useContext(PublicPageHrefContext);
}

/** Where a page's link goes from here: in the site or link a published page is read through, or else the page's own address. */
export function usePageLinkHref(): PublicPageHref {
  return useContext(PublicPageHrefContext) ?? pageHref;
}

/** Whether what names a page opens it: everywhere but at a view link (opensNoPage). */
export function usePagesOpen() {
  return useContext(PublicPageHrefContext) !== opensNoPage;
}
