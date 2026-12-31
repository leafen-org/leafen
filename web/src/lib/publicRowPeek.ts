import { createContext, useCallback, useContext, useMemo } from "react";
import type { ContentGraph } from "@/contentGraph";
import { usePageLinkHref } from "./publicPageLinks";
import { pushRoute } from "./router";

/**
 * Whether a table on the published page being read opens a database page
 * beside itself: one of its own rows. A related page out of them — of a
 * database on another published page, or any from a row's own page — has no
 * table there to open it, and opens as its own page.
 */
export const PublicRowPeekContext = createContext<((pageId: string) => boolean) | null>(null);

/** That of a published page's body, and of the page it is opened over. */
export function usePublicRowPeek(graph: ContentGraph) {
  const under = useContext(PublicRowPeekContext);
  return useMemo(() => {
    // A database carried for its related pages alone comes with no view of it.
    const shown = new Set(graph.views.map((view) => view.dataSourceId));
    const rows = new Set(graph.rows.flatMap((row) => shown.has(row.dataSourceId) ? [row.id] : []));
    return (pageId: string) => rows.has(pageId) || Boolean(under?.(pageId));
  }, [graph, under]);
}

/**
 * Opens a page as its own page where a visitor's screen has no table to open
 * it beside, and says whether it was such a page. Through a link that shows
 * its one page alone it stays named and opens nothing.
 */
export function usePublicPageOpener() {
  const publicPeek = useContext(PublicRowPeekContext), hrefOf = usePageLinkHref();
  return useCallback((pageId: string) => {
    if (!publicPeek || publicPeek(pageId)) return false;
    const href = hrefOf(pageId);
    if (href !== "#") pushRoute(href);
    return true;
  }, [hrefOf, publicPeek]);
}
