import { type ReactNode, useMemo } from "react";
import type { WikiDatabaseViews } from "@/components/WikiDatabaseView";
import type { ContentGraph, GraphBlock, GraphView } from "@/contentGraph";
import { readDatabaseViewChoice, useDatabaseViewChoices, writeDatabaseViewChoice } from "@/lib/databaseViewChoice";
import { wikiDatabaseLayout, wikiDatabaseViews } from "@/lib/wikiDatabaseLayout";
import type { Page } from "@/types";

/**
 * Keeps the view a visitor opens on a published page's database, a wiki's
 * Home among them: the choice lasts the visit and changes nothing of the page.
 */
export function choosePublicView(block: GraphBlock, view: Pick<GraphView, "id">) {
  writeDatabaseViewChoice(undefined, block.id, view.id);
}

// Nothing of the wiki's views changes for a visitor.
const visitorWrites: Parameters<typeof wikiDatabaseViews>[3] = { selectView: choosePublicView, updateViews: async () => {} };

/**
 * A published wiki as its owner's page shows it (WikiDatabaseView): its Home,
 * the wiki's page without its database, and its database's views, the
 * visitor's to switch between and never to change. Null for any other page.
 */
export function usePublicWiki(page: Page, graph: ContentGraph) {
  const sourceId = page.isWiki && page.wikiRootId === page.id ? page.wikiDataSourceId ?? undefined : undefined;
  const choices = useDatabaseViewChoices(Boolean(sourceId));
  const layout = useMemo(() => wikiDatabaseLayout(graph, sourceId, (blockId) => readDatabaseViewChoice(undefined, blockId)),
    // The visitor's choice turns as they switch views.
    // eslint-disable-next-line react-hooks/exhaustive-deps
    [choices, graph, sourceId]);
  if (!layout) return null;
  return {
    homeGraph: layout.homeGraph,
    views: (database: (graph: ContentGraph) => ReactNode): WikiDatabaseViews => ({
      ...wikiDatabaseViews(layout, graph, true, visitorWrites, database(layout.databaseGraph)), searchInViews: true,
    }),
  };
}
