import { blockInPlace, createInlineDatabase, type ContentGraph, type GraphBlock, type GraphOperation } from "@/contentGraph";
import { DEFAULT_DATABASE_TITLE } from "@/components/editor/databaseTitles";
import { newDatabaseNames } from "@/lib/fullPageDatabase";
import { markFreshDatabase } from "@/lib/freshDatabases";
import { databaseBlockMembers, withDatabaseBlockMembers } from "@/lib/nativeDataSourceManagement";
import { databaseSourceLeft } from "@/lib/databaseSourceHistory";
import type { Dispatch, SetStateAction } from "react";
import { overlayPendingGraphOperations } from "./pendingGraphOverlay";

/**
 * "비어 있는 새 데이터 소스" on the start panel of a database just made that
 * linked an existing source in its place and came back from its "새 보기" by
 * "←": the block is the empty database it was again — the source of its own
 * that went as it linked the other comes back empty (databaseSourceLeft), with
 * a table view and a title column, its linked views gone and the linked
 * source left as it is. Null for a block that had none of its own.
 */
export function blankSourceInPlaceOperations(block: GraphBlock, graph: ContentGraph, pageId: string, name?: string) {
  const dataSourceId = databaseSourceLeft(block, databaseBlockMembers(block), graph);
  if (!dataSourceId) return null;
  const made = createInlineDatabase(graph.blocks, name?.trim() || DEFAULT_DATABASE_TITLE, pageId, newDatabaseNames());
  const view = { ...made.views[0], dataSourceId }, title = { ...made.properties[0], dataSourceId };
  const operations: GraphOperation[] = [
    { kind: "upsertDataSource", dataSource: { ...made.dataSource, id: dataSourceId } },
    { kind: "upsertView", view },
    { kind: "upsertProperty", property: title },
    { kind: "upsertBlock", block: blockInPlace(withDatabaseBlockMembers(block, [dataSourceId], [], view.id)) },
    ...graph.views.filter((linked) => linked.containerId === block.id)
      .map(({ id }): GraphOperation => ({ kind: "deleteView", viewDeletion: { id } })),
  ];
  return { dataSourceId, operations };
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
  const blank = blankSourceInPlaceOperations(block, graph, page.pageId, name);
  if (!blank) return null;
  const { dataSourceId, operations } = blank;
  markFreshDatabase(dataSourceId, 1);
  page.setGraph((current) => overlayPendingGraphOperations(current, operations));
  return { dataSourceId, saved: page.graphWrites.commit(page.pageId, operations) };
}
