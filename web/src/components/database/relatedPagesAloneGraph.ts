import { useMemo } from "react";
import type { GraphBlock, GraphDataSource, GraphProperty } from "@/contentGraph";
import type { ProductPages } from "@/components/product/productPagesContext";
import { useProductPagesSelect } from "@/components/product/productPagesStore";
import { relationLeadsTo, rollupLeadsThrough } from "@/lib/closedDatabase";
import { useRelatedPagesAlone, type RelatedPagesAlone } from "@/lib/relatedPagesAlone";
import type { Session } from "@/types";
import { databaseBlockMembers } from "@/lib/nativeDataSourceManagement";
import { addRelationTargetIds, nativeDatabaseHydratedRelationTargetIds, type DatabaseFilterGraph } from "./databaseFilterSnapshot";
import type { PropertyCellSnapshot } from "./propertyCellTypes";

const sharedWithReader = (pages: ProductPages | null) => pages?.sharedPageIds?.join(" ") ?? "";
const nothingAsked = () => "";

/**
 * A database's graph with the pages its relations name of databases closed to
 * the reader that are shared with them by themselves (lib/relatedPagesAlone.ts),
 * so every cell, card, group, chart and filter of its views names them alike.
 * The graph itself where its relations lead to none closed: a relation of a
 * database shown here, or one a rollup goes on through there, leads to one
 * its graph has, or to one its reader can't open.
 */
export function useGraphWithPagesAlone(graph: DatabaseFilterGraph, block: GraphBlock, dataSources: readonly GraphDataSource[],
  session: Session | null, workspaceId: string): DatabaseFilterGraph {
  const closed = useMemo(() => {
    const members = databaseBlockMembers(block), shown = new Set([...members.own, ...members.linked.map(({ dataSourceId }) => dataSourceId)]);
    const here = new Set(dataSources.map(({ id }) => id));
    const bySource: Record<string, GraphProperty[]> = {};
    for (const property of graph.properties) (bySource[property.dataSourceId] ??= []).push(property);
    const targets = graph.properties.flatMap((property) => !shown.has(property.dataSourceId) ? []
      : property.type === "relation" ? [relationLeadsTo(property)] : property.type === "rollup" ? rollupLeadsThrough(property, bySource) : []);
    return [...new Set(targets.filter((id) => id && !here.has(id)))].sort().join(" ");
  }, [block, dataSources, graph.properties]);
  const shared = useProductPagesSelect(session && closed ? sharedWithReader : nothingAsked);
  const alone = useRelatedPagesAlone(session, workspaceId, closed, shared);
  return useMemo(() => alone ? { ...graph, alone } : graph, [alone, graph]);
}

/**
 * The related pages known to be read or out of the reader's sight: not those
 * of a database not answered for yet, which a cell shows on their way.
 */
export function hydratedTargetsOf(graph: DatabaseFilterGraph): ReadonlySet<string> {
  const hydrated = nativeDatabaseHydratedRelationTargetIds(graph), waiting = graph.alone?.waiting;
  if (!waiting?.size) return hydrated;
  const relations = new Set(graph.properties.flatMap(({ id, type, config }) => type === "relation" && waiting.has(String(config.relationDatabaseId)) ? [id] : []));
  const coming = new Set<string>();
  for (const row of graph.rows) addRelationTargetIds(row.values, relations, coming);
  return new Set([...hydrated].filter((id) => !coming.has(id)));
}

const NONE_CLOSED: PropertyCellSnapshot["relationPagesByDataSourceId"] = {};
const CLOSED = Object.freeze({ error: "closed" });

/** What a relation's picker says of its database: one closed to the reader has no pages to choose from. */
export function closedDatabasesOf(alone: RelatedPagesAlone | undefined): PropertyCellSnapshot["relationPagesByDataSourceId"] {
  return alone?.closed.size ? Object.fromEntries([...alone.closed].map((id) => [id, CLOSED])) : NONE_CLOSED;
}
