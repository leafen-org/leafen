import type { GraphView } from "@/contentGraph";
import type { DatabaseDependencyGraphEdge } from "@/databaseQueryWire.generated";
import type { DbProperty, DbView, Page, ViewConfig } from "@/lib/types";
import type { TimelineGroupLane, TimelineLaneKind } from "./timelineLaneProjection";
import type { TimelineRowLane } from "./useTimelineRowReorder";
import { groupLine, lineRowId } from "./viewGroupLines";

/** The view as the timeline's presentation reads it. */
export function timelinePresentationView(view: GraphView): DbView {
  return { id: view.id, databaseId: view.dataSourceId, name: view.name, type: view.type as DbView["type"], config: view.config as ViewConfig, position: 0 };
}

function valueFor(row: Page, property: DbProperty) {
  if (property.type === "title") return row.title;
  if (property.type === "created_time") return row.createdAt;
  if (property.type === "last_edited_time") return row.updatedAt;
  return row.properties?.[property.id];
}

function relationIds(value: unknown) {
  const values = Array.isArray(value) ? value : value == null ? [] : [value];
  return [...new Set(values.map((candidate) => String(candidate ?? "").trim()).filter(Boolean))];
}

/** Its bars' links read from their rows' relation values, where no dependency graph of the server's stands for them. */
export function timelineRelationEdges(items: readonly { row: Page }[], property: DbProperty) {
  return items.flatMap((item) => relationIds(valueFor(item.row, property)).map((predecessorRowId) => ({ predecessorRowId, successorRowId: item.row.id })));
}

/**
 * The links read, as their rows name them now: a row's Blocked by decides
 * its links (database_dependency_relations.go) and shows what is written
 * here at once — a link drawn, taken away, taken back or given again by a
 * ⌘Z — where a read may be from before it. A row holding no such value keeps
 * the links read of it.
 */
export function linksAsRowsName(read: readonly DatabaseDependencyGraphEdge[], items: readonly { row: Page }[], property: DbProperty): readonly DatabaseDependencyGraphEdge[] {
  const pair = (edge: { predecessorRowId: string; successorRowId: string }) => `${edge.predecessorRowId}\u0000${edge.successorRowId}`;
  const naming = items.filter((item) => valueFor(item.row, property) !== undefined);
  const named = new Map(timelineRelationEdges(naming, property).map((edge) => [pair(edge), edge]));
  const rows = new Set(naming.map((item) => item.row.id));
  const kept = read.filter((edge) => !rows.has(edge.successorRowId) || named.has(pair(edge)));
  for (const edge of kept) named.delete(pair(edge));
  return kept.length === read.length && !named.size ? read : [...kept, ...[...named.values()].map((edge) => ({ id: "", ...edge }))];
}

/**
 * The rows the timeline draws in lanes — its table's, else its bars and what
 * stands for them — with their parents and groups, in lane order; grouped,
 * each named by its line (viewGroupLines.ts), a row under several groups (a
 * tag's, a person's) having a lane under each.
 */
export function timelineRowLanes(
  lanes: Record<"table" | "bars" | "away" | "subitemLinks" | "undatedLanes", readonly { row: Page; lane: number }[]> & { groups: readonly TimelineGroupLane[] },
  table: boolean,
): TimelineRowLane[] {
  const groupAt = (lane: number) => lanes.groups.reduce<string | undefined>((at, group) => group.lane < lane ? group.key : at, undefined);
  const drawn = table ? lanes.table : [...lanes.bars, ...lanes.away, ...lanes.subitemLinks, ...lanes.undatedLanes];
  return drawn.map(({ row, lane }) => {
    const group = lanes.groups.length ? groupAt(lane) : undefined;
    return { id: groupLine(group, row.id), lane, parentId: row.subitemParentId ?? null, group };
  }).sort((a, b) => a.lane - b.lane);
}

/** A grouped timeline's lanes but its rows', each in its group: what a row dragged over them lands in (useTimelineRowReorder). */
export function timelineZoneLanes(lanes: { groups: readonly TimelineGroupLane[]; kinds: readonly TimelineLaneKind[] }) {
  return lanes.kinds.flatMap((kind, lane) => {
    const group = kind === "row" || kind === "newGroup" ? undefined : lanes.groups.filter((candidate) => candidate.lane <= lane).at(-1)?.key;
    return group === undefined ? [] : [{ lane, group, head: kind === "head" || kind === "columns" }];
  });
}

/**
 * The rows its lanes draw (timelineRowLanes), each once, in lane order: the
 * order a view keeping its own writes down when a row is made or moved in
 * it. With its table shut and no groups the rows of no date draw no lane, so
 * they stay out of that order — placed ones keep their places, the others
 * come after.
 */
export function timelineShownRowIds(lines: readonly { id: string }[]) {
  return [...new Set(lines.map((line) => lineRowId(line.id)))];
}
