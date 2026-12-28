import type { GraphProperty, GraphRow, GraphView } from "@/contentGraph";
import type { DbProperty, Page } from "@/lib/types";
import { boardSubgroupConfig } from "./boardSubgroupModel";
import { tableGrouper, tableGroupsOf } from "./tableGrouping";
import { tableGroupPages, tableGroupValueReader } from "./tableGroupValues";
import type { ViewRowsRead } from "./viewRowProjection";

/**
 * The shown rows of the open row's group — and of its sub-group, on a board
 * split again — in the order they show, which a peek's ∧ and ∨ (and ⌃⇧K,
 * ⌃⇧J) step through. A row in several groups (tags, people) steps through
 * the first of them; a view that groups by nothing, all its rows.
 */
export function rowsOfItsGroup(shown: readonly GraphRow[], rowId: string, { properties, view, currentUserId, rows, related }: {
  properties: readonly GraphProperty[]; view: GraphView; currentUserId?: string; rows: readonly GraphRow[]; related: ViewRowsRead | null;
}): readonly GraphRow[] {
  const groupings = [{ id: view.config.groupBy, config: view.config }];
  if (view.type === "board") groupings.push({ id: view.config.subGroupBy, config: boardSubgroupConfig(view.config) });
  let kept = shown;
  for (const { id, config } of groupings) {
    const property = typeof id === "string" ? properties.find((candidate) => candidate.id === id) : undefined;
    if (property) kept = sameGroup(kept, rowId, property, { properties, config, currentUserId, rows, related });
  }
  return kept;
}

function sameGroup(shown: readonly GraphRow[], rowId: string, property: GraphProperty, { properties, config, currentUserId, rows, related }: {
  properties: readonly GraphProperty[]; config: Record<string, unknown>; currentUserId?: string; rows: readonly GraphRow[]; related: ViewRowsRead | null;
}): readonly GraphRow[] {
  // Its groups read through relations as the view's do (ViewRowsRead).
  const pagesById = related?.pagesById as Readonly<Record<string, Page>> | undefined;
  const propsByDb = related?.propsByDatabaseId as Readonly<Record<string, readonly DbProperty[]>> | undefined;
  const groupsOf = tableGroupsOf(property, tableGrouper(property, { config, currentUserId, ...tableGroupPages(properties, rows, pagesById, propsByDb) }));
  const valueOf = tableGroupValueReader(property, properties, rows, pagesById, propsByDb);
  const byId = new Map(shown.map((row) => [row.id, row]));
  // A sub-item goes in its top row's group, as a grouped view shows it (listGroups).
  const top = (row: GraphRow) => {
    let at = row;
    for (const seen = new Set<string>(); at.subitemParentId && byId.has(at.subitemParentId) && !seen.has(at.id);) {
      seen.add(at.id);
      at = byId.get(at.subitemParentId)!;
    }
    return at;
  };
  const keysOf = (row: GraphRow) => groupsOf(valueOf(top(row))).map((group) => group.key);
  const open = byId.get(rowId);
  if (!open) return shown;
  const key = keysOf(open)[0];
  return shown.filter((row) => keysOf(row).includes(key));
}
