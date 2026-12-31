import { useDeferredValue, useMemo } from "react";
import type { GraphProperty, GraphRow, GraphView } from "@/contentGraph";
import type { DbProperty, DbView, Page, ViewConfig } from "@/lib/types";
import { nativeBoardQueryBounds } from "./boardViewModel";
import { galleryPresentationPage, galleryPresentationProperty } from "./galleryViewModel";
import { applyView, viewRowQuery } from "./query";
import { readScopedRows } from "./subitemFilterScope";
import { rowsInViewOrder, viewKeepsOwnRowOrder } from "./viewRowOrder";
import { useRelativeSprintsVersion } from "./databaseSprintContext";
import { effectiveFilterGroup } from "@/shared/database/queryFilterGroups";
import type { QueryProperty, QueryViewConfig } from "@/shared/database/queryTypes";
import { lookupById, lookupOver } from "@/lib/keptLookup";
import { rowTypedOn } from "@/lib/rowTypedIn";
import { peopleNamesRead, usePeopleNamesRead } from "./viewPeopleNames";
import { nativeDatabaseFilterSnapshot, type DatabaseFilterGraph, type DatabaseFilterSnapshot } from "./databaseFilterSnapshot";
import { itemsReplacedFrom, moveItems, placesById, replaceItems, workedOutBefore, type Places } from "@/lib/rowsReplaced";

const NO_PAGES: Readonly<Record<string, Page | undefined>> = Object.freeze({});

/**
 * What a view's filters, sorts and search read other pages' values with: the
 * read its cells draw them from (PropertyValueReadContext) — the pages it has
 * read, related ones beside its own, and every database's properties. A
 * formula or a rollup reading through a relation keeps and orders a row by the
 * value its cell shows: without them, a formula following a relation read
 * every related page's value as empty, and a filter on it kept no row. Every
 * view hands it over, as it hands it to its conditional colors; null only
 * where no page beyond the rows themselves is read.
 */
export type ViewRowsRead = {
  pagesById: Readonly<Record<string, Page | undefined>>;
  propsByDatabaseId: Readonly<Record<string, readonly DbProperty[] | undefined>>;
};

/** The read a database's filter snapshot holds, as a view's rows take it (ViewRowsRead). */
export function viewRowsReadOf(snapshot: Pick<DatabaseFilterSnapshot, "pagesById" | "propertiesByDatabase">): ViewRowsRead {
  return { pagesById: snapshot.pagesById, propsByDatabaseId: snapshot.propertiesByDatabase };
}

/** The read a graph's rows and properties make (ViewRowsRead): its rows' pages and each of its databases' properties. */
export function graphViewRowsRead(graph: DatabaseFilterGraph, workspaceId: string, currentUserId?: string): ViewRowsRead {
  return viewRowsReadOf(nativeDatabaseFilterSnapshot({ currentUserId: currentUserId ?? "", graph, snapshotIdentity: "", workspaceId }));
}

/**
 * A view's rows in its order: its filters and sorts applied, as the table,
 * the list and other card views and the sidebar's database view sections
 * show them; with sub-items, as its sub-item filter option says. The row
 * typed in now keeps its place as its typing began while the filters no
 * longer keep it (rowTypedIn.ts).
 */
export function projectRows({
  currentUserId,
  pageId,
  properties,
  rows,
  view,
  workspaceId,
  subitems,
  related,
}: {
  currentUserId?: string;
  pageId: string;
  properties: readonly GraphProperty[];
  rows: readonly GraphRow[];
  view: GraphView;
  workspaceId: string;
  /** With sub-items on: where the rows shown though not kept by the filter are written. */
  subitems?: { faded: ReadonlySet<string> };
  /** The read its cells draw values from, which a filter or sort on a formula or a rollup reads through (ViewRowsRead). */
  related: ViewRowsRead | null;
}): GraphRow[] {
  // A view with no filter, sort, search or order of its own shows its rows
  // as given, the same list.
  if (!subitems && showsRowsAsGiven(view, properties)) return rows as GraphRow[];
  const titleProperty = properties.find((property) => property.type === "title");
  const presentationView: DbView = {
    id: view.id,
    databaseId: view.dataSourceId,
    name: view.name,
    type: view.type as DbView["type"],
    position: 0,
    config: view.config as ViewConfig,
  };
  const props = properties.map(galleryPresentationProperty);
  // A query that reads each row alone (placedRowsKept) places rows changed
  // in place again, not every row, and the same rows again as they were
  // while what it reads of the view and its properties stays.
  const inputs = !subitems && readsRowsAlone(view, properties)
    ? [queryKey(view), rowOrderKey(view), propertiesKey(properties), currentUserId, pageId, workspaceId, new Date().toDateString(),
      peopleNamesRead(...propertiesRead(view, properties))] : null;
  const kept = inputs && placedRowsKept.get(rows);
  if (kept && placedStill(kept) && kept.inputs.length === inputs.length && kept.inputs.every((input, index) => input === inputs[index])) return kept.placed as GraphRow[];
  const pageOf = (row: GraphRow, index: number) => presentedRow(row, titleProperty, workspaceId, index);
  const again = inputs && placedAgain(rows, inputs, () => viewRowQuery(props, presentationView, {},
    { currentPageId: pageId, currentUserId }, nativeBoardQueryBounds), pageOf);
  if (again) return again;
  const pages = rows.map(pageOf);
  // The rows' pages over the related ones, read through both rather than
  // every page copied into one record (lib/keptLookup.ts).
  const pagesById = lookupOver(related?.pagesById ?? NO_PAGES, lookupById(pages)) as Record<string, Page>;
  const places = placesById(rows, (row) => row.id);
  // The row typed in, where it stands as its typing began alone.
  let typedIn: GraphRow | undefined;
  const idsOf = (config: ViewConfig | undefined) => {
    const shownOf = (list: Page[]) => applyView(list, props, { ...presentationView, config }, pagesById,
      { currentPageId: pageId, currentUserId, propsByDb: related?.propsByDatabaseId as Record<string, DbProperty[]> | undefined }, nativeBoardQueryBounds).map((page) => page.id);
    const ids = shownOf(pages), typedOn = rowTypedOn(), at = typedOn && places.get(typedOn.id);
    if (!typedOn || at === undefined || ids.includes(typedOn.id)) return ids;
    const began = shownOf(pages.map((page, index) => index === at ? pageOf(typedOn, at) : page));
    if (!began.includes(typedOn.id)) return ids;
    typedIn = typedOn;
    return began;
  };
  const rowsOf = (ids: readonly string[]) => ids.flatMap((id) => { const at = places.get(id); return at === undefined ? [] : [rows[at]]; });
  if (!subitems) {
    const placed = rowsOf(idsOf(presentationView.config));
    if (inputs) placedRowsKept.set(rows, { inputs, placed, order: viewOrderPlaces(pages, presentationView.config), typedIn });
    return placed;
  }
  // With sub-items, the view's filter keeps rows and its sub-item option
  // says which rows around them show, those not kept faded.
  const scoped = readScopedRows(rows, presentationView.config, (config) => rowsOf(idsOf(config)));
  subitems.faded = scoped.faded;
  return scoped.rows;
}

type Placing<Related> = { rows: readonly GraphRow[]; view: GraphView; related?: Related; sprints?: number; names?: number };

/**
 * The rows and the view a view's order is worked out from, with what else
 * that order reads (`related`: the related databases a filter, sort or group
 * reads through, which change with each edit of the rows too): as last
 * placed while only rows' values, that, or the view's query changed, worked
 * out again behind the press that changed them (useDeferredValue: in pieces,
 * dropped for a newer press); as they are now once rows came or went, the
 * view is another or its own order changed, so a row made, removed or
 * dragged shows in its place at once. What is worked out from the placing
 * reads only the placing, so a letter typed in a cell of a table of 10,000
 * rows doesn't place every row again before it shows.
 */
export function useDeferredPlacing<Related = undefined>(rows: readonly GraphRow[], view: GraphView, properties: readonly GraphProperty[], related?: Related): Placing<Related> {
  // The sprints a filter's "현재" stands for are read after the rows: the
  // rows are placed again at once as they come or are found on their way
  // (useRelativeSprintsVersion), none shown by sprints not known.
  const sprints = useRelativeSprintsVersion();
  // So are the names of the people it groups or orders them by (viewPeopleNames.ts).
  const names = usePeopleNamesRead(...useMemo(() => propertiesRead(view, properties, true), [view, properties]));
  const now = useMemo<Placing<Related>>(() => ({ rows, view, related, sprints, names }), [rows, view, related, sprints, names]);
  const placed = useDeferredValue(now);
  return useMemo(() => {
    if (placed === now || placed.sprints !== sprints || placed.names !== names) return now;
    const before = placed.view, config = before.config as { rowOrder?: unknown }, order = (view.config as { rowOrder?: unknown }).rowOrder;
    if (before.id !== view.id || before.dataSourceId !== view.dataSourceId || before.type !== view.type || !sameIds(config.rowOrder, order)) return now;
    if (placed.rows === rows || sameRowIds(placed.rows, rows)) return placed;
    return before === view ? now : { rows, view: before, related, sprints, names };
  }, [names, now, placed, related, rows, sprints, view]);
}

function sameIds(left: unknown, right: unknown) {
  if (left === right) return true;
  return Array.isArray(left) && Array.isArray(right) && left.length === right.length && left.every((id, index) => id === right[index]);
}

function sameRowIds(left: readonly GraphRow[], right: readonly GraphRow[]) {
  if (left.length !== right.length) return false;
  // Rows changed in place since, each keeping its ID (lib/rowsReplaced.ts):
  // those alone are read, not every row at each letter typed.
  let list = right;
  for (let step = 0; step < 32; step += 1) {
    const made = itemsReplacedFrom(list);
    if (!made || made.at.some((index) => made.from[index].id !== list[index].id)) break;
    list = made.from;
    if (list === left) return true;
  }
  for (let index = 0; index < left.length; index += 1) if (left[index].id !== right[index].id) return false;
  return true;
}

/**
 * The rows `placed` from `from`, each as it is in `rows` now: the same rows
 * in the same order, some changed in place since. A row the change moves
 * or lets in waits for its order to be worked out (useDeferredPlacing).
 */
export function rowsAsNow(placed: readonly GraphRow[], from: readonly GraphRow[], rows: readonly GraphRow[]): GraphRow[] {
  if (from === rows) return placed as GraphRow[];
  // Shown as given (showsRowsAsGiven): the rows themselves.
  if (placed === from) return rows as GraphRow[];
  const made = itemsReplacedFrom(rows);
  const at = made?.from === from ? made.at : rows.flatMap((row, index) => row === from[index] ? [] : [index]);
  const places = placesById(placed, rowId);
  const changed = new Map<number, GraphRow>();
  for (const index of at) {
    const place = places.get(rows[index].id);
    if (place !== undefined) changed.set(place, rows[index]);
  }
  return changed.size ? replaceItems(placed, changed) : placed as GraphRow[];
}

// What a view's query reads of it: its filters, sorts and search, not its
// name, its columns' widths or what it shows.
function queryKey(view: GraphView) {
  const config = view.config as Record<string, unknown>;
  return JSON.stringify([view.id, view.dataSourceId, view.type, config.sorts, config.filterGroup, config.filters, config.filterConjunction,
    config.quickFilters, config.search]);
}

const propertiesKeys = new WeakMap<readonly GraphProperty[], string>();

// What a query reads of the properties: each one's type and settings, not
// its name, nor the names it had that a rename keeps (formerNames) and the
// databases it led to (formerRelationDatabaseIds).
function propertiesKey(properties: readonly GraphProperty[]) {
  let key = propertiesKeys.get(properties);
  if (key === undefined) {
    key = JSON.stringify(properties.map((property) => {
      const { formerNames: _formerNames, formerRelationDatabaseIds: _formerRelations, ...config } = (property.config ?? {}) as Record<string, unknown>;
      return [property.id, property.dataSourceId, property.type, config];
    }));
    propertiesKeys.set(properties, key);
  }
  return key;
}

function showsRowsAsGiven(view: GraphView, properties: readonly GraphProperty[]) {
  const config = view.config as QueryViewConfig & { search?: unknown; sorts?: readonly unknown[]; rowOrder?: unknown };
  if (String(config.search ?? "").trim() || config.sorts?.length || Array.isArray(config.rowOrder)) return false;
  return !effectiveFilterGroup(config, new Map(properties.map((property) => [property.id, property as unknown as QueryProperty])));
}

// A view's rows as placed, kept for each list of rows with what placed them,
// when its query reads each row alone: its filters, sorts and search read no
// other row (a relation's, a rollup's, a formula's) and nothing that changes
// beside the rows (a verification's expiry; a date's "today" is part of what
// placed them). A list with rows changed in place has those rows placed again
// — where they were, or moved where its sorts put them, or in or out as its
// filters keep them.
// A view keeping its own order of rows (viewRowOrder.ts) keeps each row's
// place in it too: the rows changed in place keep their ids and when they
// were made, so their places stay, and placing them again reads theirs alone.
// Placed while a row was typed in that stands there for that alone (`typedIn`),
// it is worked out anew once the typing ended (rowTypedIn.ts).
type PlacedRows = { inputs: readonly unknown[]; placed: readonly GraphRow[]; order?: Places; typedIn?: GraphRow };
const placedRowsKept = new WeakMap<readonly GraphRow[], PlacedRows>();
const placedStill = ({ typedIn }: PlacedRows) => !typedIn || rowTypedOn() === typedIn;
const readByOthers = new Set(["relation", "rollup", "formula", "verification"]);
const rowId = (row: GraphRow) => row.id;

// Each row's place in the view's own order, for a view that keeps one.
function viewOrderPlaces(pages: readonly Page[], config: ViewConfig | undefined) {
  const own = config as Readonly<Record<string, unknown>> | undefined;
  return viewKeepsOwnRowOrder(own) ? placesById(rowsInViewOrder(pages, own), (page) => page.id) : undefined;
}

const rowOrderKeys = new WeakMap<readonly unknown[], string>();

// What a view's query reads of its own order of rows: the order itself.
function rowOrderKey(view: GraphView) {
  const order = (view.config as { rowOrder?: unknown }).rowOrder;
  if (!Array.isArray(order)) return "";
  let key = rowOrderKeys.get(order);
  if (key === undefined) {
    key = order.join("\n");
    rowOrderKeys.set(order, key);
  }
  return key;
}

// The properties a view's filters and sorts read, all of them for its search; with `groups`, those it groups by too.
function propertiesRead(view: GraphView, properties: readonly GraphProperty[], groups = false) {
  const config = view.config as { search?: unknown; sorts?: readonly { propertyId?: unknown }[]; subGroup?: { propertyId?: unknown } } & Record<string, unknown>;
  if (String(config.search ?? "").trim()) return properties;
  const read = new Set<unknown>([...(config.sorts ?? []).map((sort) => sort.propertyId), ...groups ? [config.groupBy, config.subGroup?.propertyId] : []]);
  const walk = (term: unknown) => {
    if (Array.isArray(term)) term.forEach(walk);
    else if (term && typeof term === "object") {
      const { propertyId, filters, groups } = term as { propertyId?: unknown; filters?: unknown; groups?: unknown };
      if (propertyId !== undefined) read.add(propertyId);
      walk(filters);
      walk(groups);
    }
  };
  walk([config.filterGroup, config.filters, config.quickFilters]);
  return properties.filter((property) => read.has(property.id));
}

const readsRowsAlone = (view: GraphView, properties: readonly GraphProperty[]) => !propertiesRead(view, properties).some((property) => readByOthers.has(property.type));

function placedAgain(
  rows: readonly GraphRow[],
  inputs: readonly unknown[],
  queryOf: () => ReturnType<typeof viewRowQuery>,
  pageOf: (row: GraphRow, index: number) => Page,
): GraphRow[] | undefined {
  const before = workedOutBefore(rows, placedRowsKept);
  if (!before || !placedStill(before.value) || before.value.inputs.length !== inputs.length || before.value.inputs.some((input, index) => input !== inputs[index])) return undefined;
  const query = queryOf();
  const { order } = before.value;
  const places = placesById(rows, rowId);
  // A row's place among the rows as the view orders them: its own order's
  // when it keeps one, else as the rows come.
  const keeps = (row: GraphRow) => query.keeps(pageOf(row, places.get(row.id) ?? -1));
  // The row typed in, once the filters no longer keep it, as it was when its typing began.
  const standing = (row: GraphRow) => {
    const typedOn = rowTypedOn(row.id);
    return typedOn && !keeps(row) && keeps(typedOn) ? typedOn : row;
  };
  const typedIndex = places.get(rowTypedOn()?.id ?? ""), typedNow = typedIndex === undefined ? undefined : rows[typedIndex];
  const entryOf = (row: GraphRow) => {
    const index = places.get(row.id) ?? -1;
    return query.entry(pageOf(standing(row), index), order?.get(row.id) ?? index);
  };
  let placed = before.value.placed;
  const shownAt = placesById(placed, rowId);
  const changed = new Set(before.at.map((index) => rows[index].id));
  // Where it stood, between rows that didn't change and still before and after it.
  const standsAt = (at: number, entry: ReturnType<typeof entryOf>) => (at === 0 || (!changed.has(placed[at - 1].id) && query.compare(entryOf(placed[at - 1]), entry) < 0))
    && (at === placed.length - 1 || (!changed.has(placed[at + 1].id) && query.compare(entry, entryOf(placed[at + 1])) < 0));
  const inPlace = new Map<number, GraphRow>();
  let moves = false;
  for (const index of before.at) {
    const row = rows[index];
    if (before.from[index].id !== row.id) return undefined;
    const at = shownAt.get(row.id), kept = keeps(standing(row));
    if (at === undefined && !kept) continue;
    if (at !== undefined && kept && standsAt(at, entryOf(row))) inPlace.set(at, row);
    else moves = true;
  }
  if (!moves) placed = replaceItems(placed, inPlace);
  else {
    // The rows that didn't change stay in order; each changed one kept goes
    // where it sorts among them, the list kept as spliced (lib/rowsReplaced.ts).
    const shown = [...changed].flatMap((id) => shownAt.get(id) ?? []);
    const coming = new Map(before.at.flatMap((index) => keeps(standing(rows[index])) ? [[rows[index], entryOf(rows[index])] as const] : []));
    placed = moveItems(placed, shown, [...coming.keys()], (row, other) => query.compare(coming.get(row) ?? entryOf(row), coming.get(other) ?? entryOf(other)) < 0);
  }
  placedRowsKept.set(rows, { inputs, placed, order, typedIn: typedNow && standing(typedNow) !== typedNow ? rowTypedOn() : undefined });
  return placed as GraphRow[];
}

// Each row's page as the view's filters and sorts read it, kept while the
// row, its title property and its place stay: a graph read again keeps its
// unchanged rows (lib/keptGraph.ts), and so their pages.
const presentedRows = new WeakMap<GraphRow, { titleProperty?: GraphProperty; workspaceId: string; position: number; page: Page }>();

function presentedRow(row: GraphRow, titleProperty: GraphProperty | undefined, workspaceId: string, position: number) {
  const kept = presentedRows.get(row);
  if (kept && kept.titleProperty === titleProperty && kept.workspaceId === workspaceId && kept.position === position) return kept.page;
  const page = galleryPresentationPage({ row, titleProperty, workspaceId, position });
  presentedRows.set(row, { titleProperty, workspaceId, position, page });
  return page;
}
