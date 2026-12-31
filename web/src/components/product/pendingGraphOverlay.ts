import { compareGraphOrder, type ContentGraph, type GraphBlock, type GraphOperation } from "@/contentGraph";
import { editorDescendantIds, removeEditorBlocks } from "@/components/editor/editorGraphModel";
import { rowAsShown } from "@/lib/rowPlaceKept";
import { withSourceWrite } from "@/lib/sourceWordsOver";
import { valuesAsShown } from "@/lib/valueSteps";
import { noteRowDrawnHere, noteRowGoneHere } from "@/lib/rowsGoneHere";
import { propertyGivingAsHeld } from "@/lib/propertyAccess";
import { propertyAsShown } from "@/lib/propertyBase";
import { withDeletedDatabaseSourcesMarked } from "@/lib/deletedDatabaseSources";
import { withoutDeletedProperties } from "@/lib/databaseDeletedProperties";
import { createPlacedBlocks, placeAt } from "./pendingBlocksPlaced";

function upsert<Item extends { id: string }>(items: readonly Item[], item: Item): Item[] {
  const index = items.findIndex((candidate) => candidate.id === item.id);
  return index < 0 ? [...items, item] : items.map((candidate, at) => at === index ? item : candidate);
}

// A row made here that waits for the server stands among its database's rows
// where its place puts it, as the server reads it back (2026-11-09: a
// sidebar section's new row showed last until it was sent, then first).
// A change of a row it has writes the values it names over the row's, the
// others kept, as the server writes them (writeDatabaseRowRecord): a title
// renamed, or a template chosen for the row (rowTemplateChosenHere.ts), sends
// the row with those alone, and the row showed without its other values
// while the change waited.
function upsertRow(rows: ContentGraph["rows"], written: ContentGraph["rows"][number]): ContentGraph["rows"] {
  const row = rowAsShown({ ...written, values: valuesAsShown(written.values) });
  if (rows.some(({ id }) => id === row.id)) {
    return rows.map((held) => held.id === row.id ? { ...held, ...row, values: { ...held.values, ...row.values } } : held);
  }
  const at = rows.findIndex((other) => other.dataSourceId === row.dataSourceId && other.position > row.position);
  return at < 0 ? [...rows, row] : [...rows.slice(0, at), row, ...rows.slice(at)];
}

function without<Item extends { id: string }>(items: readonly Item[], id: string): Item[] {
  return items.filter((item) => item.id !== id);
}

// A block put among its siblings here gives them new places in their order,
// as the editor does (placeAt): the places the server gave them ("p" and ten
// digits) don't sort with one made here (2026-11-13: a line an undo put back
// after the line above it showed first on the page opened from its copy).
function childrenOf(graph: ContentGraph, parentId: string | null) {
  return graph.blocks.filter((block) => (block.parentId ?? null) === parentId).sort(compareGraphOrder);
}

/**
 * The graph with a block among its parent's blocks right after `afterId`, or
 * first with none, as the server puts a block made or moved so. One whose
 * block to follow isn't there (the server refuses that change) stays where
 * it stands, or goes last.
 */
function placeBlock(graph: ContentGraph, block: GraphBlock, afterId: string | null): ContentGraph {
  const siblings = childrenOf(graph, block.parentId ?? null);
  const here = siblings.findIndex(({ id }) => id === block.id);
  if (here >= 0) siblings.splice(here, 1);
  const anchor = afterId === null ? -1 : siblings.findIndex(({ id }) => id === afterId);
  siblings.splice(afterId === null ? 0 : anchor >= 0 ? anchor + 1 : here >= 0 ? here : siblings.length, 0, block);
  const places = new Map(siblings.map(({ id }, index) => [id, placeAt(index, id)]));
  const placed = { ...block, position: places.get(block.id)! };
  let found = false;
  const blocks = graph.blocks.map((candidate) => {
    if (candidate.id === block.id) {
      found = true;
      return placed;
    }
    const position = places.get(candidate.id);
    return position ? { ...candidate, position } : candidate;
  });
  if (!found) blocks.push(placed);
  return { ...graph, blocks };
}

/** A block that stands here moved under a parent, never under itself. */
function moveBlock(graph: ContentGraph, block: GraphBlock, parentId: string | null, afterId: string | null) {
  if (parentId !== (block.parentId ?? null) && parentId !== null && editorDescendantIds(graph, [block.id]).has(parentId)) return graph;
  return placeBlock(graph, { ...block, parentId, afterId }, afterId);
}

/** What placing blocks by their positions alone needs across the overlay. */
type Placing = {
  /** Blocks made here placed by their positions alone, as given; `among` those a stored place puts among the blocks read. */
  byPosition: { id: string; parentId: string | null; position: string; among: boolean }[];
  /** The block a parent's made in their writer's order follow, where they count from its start. */
  from: Map<string | null, string>;
  /** The places the graph was read with, and those the server keeps for blocks of the changes before. */
  read: () => Map<string, string>;
};

const STORED_PLACE = /^p\d{10}/;
const placedFirst = (position: string) => /^a[+-]?\d+$/.test(position) && Number(position.slice(1)) <= 0;
// The number halfway along, which a parent's first block takes.
const HALFWAY = 5_000_000_000;
/** Which numbers a stored place is of: 0 those counted from 0, 1 those around the one halfway along, 2 those near the end. */
const numberingOf = (place: string) => Math.floor((Number(place.slice(1, 11)) + HALFWAY / 2) / HALFWAY);

/** The last of the places up to one, that one included; of two alike, the later made. */
function lastUpTo<Place extends { position: string }>(places: readonly Place[], position: string): Place | undefined {
  let found: Place | undefined;
  for (const place of places) {
    if (place.position <= position && (!found || place.position >= found.position)) found = place;
  }
  return found;
}

/**
 * The block a new block written with only a position follows, null to go
 * first, noted for those after it, as the server finds it
 * (content_graph_position_place.go). "a0" goes first, after those so placed
 * before it whose position sorts before its or is the same; none goes last.
 * Blocks given the same position stand in the order made. A place as the
 * server gives them ("p" and ten digits) that no block has sorts among the
 * blocks read, and a number counted from 0, where theirs go from halfway
 * along, is that many blocks from the start. Any other is its writer's own
 * order: after the last block so placed before it whose position sorts before
 * its or is the same, else after the blocks there before them.
 */
function placeByPosition(siblings: readonly string[], block: GraphBlock, placing: Placing): string | null {
  const { id, position } = block, parentId = block.parentId ?? null;
  if (position === "") return siblings.at(-1) ?? null;
  const here = new Set(siblings), first = placedFirst(position);
  const goes = (after: string | null | undefined, among = false) => {
    placing.byPosition.push({ id, parentId, position, among });
    if (among) placing.read().set(id, position);
    return after ?? null;
  };
  const made = placing.byPosition.filter((place) => place.parentId === parentId && here.has(place.id));
  const group = made.filter((place) => !place.among && placedFirst(place.position) === first);
  const before = lastUpTo(group, position);
  if (before || first) return goes(before?.id);
  const grouped = new Set(group.map((place) => place.id));
  const standing = siblings.filter((other) => !grouped.has(other));
  const read = STORED_PLACE.test(position) ? placing.read() : null;
  const places = read ? standing.flatMap((other) => {
    const place = read.get(other);
    return place && STORED_PLACE.test(place) ? [{ id: other, position: place }] : [];
  }) : [];
  const known = placing.from.get(parentId), from = known && here.has(known) ? known : undefined;
  if (places.length && !from) {
    const numbering = numberingOf(position), theirs = numberingOf(lastUpTo(places, "p:")!.position);
    // That many blocks from the start: those made after it whose positions sort before its follow the same block.
    const counted = (after: string | undefined) => {
      if (after) placing.from.set(parentId, after);
      return goes(after);
    };
    if (numbering === theirs) {
      const own = lastUpTo(made.filter((place) => place.among), position), at = lastUpTo(places, position);
      if (at?.position !== position || own?.position === position) {
        return goes(own && (!at || own.position >= at.position) ? own.id : at?.id, true);
      }
      if (own) return goes(own.id);
      if (numbering === 0) {
        // The server numbers theirs from halfway along from here on.
        for (const place of places) read!.set(place.id, `p${Number(place.position.slice(1, 11)) + HALFWAY}${place.position.slice(11)}`);
        return counted(standing[standing.indexOf(at.id) - 1]);
      }
    } else if (numbering === 0) {
      const count = Number(position.slice(1, 11)) + (position.length > 11 ? 1 : 0);
      return counted(count > 0 ? standing[Math.min(count, standing.length) - 1] : undefined);
    }
  }
  return goes(from ?? standing.at(-1));
}

/**
 * A block written here: a new one goes after the block it names, or by its
 * position, as the server puts it. One that stands here changes where it
 * stands — the block a write names is the one it was made after, which the
 * copy holding it already shows (an existing block's write names none,
 * nativeEditorGraphAdapter's withoutStaleAnchors) — unless the write puts
 * it under another parent, which moves it there as the server does.
 */
function overlayBlock(graph: ContentGraph, { madeWith: _said, ...block }: GraphBlock, placing: Placing): ContentGraph {
  // What a source it lets go of was made with is said to the server alone.
  void _said;
  const parentId = block.parentId ?? null;
  const stored = graph.blocks.find(({ id }) => id === block.id);
  if (stored) {
    const written = { ...block, parentId: stored.parentId, position: stored.position };
    const blocks = upsert(graph.blocks, written);
    if ((stored.parentId ?? null) === parentId) return { ...graph, blocks };
    return moveBlock({ ...graph, blocks }, written, parentId, block.afterId);
  }
  if (block.afterId !== null) return placeBlock(graph, block, block.afterId);
  return placeBlock(graph, block, placeByPosition(childrenOf(graph, parentId).map(({ id }) => id), block, placing));
}

function overlayOne(graph: ContentGraph, operation: GraphOperation, placing: Placing): ContentGraph {
  switch (operation.kind) {
    case "upsertBlock":
      return overlayBlock(graph, operation.block, placing);
    case "moveBlock": {
      const { afterId, blockId, parentId } = operation.move;
      const block = graph.blocks.find(({ id }) => id === blockId);
      return block ? moveBlock(graph, block, parentId, afterId) : graph;
    }
    case "deleteBlock":
      return removeEditorBlocks(graph, [operation.deletion.blockId]).graph;
    case "upsertDataSource": {
      // A write names only the fields it changes, its words over those read
      // (sourceWordsOver.ts); a new database written without a name has none.
      const stored = graph.dataSources.find((source) => source.id === operation.dataSource.id)
        ?? { id: operation.dataSource.id, title: "" };
      return { ...graph, dataSources: upsert(graph.dataSources, withSourceWrite(stored, operation.dataSource)) };
    }
    case "deleteDataSource": {
      const { id } = operation.dataSourceDeletion;
      return {
        ...graph,
        dataSources: without(graph.dataSources, id),
        properties: graph.properties.filter((property) => property.dataSourceId !== id),
        rows: graph.rows.filter((row) => row.dataSourceId !== id),
        views: graph.views.filter((view) => view.dataSourceId !== id),
      };
    }
    case "upsertView":
      return { ...graph, views: upsert(graph.views, operation.view) };
    case "updateView":
      return { ...graph, views: upsert(graph.views, operation.viewUpdate.view) };
    case "deleteView":
      return { ...graph, views: without(graph.views, operation.viewDeletion.id) };
    case "upsertProperty":
      return { ...graph, properties: upsert(graph.properties, propertyGivingAsHeld(
        graph.properties.find(({ id }) => id === operation.property.id), propertyAsShown(operation.property))) };
    case "deleteProperty":
      // With the other of a Verification's pair, which its deletion takes along.
      return { ...graph, properties: withoutDeletedProperties(graph.properties, [operation.propertyDeletion.id]) };
    case "upsertRow":
      noteRowDrawnHere(operation.row.id);
      return { ...graph, rows: upsertRow(graph.rows, operation.row) };
    case "deleteRow":
      noteRowGoneHere(operation.rowDeletion.id);
      return { ...graph, rows: without(graph.rows, operation.rowDeletion.id) };
    default:
      // Task dependencies are not part of the page's graph.
      return graph;
  }
}

/**
 * The page's graph with the rows the outbox's kept changes make that it
 * doesn't show (a sidebar section's "+" while the server is out of reach,
 * 2026-11-09), each as the changes kept since its last kept deletion write
 * it; rows shown stay as the page has them. A row a later kept change deletes
 * stays gone, as the server will have it once they are sent: Escape in a new
 * row's empty title, or a row deleted, while the server was away took the row
 * off the screen and the next kept change drew it back from its making kept
 * before (2026-11-25: back 16 ms after the press, until the page was read
 * again). The views those changes write that place such a row go with it,
 * so it stands where it will once sent: left out, a view keeping its own
 * order showed it after the rows it had placed, last, and first once the
 * server was reached. Rows an earlier call made (`madeBefore`:
 * another tab's kept rows, shown here before they are sent) are made again
 * from the changes kept now, so a title written there after the row was made
 * shows too, and one a later kept change deletes goes (2026-12-09: another
 * tab's new row showed here without the title written in it). The same graph
 * when there is nothing to add.
 */
export function withRowsKeptMade(graph: ContentGraph, operations: readonly GraphOperation[], madeBefore: ReadonlySet<string> = new Set()): ContentGraph {
  const shown = new Set(graph.rows.flatMap(({ id }) => madeBefore.has(id) ? [] : [id]));
  const lastDeleted = new Map<string, number>();
  operations.forEach((operation, at) => { if (operation.kind === "deleteRow") lastDeleted.set(operation.rowDeletion.id, at); });
  const made = new Set(operations.flatMap((operation, at) => operation.kind === "upsertRow" && !shown.has(operation.row.id)
    && at > (lastDeleted.get(operation.row.id) ?? -1) ? [operation.row.id] : []));
  const gone = graph.rows.filter(({ id }) => madeBefore.has(id) && lastDeleted.has(id) && !made.has(id));
  if (gone.length) graph = { ...graph, rows: graph.rows.filter((row) => !gone.includes(row)) };
  if (!made.size) return graph;
  const placing = (operation: GraphOperation) => operation.kind === "upsertView" && Array.isArray(operation.view.config.rowOrder)
    && operation.view.config.rowOrder.some((id) => made.has(String(id)));
  return overlayPendingGraphOperations(graph, operations.filter((operation, at) => placing(operation)
    || (operation.kind === "upsertRow" && made.has(operation.row.id) && at > (lastDeleted.get(operation.row.id) ?? -1))));
}

/**
 * A page's cached graph with the structure changes made here that the outbox
 * keeps for the server, in the order made, so a page opened without the
 * server shows what was written in it, each block where the server puts it.
 * Given change by change (each the operations of one write), a block given a
 * position alone is placed among its own change's as the server places it,
 * one change after another (content_graph_position_place.go): one change's
 * blocks stand after an earlier change's. Spread into one, a later change's
 * "a3" stood before an earlier change's "a5" until the page was read again.
 * A plain list of operations is one change.
 */
export function overlayPendingGraphOperations(
  graph: ContentGraph,
  changes: readonly GraphOperation[] | readonly (readonly GraphOperation[])[],
): ContentGraph {
  let read: Map<string, string> | undefined;
  const places = () => read ??= new Map(graph.blocks.map(({ id, position }) => [id, position]));
  const each = (Array.isArray(changes[0]) ? changes : [changes]) as readonly (readonly GraphOperation[])[];
  // New blocks, and blocks written where they stand, are laid on in place (pendingBlocksPlaced.ts); any other change on the graph so far.
  const placed = createPlacedBlocks();
  let overlaid = graph;
  for (const operations of each) {
    const placing: Placing = { byPosition: [], from: new Map(), read: places };
    for (const operation of operations) {
      if (operation.kind === "upsertBlock") {
        const { block } = operation, parentId = block.parentId ?? null;
        const stored = placed.stored(overlaid, block.id);
        if (!stored) {
          const afterId = block.afterId ?? placeByPosition(placed.siblingIds(overlaid, parentId), block, placing);
          placed.placeNew(overlaid, block, afterId);
          continue;
        }
        if ((stored.parentId ?? null) === parentId) {
          placed.write(overlaid, { ...block, parentId: stored.parentId, position: stored.position });
          continue;
        }
      }
      overlaid = overlayOne(placed.settled(overlaid), operation, placing);
    }
  }
  // A database a kept change deletes reads in the trash, as the server will read it (deletedDatabaseSources.ts).
  return withDeletedDatabaseSourcesMarked(graph, placed.settled(overlaid));
}
