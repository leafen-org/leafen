import { blockInPlace, createInlineDatabase, type ContentGraph, type GraphBlock, type GraphOperation } from "@/contentGraph";
import { DEFAULT_DATABASE_TITLE } from "@/components/editor/databaseTitles";
import { newDatabaseNames } from "@/lib/fullPageDatabase";
import { markFreshDatabase } from "@/lib/freshDatabases";
import { withDatabaseBlockMembers } from "@/lib/nativeDataSourceManagement";
import type { Dispatch, SetStateAction } from "react";
import { overlayPendingGraphOperations } from "./pendingGraphOverlay";

/**
 * "비어 있는 새 데이터 소스" on the start panel of a database just made that
 * linked an existing source in its place and came back from its "새 보기" by
 * "←": the block becomes a new empty database again, with a source, a table
 * view and a title column of its own, its linked views gone and the linked
 * source left as it is.
 */
export function blankSourceInPlaceOperations(block: GraphBlock, graph: ContentGraph, pageId: string, name?: string) {
  const made = createInlineDatabase(graph.blocks, name?.trim() || DEFAULT_DATABASE_TITLE, pageId, newDatabaseNames());
  const [view] = made.views, [title] = made.properties;
  const operations: GraphOperation[] = [
    { kind: "upsertDataSource", dataSource: made.dataSource },
    { kind: "upsertView", view },
    { kind: "upsertProperty", property: title },
    { kind: "upsertBlock", block: blockInPlace(withDatabaseBlockMembers(block, [made.dataSource.id], [], view.id)) },
    ...graph.views.filter((linked) => linked.containerId === block.id)
      .map(({ id }): GraphOperation => ({ kind: "deleteView", viewDeletion: { id } })),
  ];
  return { dataSourceId: made.dataSource.id, operations };
}

/**
 * Puts the new empty database in the block's place on the page drawn
 * (blankSourceInPlaceOperations) at the press, named as its search named it,
 * then saves it: the source's ID, and whether it was saved — a CSV imported
 * into it waits for that.
 */
export function blankDatabaseInPlace(blockId: string, page: {
  pageId: string | undefined;
  readGraph(): ContentGraph;
  setGraph: Dispatch<SetStateAction<ContentGraph>>;
  graphWrites: { commit(pageId: string, operations: GraphOperation[]): Promise<boolean> };
}, name?: string): { dataSourceId: string; saved: Promise<boolean> } | null {
  const graph = page.readGraph(), block = graph.blocks.find((candidate) => candidate.id === blockId);
  if (!page.pageId || !block) return null;
  const { dataSourceId, operations } = blankSourceInPlaceOperations(block, graph, page.pageId, name);
  markFreshDatabase(dataSourceId, 1);
  page.setGraph((current) => overlayPendingGraphOperations(current, operations));
  return { dataSourceId, saved: page.graphWrites.commit(page.pageId, operations) };
}
