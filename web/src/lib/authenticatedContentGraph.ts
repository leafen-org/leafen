import { api, throwInvalidContentGraphContinuation } from "@/api";
import { request } from "@/apiTransport";
import {
  compareGraphOrder,
  graphWireBounds,
  materializeContentGraph,
  type ContentGraph,
  type GraphBlock,
  type GraphReadResponse,
  type GraphRow,
} from "@/contentGraph";
import { collectContentGraphPages } from "@/lib/contentGraphCollection";
import { noteChangesRead } from "@/lib/changesReadPace";
import { noteHeldDatabases } from "@/lib/heldDatabases";
import { notePageSplits } from "@/lib/pageSplits";
import { rememberDataSourceUntitledRowNames } from "@/lib/untitledRowNames";
import { moveItems, placesById, replaceItems } from "@/lib/rowsReplaced";
import { computedLeftOtherwise } from "@/lib/computedLeftEmpty";
import { graphBlocksSplicedIn, graphBlocksUnplaced } from "@/lib/graphBlocksSplicedIn";
import { noteWordsRead } from "@/lib/pageWordsWithBlocks";
import type { Session } from "@/types";

/** A read graph, its databases' untitled rows' names remembered (pageDisplayTitle). */
function readGraph(items: Parameters<typeof materializeContentGraph>[0]) {
  const graph = materializeContentGraph(items);
  rememberDataSourceUntitledRowNames(graph.dataSources);
  return graph;
}

/**
 * Reads a page's whole graph a window at a time. `onSnapshot` sees the graph
 * as read so far after each window; null when only the whole one is wanted,
 * which is then made once (2026-11-11: a page of 100,000 rows made its graph
 * anew after each of its thousand windows, though nothing looked at it).
 */
export function collectAuthenticatedContentGraph(
  session: Session,
  pageId: string,
  onSnapshot: ((graph: ContentGraph) => void) | null,
  shouldContinue = () => true,
) {
  return collectGraph(session, pageId, onSnapshot, shouldContinue, true);
}

/**
 * A page's whole graph as its body opens, with its words as they stood when
 * its first window was read (content_graph_words.go): drawn with its blocks,
 * the page's text and blocks are of one moment.
 */
export function collectOpenedPageGraph(session: Session, pageId: string, shouldContinue = () => true, underMove = true) {
  noteWordsRead(pageId);
  return collectGraph(session, pageId, null, shouldContinue, true, null, false, true, underMove);
}

/**
 * A page's graph without its databases' rows: its blocks and its databases'
 * sources, views and properties, which a few windows hold whatever the rows
 * (2026-11-11: a row's page read its database of 100,000 rows, a thousand
 * windows, for its source's name).
 */
export function collectContentGraphStructure(session: Session, pageId: string, shouldContinue = () => true) {
  return collectGraph(session, pageId, null, shouldContinue, false);
}

/**
 * A page's graph with no more of its rows than up to one database's first at
 * the top level, in the database's own order: its blocks and databases, for
 * one that needs where that row stands and none after it (a sidebar
 * shortcut's "새 페이지"; read whole, a page of 5,000 rows took its 51
 * windows, some 7 seconds on a NAS-class server). Rows come database by
 * database, so a page of several still reads those of the ones before it.
 */
export async function collectContentGraphToFirstRow(session: Session, pageId: string, dataSourceId: string, shouldContinue = () => true) {
  const result = await collectContentGraphPages({
    readPage: async (cursor) => {
      const window = await api.contentGraph(session, pageId, cursor);
      const reached = window.items.some((item) => {
        if (item.kind !== "row") return false;
        const row = item.value as GraphRow;
        return row.dataSourceId > dataSourceId || row.dataSourceId === dataSourceId && !row.subitemParentId;
      });
      return reached ? { ...window, hasMore: false } : window;
    },
    onInvalidContinuation: throwInvalidContentGraphContinuation,
    shouldContinue,
  });
  return result ? { graph: readGraph(result.items), canEdit: result.canEdit } : null;
}

/**
 * A page's graph without its databases' rows, its text blocks holding their
 * words: the page drawn read only without opening its collaborative
 * document, as the layout builder's "콘텐츠" shows it.
 */
export function collectContentGraphWithText(session: Session, pageId: string, shouldContinue = () => true) {
  return collectGraph(session, pageId, null, shouldContinue, false, null, true);
}

/** A page's databases' containers, sources, views and properties. */
type ContentGraphDatabases = Pick<ContentGraph, "databaseContainers" | "dataSources" | "views" | "properties">;

/**
 * The rows a page's changes after a position changed, those it no longer
 * shows, and its databases and its blocks as they are now when the changes
 * changed them.
 */
/** `blocks` are all the page's blocks, or with `someBlocks` those its changes named alone, the others named gone in `goneBlocks`. */
export type ContentGraphRowChanges = {
  rows: GraphRow[]; gone: string[]; databases?: ContentGraphDatabases; blocks?: GraphBlock[]; someBlocks?: true; goneBlocks?: string[];
};

/**
 * What a page's changes after `since` changed: its rows those changes alone
 * changed, its databases' sources, views and properties whole when they
 * changed those, and its blocks whole when they changed those, when they say
 * so; or else its whole graph (2026-11-11: a page of 100,000 rows read its
 * thousand windows again, 15–46 seconds, for one value another person typed,
 * and again for a sort they set; 2026-11-25: one paragraph added there, some
 * 7 seconds on a NAS-class server for a page of 5,000 rows).
 */
export async function collectContentGraphChanges(session: Session, pageId: string, since: number, shouldContinue = () => true) {
  const read = await collectChanges(session, pageId, api.contentGraph(session, pageId, null, { since }), shouldContinue);
  // How many rows it brought sets when the next read goes (lib/changesReadPace.ts).
  if (read) noteChangesRead(pageId, read.changes ? read.changes.rows.length + read.changes.gone.length : read.graph.rows.length, read.snapshotRevision - since);
  return read;
}

/** Another page a page shows rows of, and the position of its changes the page shows. */
export type ExternalSince = { pageId: string; since: number };

/**
 * What the changes of other pages a page shows rows of — its linked
 * databases' sources, its relations' targets — changed after the positions
 * given: the rows of theirs it shows those changes alone changed, and its
 * databases whole when they changed those, when they say so; or else its
 * whole graph (2026-11-25: one value typed in a source of 5,000 rows had the
 * page linking it read its 51 windows again, some 8 seconds on a NAS-class
 * server, before it drew the value).
 */
export function collectExternalGraphChanges(
  session: Session,
  pageId: string,
  external: readonly ExternalSince[],
  shouldContinue = () => true,
) {
  const query = new URLSearchParams({
    limit: String(graphWireBounds.readItems),
    external: external.map(({ pageId: page, since }) => `${page}.${since}`).join(","),
  });
  const first = request<GraphReadResponse>(`/pages/${encodeURIComponent(pageId)}/content-graph?${query}`, {}, session);
  return collectChanges(session, pageId, first, shouldContinue);
}

async function collectChanges(
  session: Session,
  pageId: string,
  reading: Promise<GraphReadResponse>,
  shouldContinue: () => boolean,
) {
  const first = await reading;
  if (!shouldContinue()) return null;
  notePageSplits(session, pageId, first);
  noteHeldDatabases(session, pageId, first);
  if (first.changedSince === undefined) {
    const whole = await collectGraph(session, pageId, null, shouldContinue, true, first);
    return whole ? { ...whole, changes: null } : null;
  }
  const rows = first.items.flatMap((item) => item.kind === "row" ? [item.value as GraphRow] : []);
  const parts = first.changedDatabases || first.changedBlocks ? readGraph(first.items.filter(({ kind }) => kind !== "row")) : null;
  let databases: ContentGraphDatabases | undefined;
  if (parts && first.changedDatabases) {
    const { databaseContainers, dataSources, views, properties } = parts;
    databases = { databaseContainers, dataSources, views, properties };
  }
  const blocks = parts && first.changedBlocks ? parts.blocks : undefined;
  const some = blocks && first.changedBlocksOnly ? { someBlocks: true as const, goneBlocks: first.goneBlocks ?? [] } : {};
  return {
    graph: null,
    changes: { rows, gone: first.goneRows ?? [], ...(databases ? { databases } : {}), ...(blocks ? { blocks, ...some } : {}) } satisfies ContentGraphRowChanges,
    snapshotRevision: first.snapshotRevision,
    canEdit: first.canEdit === true,
    canSuggest: first.canSuggest === true,
    busy: first.busy,
  };
}

/**
 * Whether the page is read whole rather than take its changes alone
 * (withChangedRows): they show it databases it doesn't hold the rows of, or
 * no longer show some it does — a whole read brings their rows (a linked
 * view moved to another database, a relation pointed elsewhere) — or leave
 * a formula empty for its reader that the rows shown have a value of, or the
 * other way about (computedLeftOtherwise) —, or a
 * block they name goes after a block the page doesn't hold
 * (graphBlocksUnplaced).
 */
export function changesReadWhole(graph: ContentGraph, { databases, blocks, someBlocks, goneBlocks }: ContentGraphRowChanges) {
  if (blocks && someBlocks && graphBlocksUnplaced(graph.blocks, blocks, goneBlocks ?? [])) return true;
  if (!databases) return false;
  const shown = new Set(graph.dataSources.map(({ id }) => id));
  return computedLeftOtherwise(graph, databases.properties) || databases.dataSources.length !== shown.size || databases.dataSources.some(({ id }) => !shown.has(id));
}

/**
 * `graph` with its rows changed as read, in the order a whole read gives
 * them: rows changed where they stand are replaced in place, and rows gone,
 * moved or new are taken out and put in at their places (lib/rowsReplaced.ts),
 * so only they are worked out again. Its databases and its blocks read with
 * them replace its own, each item kept that reads the same.
 */
export function withChangedRows(shown: ContentGraph, { rows, gone, databases, blocks, someBlocks, goneBlocks }: ContentGraphRowChanges): ContentGraph {
  const keptBlocks = !blocks ? shown.blocks : someBlocks ? graphBlocksSplicedIn(shown.blocks, blocks, goneBlocks ?? []) : keptWhereSame(shown.blocks, blocks);
  const withBlocks = keptBlocks === shown.blocks ? shown : { ...shown, blocks: keptBlocks };
  const graph = databases ? {
    ...withBlocks,
    databaseContainers: keptWhereSame(shown.databaseContainers, databases.databaseContainers),
    dataSources: keptWhereSame(shown.dataSources, databases.dataSources),
    views: keptWhereSame(shown.views, databases.views),
    properties: keptWhereSame(shown.properties, databases.properties),
  } : withBlocks;
  if (rows.length === 0 && gone.length === 0) return graph;
  const inPlace = gone.length === 0 ? rowsChangedInPlace(graph.rows, rows) : null;
  if (inPlace) return { ...graph, rows: replaceItems(graph.rows, inPlace) };
  return { ...graph, rows: rowsSplicedIn(graph.rows, rows, gone) ?? rowsSorted(graph.rows, rows, gone) };
}

/**
 * The rows shown less those gone and those read, with those read put in at
 * their places among the rest, kept as spliced from the rows shown
 * (lib/rowsReplaced.ts): what is worked out from the rows is worked out
 * again for those alone, as for a row made here. A row both read and gone
 * stays, as read. Made whole again, every row's page, place and lines were
 * worked out anew for each change heard while a CSV of 20,000 rows was
 * merged into a database of 50,000: a long task of some 170 ms about every
 * quarter second, the tab answering a press late throughout (2026-12-05).
 * None when a row put in doesn't stand in a whole read's order between the
 * rows beside it, as among rows shown out of that order.
 */
function rowsSplicedIn(shown: readonly GraphRow[], read: readonly GraphRow[], gone: readonly string[]): GraphRow[] | null {
  const byId = (row: GraphRow) => row.id;
  const places = placesById(shown, byId);
  const coming = new Map(read.map((row) => [row.id, row]));
  const removed = new Set<number>();
  for (const id of [...gone, ...coming.keys()]) {
    const place = places.get(id);
    if (place !== undefined) removed.add(place);
  }
  const next = moveItems(shown, [...removed], [...coming.values()], (row, other) => compareGraphOrder(row, other) < 0);
  const placed = placesById(next, byId);
  for (const id of coming.keys()) {
    const place = placed.get(id);
    if (place === undefined || (place > 0 && compareGraphOrder(next[place - 1], next[place]) >= 0)
      || (place + 1 < next.length && compareGraphOrder(next[place], next[place + 1]) >= 0)) return null;
  }
  return next;
}

/** The rows shown with those read in, less those gone, sorted as a whole read gives them. */
function rowsSorted(shown: readonly GraphRow[], rows: readonly GraphRow[], gone: readonly string[]): GraphRow[] {
  const fresh = new Map(rows.map((row) => [row.id, row]));
  const left = new Set(gone);
  let reorder = false;
  const next: GraphRow[] = [];
  for (const row of shown) {
    if (left.has(row.id)) continue;
    const read = fresh.get(row.id);
    if (!read) {
      next.push(row);
      continue;
    }
    fresh.delete(row.id);
    if (read.position !== row.position) reorder = true;
    next.push(read);
  }
  if (fresh.size > 0) {
    reorder = true;
    next.push(...fresh.values());
  }
  if (reorder) next.sort(compareGraphOrder);
  return next;
}

/**
 * A page's whole graph as read, each of its items the one `shown` has where
 * it reads the same, `shown` itself when all do: a page read again whole —
 * as its connection comes back, or after the server changed it on its own —
 * redraws only what changed. Taken as read, a page of 10,000 paragraphs
 * with a few lines typed in it made its blocks' views and text again as its
 * connection came back, a task of 1.5 s at CPU x2.
 */
export function withSameItemsKept(shown: ContentGraph, read: ContentGraph): ContentGraph {
  const kept: ContentGraph = {
    blocks: keptWhereSame(shown.blocks, read.blocks, sameContentKept),
    databaseContainers: keptWhereSame(shown.databaseContainers, read.databaseContainers),
    dataSources: keptWhereSame(shown.dataSources, read.dataSources),
    views: keptWhereSame(shown.views, read.views),
    properties: keptWhereSame(shown.properties, read.properties),
    rows: keptWhereSame(shown.rows, read.rows),
  };
  return (Object.keys(kept) as (keyof ContentGraph)[]).every((key) => kept[key] === shown[key]) ? shown : { ...read, ...kept };
}

/**
 * A block read again that changed only where it stands — its place among
 * its neighbours, which a line put in before it moves — keeps the content
 * it is drawn from, so its view and its text's node aren't made again: every
 * block after a few lines typed in a long page did, as the page was read
 * again whole.
 */
function sameContentKept(kept: GraphBlock, read: GraphBlock): GraphBlock {
  return read.content !== kept.content && JSON.stringify(read.content) === JSON.stringify(kept.content) ? { ...read, content: kept.content } : read;
}

/**
 * `read`, each item the one `shown` has where it reads the same, so what is
 * worked out from it isn't again; `shown` itself when all are. One that
 * changed is what `changed` makes of it beside the one shown.
 */
function keptWhereSame<T extends { id: string }>(shown: T[], read: T[], changed?: (kept: T, read: T) => T): T[] {
  const before = new Map(shown.map((item) => [item.id, item]));
  let same = shown.length === read.length;
  const next = read.map((item, index) => {
    const kept = before.get(item.id);
    if (!kept || JSON.stringify(kept) !== JSON.stringify(item)) {
      same = false;
      return kept && changed ? changed(kept, item) : item;
    }
    same = same && shown[index] === kept;
    return kept;
  });
  return same ? shown : next;
}

/** The rows read by their places in `shown`, when each stands where it stood. */
function rowsChangedInPlace(shown: readonly GraphRow[], read: readonly GraphRow[]) {
  const places = placesById(shown, (row) => row.id);
  const replaced = new Map<number, GraphRow>();
  for (const row of read) {
    const place = places.get(row.id);
    if (place === undefined || compareGraphOrder(shown[place], row) !== 0) return null;
    replaced.set(place, row);
  }
  return replaced;
}

async function collectGraph(
  session: Session,
  pageId: string,
  onSnapshot: ((graph: ContentGraph) => void) | null,
  shouldContinue: () => boolean,
  rows: boolean,
  // A first window already read.
  first: GraphReadResponse | null = null,
  text = false,
  // The page's words with its first window.
  withWords = false,
  // As it stands while its blocks are on their way elsewhere, its bar saying so.
  underMove = false,
) {
  let given = first;
  let words: string | undefined;
  const result = await collectContentGraphPages({
    readPage: async (cursor) => {
      if (cursor === null && given) {
        const window = given;
        given = null;
        return window;
      }
      const window = await api.contentGraph(session, pageId, cursor, {
        ...(rows ? {} : { rows: false as const }), ...(text ? { text: true as const } : {}),
        ...(withWords && cursor === null ? { words: true as const } : {}), ...(underMove ? { underMove: true as const } : {}),
      });
      if (cursor === null) {
        words = window.words;
        notePageSplits(session, pageId, window);
        noteHeldDatabases(session, pageId, window);
      }
      return window;
    },
    onSnapshot: onSnapshot ? (items) => onSnapshot(readGraph(items)) : undefined,
    onInvalidContinuation: throwInvalidContentGraphContinuation,
    shouldContinue,
  });
  return result ? {
    graph: readGraph(result.items),
    snapshotRevision: result.snapshotRevision,
    canEdit: result.canEdit,
    canSuggest: result.canSuggest,
    busy: result.busy,
    ...(words ? { words } : {}),
  } : null;
}
