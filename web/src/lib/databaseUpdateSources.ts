import { useCallback } from "react";
import type { ContentGraph, GraphBlock } from "@/contentGraph";
import { databaseBlockMembers } from "./nativeDataSourceManagement";
import { useOpenPageGraphStore, usePageGraphSelect } from "./pageGraphStore";

/**
 * The sources whose updates are a database's own, separated by commas as
 * the workspace's updates take them (workspace_activity_read.go): each of
 * its own sources — a database of two sources opened alone lists both
 * sources' row edits and none of a source it shows from another database; a
 * linked database's, the source it shows (`shown`). Its updates panel and
 * its version history read them alike.
 */
export function databaseUpdateSourceIds(block: GraphBlock | undefined, shown: string) {
  const own = block ? databaseBlockMembers(block).own : [];
  return (own.length > 0 ? own : [shown]).filter(Boolean).join(",");
}

/** A database's own updates' sources by its block on the open page (databaseUpdateSourceIds). */
export function useDatabaseUpdateSourceIds(blockId: string, shown: string) {
  const blockOf = useCallback((graph: ContentGraph) => graph.blocks.find((candidate) => candidate.id === blockId), [blockId]);
  const block = usePageGraphSelect(useOpenPageGraphStore(), blockOf);
  return databaseUpdateSourceIds(block, shown);
}
