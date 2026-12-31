import { createContext, useCallback, useContext } from "react";
import { pagePeekHref, peekModeOf } from "@/lib/pagePeek";
import { usePageLinkHref } from "@/lib/publicPageLinks";
import { usePublicPageOpener } from "@/lib/publicRowPeek";
import { pushRoute } from "@/lib/router";
import { touchScreen } from "@/lib/screenKind";

/** How a row's page in a view's peek opens a related page: in that peek, in its own way. */
export const RelatedPageOpenContext = createContext<((pageId: string) => void) | null>(null);

/**
 * A page a relation or a rollup shows, pressed on a touch screen, a tablet's
 * as a phone's: it opens as its own page, its back going back to where it
 * was pressed — not as a sheet or a window over it. Says whether it opened
 * so: a computer's opens it its own way, and a link that shows its one page
 * alone has no address for another ("#").
 */
export function openWholeOnTouch(href: string) {
  if (href === "#" || !touchScreen()) return false;
  pushRoute(href);
  return true;
}

/**
 * Opens a relation's page pressed on a row's page: in a peek over the page,
 * in the middle — whatever way the related database opens its pages — and,
 * from a page in a peek, in that peek in its own way, beside or in the
 * middle, the page shown there giving way to it. A touch screen opens it as
 * its own page (openWholeOnTouch), and so does a visitor's screen where no
 * table on the published page opens it (publicRowPeek.ts).
 */
export function useRelatedPageOpener() {
  const inViewPeek = useContext(RelatedPageOpenContext), hrefOf = usePageLinkHref(), openedWhole = usePublicPageOpener();
  return useCallback((pageId: string) => {
    if (openWholeOnTouch(hrefOf(pageId))) return;
    if (inViewPeek) return inViewPeek(pageId);
    if (openedWhole(pageId)) return;
    const params = new URL(window.location.href).searchParams;
    const mode = params.get("p") && peekModeOf(params.get("pm")) === "side" ? "side" : "center";
    pushRoute(pagePeekHref(pageId, mode));
  }, [hrefOf, inViewPeek, openedWhole]);
}
