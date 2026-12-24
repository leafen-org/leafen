import { useMemo } from "react";
import { i18next } from "@/i18n";
import { emptyContentGraph, type ContentGraph, type GraphBlock, type GraphView, type GraphViewType } from "@/contentGraph";
import { linkedDatabaseName } from "@/components/editor/databaseTitles";
import { useProductPagesNow, useProductPagesSelect } from "@/components/product/productPagesStore";
import type { DatabaseContainerSource } from "@/lib/databaseContainerPicker";
import { dashboardBeside, linkedViewBeside, newDatabaseBeside, withDatabaseBeside, type DatabaseBeside, type DatabaseBesidePlacing, type DatabaseLeaving } from "@/lib/databasePlacedBeside";
import { createNativePage } from "@/lib/pageCreationService";
import { useOpenPageGraphStore } from "@/lib/pageGraphStore";
import { inlineDatabasePeekHref, openPagePeek } from "@/lib/pagePeek";
import { heldRefusalReason } from "@/lib/productErrorHeldMeaning";
import { pushRoute } from "@/lib/router";
import { makePageDatabase, showDatabasePageHere } from "@/lib/savedViewPage";
import { madeAfterPaint } from "./madeAfterPaint";
import type { Page, Session } from "@/types";

/**
 * Where a view or a source a database takes no longer goes
 * (lib/databaseSourceHistory.ts), and what puts it there: right under the
 * database on its page, or, beside a full-page one, whose page holds nothing
 * else, on a new page next to it, open in a side peek.
 */
export type SourcesBeside = {
  place: "page" | "newPage";
  /** Whether the reader may put blocks on the database's page: not one shared the database alone. */
  room: boolean;
  /** Another database's source in a linked view of its own, asking for its view, in a layout, or a view as it stands. */
  linked(source: DatabaseContainerSource, from?: { type: GraphViewType } | { view: GraphView }, leaving?: DatabaseLeaving): void;
  /** A new empty database, its start panel open. */
  own(): void;
  /** A dashboard of its own, with no widget yet. */
  dashboard(): void;
};

export function useSourcesBeside({ block, pageId, workspaceId, session, placing, ownPage }: {
  block: GraphBlock | undefined;
  pageId: string;
  workspaceId: string;
  session: Session | null | undefined;
  placing: Partial<DatabaseBesidePlacing> | undefined;
  /** The database is opened alone, on its own page or in a peek. */
  ownPage: boolean;
}): SourcesBeside | null {
  const fullPage = useProductPagesSelect((product) => ownPage && !block?.parentId
    && product?.pages.some(({ id, kind }) => id === pageId && kind === "database") === true);
  const productNow = useProductPagesNow(), graphStore = useOpenPageGraphStore();
  const room = Boolean(block && placing?.canPlaceBeside?.(block));
  return useMemo(() => {
    const place = placing?.placeBeside, leave = placing?.leaveSource;
    if (!block || !place || !leave || !session) return null;
    // The press's frame shows its menu gone; the database is drawn in the next, its start window taking a key pressed between.
    const put = (make: (graph: ContentGraph, on: string) => DatabaseBeside, title: string, leaving?: DatabaseLeaving) => void madeAfterPaint(async () => {
      if (!fullPage) {
        const placed = place(block, make, leaving);
        // Opened alone, its page under it isn't in sight: what stands there opens in a side peek.
        if (placed && ownPage) pushRoute(inlineDatabasePeekHref(pageId, placed));
        return;
      }
      if (leaving) leave(block, leaving);
      const product = productNow(), page = product?.pages.find(({ id }) => id === pageId);
      if (!product || !page) return;
      const failed = i18next.t("databaseView:beside.couldntMake");
      const announce: NonNullable<typeof product.onStatus> = (message, tone) => product.onStatus?.(message, tone);
      const refresh = () => product.refreshPages?.() ?? Promise.resolve();
      // In the teamspace or among the private pages, as the page it is next to.
      const next = { parentId: page.parentId || undefined, teamspaceId: page.teamspaceId || undefined };
      const held = graphStore?.get();
      const makeOn = (on: string) => {
        const made = make(emptyContentGraph, on);
        const shown = withDatabaseBeside(emptyContentGraph, made, [made.block], made.container);
        // What its page here holds of the source shows till the new page is read.
        const rows = made.source && held ? held.rows.filter(({ dataSourceId }) => dataSourceId === made.source?.dataSourceId) : [];
        return { operations: made.operations, pageTitle: title, graph: { ...shown, rows } };
      };
      const shown = showDatabasePageHere(session, {
        workspaceId, place: next, make: makeOn, outbox: product.mutationOutbox, pages: product.pages, announce, refresh, failed,
        onPageChange: (change) => product.setData((current) => ({ ...current, pages: change(current.pages) })),
        refused: () => undefined,
      });
      if (shown) { openPagePeek(shown.id); return; }
      void createNativePage(session, { ...next, title: "", workspaceId: workspaceId || page.workspaceId }).then(async (made: Page) => {
        const { operations, pageTitle } = makeOn(made.id);
        await makePageDatabase(session, made, { operations, pageTitle });
        await refresh();
        openPagePeek(made.id);
      }).catch((error: unknown) => announce(heldRefusalReason(error) || failed, "error"));
    });
    return {
      place: fullPage ? "newPage" : "page", room,
      linked: (source, from, leaving) => put((graph, on) => linkedViewBeside(graph, on, source, from), linkedDatabaseName(undefined, source.title), leaving),
      own: () => put(newDatabaseBeside, ""),
      dashboard: () => put(dashboardBeside, ""),
    };
  }, [block, fullPage, graphStore, ownPage, pageId, placing, productNow, room, session, workspaceId]);
}
