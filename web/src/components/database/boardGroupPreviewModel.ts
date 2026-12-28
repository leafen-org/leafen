import type { GraphProperty, GraphView } from "@/contentGraph";
import type { DbProperty, FilterGroup, Page, ViewFilter } from "@/lib/types";
import type { BoardGroupPreviewFilters } from "./BoardGroupPreview";
import type { DatabaseFilterSnapshot } from "./databaseFilterSnapshot";
import type { QueryBounds } from "./query";
import { cardSubitemFilter } from "./subitemFilterScope";
import { tableColumnSettings } from "./tablePropertyMenuModel";
import { projectVisibleProperties, tableColumnWidth } from "./tableViewModel";

/** A column of a group's preview and how wide it is. */
export type BoardGroupPreviewColumn = { property: DbProperty; width: number };

/**
 * The columns of a group's preview: those its source's first table view
 * (`table`, its settings) shows, in that table's order and widths, the
 * group's own property right after the title whatever the table says of it.
 * It is how the rows are looked at, no guard: a property the table hides is
 * read wherever else it shows. Where the source has no table, every property
 * in the database's order, 200px wide and the title 276.
 */
export function boardGroupPreviewColumns(
  properties: readonly DbProperty[], groupPropertyId: string | undefined, table: Readonly<Record<string, unknown>> | undefined,
): BoardGroupPreviewColumn[] {
  const byId = new Map(properties.map((property) => [property.id, property]));
  const shown = table ? projectVisibleProperties({ ...tableColumnSettings(table), properties: properties.map((property) => ({ ...property, position: String(property.position) })) })
    .flatMap(({ id }) => byId.get(id) ?? []) : [...properties].sort((left, right) => Number(right.type === "title") - Number(left.type === "title"));
  const group = groupPropertyId ? byId.get(groupPropertyId) : undefined;
  const ordered = group && group.type !== "title" ? shown.filter((property) => property !== group) : shown;
  if (ordered !== shown && group) ordered.splice(ordered.findIndex((property) => property.type === "title") + 1, 0, group);
  return ordered.map((property) => ({ property,
    width: table ? tableColumnWidth(table, property.id, property.type) : property.type === "title" ? 276 : 200 }));
}

/**
 * The rule that keeps a board group's rows, as the group preview shows
 * it in "규칙 1개": the group's option, person, page or check, or no value for
 * the group of none. A group of dates, numbers or text ranges has none.
 */
function boardGroupRule(property: { id: string; type: string }, key: string, ranged: boolean): ViewFilter | null {
  if (ranged) return null;
  if (key === "__none") return { propertyId: property.id, operator: "is_empty" };
  switch (property.type) {
    case "select":
    case "status":
      return { propertyId: property.id, operator: "equals", value: [key] };
    case "multi_select":
    case "person":
    case "created_by":
    case "last_edited_by":
    case "relation":
      return { propertyId: property.id, operator: "contains", value: [key] };
    case "checkbox":
      return { propertyId: property.id, operator: "equals", value: key === "true" };
    default:
      return null;
  }
}

function hasTerms(group: unknown): group is FilterGroup {
  const value = group as FilterGroup | undefined;
  return Array.isArray(value?.filters) && (value.filters.length > 0 || (value.groups?.length ?? 0) > 0);
}

/**
 * The table a group's preview starts as: the board's own filters and
 * sorts with the group's rule first among its rules, and the board's
 * sub-item option. Only what decides the rows comes along. A chart's
 * group has its rule as a filter of its own instead, "상태: 완료" first in
 * the bar.
 */
export function boardGroupPreviewView(board: GraphView, rule: ViewFilter | null, ruleAsPill = false): GraphView {
  const config = board.config;
  const legacy = Array.isArray(config.filters) && config.filters.length > 0
    ? { conjunction: config.filterConjunction === "or" ? "or" as const : "and" as const, filters: config.filters as ViewFilter[] }
    : undefined;
  const own = hasTerms(config.filterGroup) ? config.filterGroup : legacy;
  const filterGroup: FilterGroup | undefined = rule && !ruleAsPill
    ? { conjunction: "and", filters: [rule], ...(own ? { groups: [own] } : {}) }
    : own;
  const quickFilters = [...(rule && ruleAsPill ? [rule] : []), ...(Array.isArray(config.quickFilters) ? config.quickFilters : [])];
  return {
    ...board, type: "table",
    config: {
      ...(filterGroup ? { filterGroup } : {}),
      ...(quickFilters.length ? { quickFilters } : {}),
      ...(Array.isArray(config.sorts) && config.sorts.length ? { sorts: config.sorts } : {}),
      ...(config.subtasks ? { subtasks: config.subtasks } : {}),
    },
  };
}

/**
 * What a board's pinned group preview filters from: its view, filters, rows
 * and bounds, and the database's own container a saved view links. None
 * without the view's filter snapshot.
 */
export function boardGroupPreviewFilters(snapshot: {
  view: GraphView; properties: readonly GraphProperty[]; dataSource: { id: string }; queryBounds: QueryBounds;
  currentUserId?: string; filterSnapshot?: DatabaseFilterSnapshot; sourceContainerId?: string;
  databaseFeatures?: { subitems?: { enabled?: unknown; parentPropertyId?: unknown } | null };
}, groupProperty: { id: string; type: string }, ranged: boolean, rows: readonly Page[], pagesById: Readonly<Record<string, Page>>,
): BoardGroupPreviewFilters | undefined {
  if (!snapshot.filterSnapshot) return undefined;
  return {
    view: snapshot.view, graphProperties: snapshot.properties, snapshot: snapshot.filterSnapshot,
    lockedFilter: cardSubitemFilter(snapshot.view, snapshot.databaseFeatures?.subitems),
    rule: (key) => boardGroupRule(groupProperty, key, ranged),
    rows, pagesById, bounds: snapshot.queryBounds, currentUserId: snapshot.currentUserId,
    save: snapshot.sourceContainerId ? { containerId: snapshot.sourceContainerId, dataSourceId: snapshot.dataSource.id } : undefined,
  };
}
