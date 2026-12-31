import type { GraphBlock } from "@/contentGraph";
import { bulletGlyph } from "@/lib/blockMarkerFormats";
import { editorBlockLookups } from "./editorBlockIndex";

/** A graph's blocks by id and by parent, in order, with each one's place among its siblings. */
export type NativeTiptapGraphIndex = {
  blocks: readonly GraphBlock[];
  byId: ReadonlyMap<string, GraphBlock>;
  children: ReadonlyMap<string | null, readonly GraphBlock[]>;
  place: ReadonlyMap<string, number>;
};

/** One disposable lookup per native graph revision, shared by all node views. */
export function nativeTiptapGraphIndex(blocks: readonly GraphBlock[]): NativeTiptapGraphIndex {
  // The lookups the rest of the editor reads the same blocks through (editorBlockIndex.ts), not a second set of them.
  return { blocks, ...editorBlockLookups(blocks) };
}

/** Whether a block changed only in its place among its siblings. */
export function sameBesidePlace(next: GraphBlock, last: GraphBlock) {
  return next.id === last.id && next.parentId === last.parentId && next.type === last.type && next.content === last.content
    && next.baseContent === last.baseContent && next.restorePageConversion === last.restorePageConversion
    && !next.pageToCome === !last.pageToCome;
}

// Blocks a node view draws from the whole page: a synced block and its
// copies (where the original is), a tab block (its tabs and their blocks),
// a table of contents (the page's headings).
const READS_WHOLE_GRAPH = new Set(["synced_block", "tab", "table_of_contents"]);
// Blocks whose children each draw from all of them: a column list's columns
// (their widths), a tab block's tabs (which one is open). A table's rows
// draw from where the others stand and their merged cells (readBeside).
const SIBLINGS_READ = new Set(["column_list", "tab"]);

/** Whether a block's own view draws from the whole page's blocks (readBeside). */
export function readsWholeGraph(block: GraphBlock) {
  return Boolean(READS_WHOLE_GRAPH.has(block.type) || block.content.syncedBlockId || block.content.sourceId);
}

/** Whether the blocks inside this one each draw from all of them (readBeside): a table's rows, a column list's columns, a tab block's tabs. */
export function readsSiblings(parent: GraphBlock) {
  return parent.type === "table" || SIBLINGS_READ.has(parent.type);
}

/**
 * What a node view draws of the graph beside its own block, read from a
 * graph: its block and the blocks around it it may show — the ones before
 * and after it, its children, its parent and the kinds of the blocks above
 * (a list's mark by its depth, a template's or a tab's line), the mark a
 * bullet takes from the run above it, all its siblings in a column list,
 * tab block or table — compared by what they hold, not their places, which
 * a line made renumbers through the whole page. A view reading the whole
 * page reads the graph itself. A view draws again past the frame of a
 * change only when these differ (useNativeTiptapNode): every view of a long
 * page drew again after each line made, 23,600 fibers 0.7 s after an Enter
 * (2026-11-14, 1,022 blocks, CPU ×2).
 *
 * Read once for each graph and block, as every view of a block reads the
 * same (a table row's cells, one view each), and compared once for each two
 * such reads: a 100×300 table's 30,000 cells each read all 300 rows again
 * after each letter typed, some 0.6 s (2026-11-19). What a table's rows show
 * of one another is read once for each graph and table and stands as one
 * read in each row's (tableStanding), compared once for each two graphs:
 * each of 3,000 rows read where all the others stand, after each letter
 * typed some 9,000,000 reads, 0.35–0.45 s (2026-12-21, CPU ×1).
 */
export function besideReads(index: NativeTiptapGraphIndex, id: string | undefined, copied: boolean): readonly unknown[] {
  const known = graphReads(index);
  // Kept by the block's own ID, not a key made of it: a key made for each of
  // a page's 30,000 views, each a string new to hash, took most of the time
  // every view took to look past a change another tab made (2026-12-17).
  const byId = copied ? known.copied : known.own;
  const kept = byId.get(id);
  if (kept) return kept;
  const reads = readBeside(index, known, id, copied);
  byId.set(id, reads);
  return reads;
}

type ReadsById = Map<string | undefined, readonly unknown[]>;
type GraphReads = { own: ReadsById; copied: ReadsById; tables: Map<string, readonly unknown[]>; rows: Map<string, NativeTiptapTableRows> };
const readsByGraph = new WeakMap<NativeTiptapGraphIndex, GraphReads>();

function graphReads(index: NativeTiptapGraphIndex): GraphReads {
  let known = readsByGraph.get(index);
  if (!known) readsByGraph.set(index, known = { own: new Map(), copied: new Map(), tables: new Map(), rows: new Map() });
  return known;
}

/** A table's rows in a graph, in order, with their IDs and each one's place among them. */
export type NativeTiptapTableRows = { rows: readonly GraphBlock[]; ids: readonly string[]; place: ReadonlyMap<string, number> };

/**
 * A table's rows as its cells draw them, read once for each graph and table:
 * each cell of a table of 3,000 rows looked for its row through all of them
 * as it drew, and every cell drew as the page opened or a row was added.
 */
export function tableRowsIn(index: NativeTiptapGraphIndex, tableId: string): NativeTiptapTableRows {
  const known = graphReads(index);
  let table = known.rows.get(tableId);
  if (table) return table;
  const rows = (index.children.get(tableId) ?? []).filter((row) => row.type === "table_row");
  const place = new Map<string, number>();
  rows.forEach((row, at) => { if (!place.has(row.id)) place.set(row.id, at); });
  table = { rows, ids: rows.map((row) => row.id), place };
  known.rows.set(tableId, table);
  return table;
}

function readBeside(index: NativeTiptapGraphIndex, known: GraphReads, id: string | undefined, copied: boolean): readonly unknown[] {
  const block = id ? index.byId.get(id) : undefined;
  if (!block) return [id];
  if (copied || readsWholeGraph(block)) return [index];
  const reads: unknown[] = [];
  const add = (shown: GraphBlock | undefined) => {
    if (shown) reads.push(shown.id, shown.parentId, shown.type, shown.content, shown.baseContent, shown.restorePageConversion, !shown.pageToCome);
    else reads.push(undefined);
  };
  add(block);
  const siblings = index.children.get(block.parentId) ?? [];
  const at = index.place.get(block.id) ?? -1;
  add(siblings[at - 1]); add(siblings[at + 1]);
  if (block.type === "bulleted_list_item") reads.push(bulletGlyph(block, index.blocks));
  for (const child of index.children.get(block.id) ?? []) add(child);
  const parent = block.parentId ? index.byId.get(block.parentId) : undefined;
  add(parent);
  // A table's cells show of its other rows only where they stand (the
  // header row, their number) and their merged cells
  // (NativeTiptapTableCellView), not their words: a letter typed in one cell
  // drew all the table's cells again.
  if (parent?.type === "table") reads.push(tableStanding(known, parent.id, siblings));
  else if (parent && SIBLINGS_READ.has(parent.type)) for (const sibling of siblings) add(sibling);
  const seen = new Set<string>();
  for (let above = parent?.parentId ? index.byId.get(parent.parentId) : undefined; above && !seen.has(above.id);
    above = above.parentId ? index.byId.get(above.parentId) : undefined) {
    seen.add(above.id);
    reads.push(above.id, above.type);
  }
  return reads;
}

/**
 * Where each of a table's rows stands and its merged cells, read once for
 * each graph and table: one read every row of it holds (readBeside), which
 * two graphs' reads compare by what it holds (sameReads).
 */
function tableStanding(known: GraphReads, tableId: string, rows: readonly GraphBlock[]): readonly unknown[] {
  let standing = known.tables.get(tableId);
  if (standing) return standing;
  const reads: unknown[] = [];
  for (const row of rows) reads.push(row.id, row.type, row.content.cellSpans);
  standing = reads;
  sharedReads.add(standing);
  known.tables.set(tableId, standing);
  return standing;
}

// The reads several blocks' reads hold (tableStanding), compared by what they hold.
const sharedReads = new WeakSet<readonly unknown[]>();

const sameRead = (left: unknown, right: unknown): boolean => Object.is(left, right)
  || (Array.isArray(left) && Array.isArray(right) && sharedReads.has(left) && sharedReads.has(right) && sameReads(left, right));

export function sameReads(left: readonly unknown[], right: readonly unknown[]): boolean {
  if (left === right) return true;
  let known = comparedReads.get(left);
  const kept = known?.get(right);
  if (kept !== undefined) return kept;
  const same: boolean = left.length === right.length && left.every((read, index) => sameRead(read, right[index]));
  if (!known) comparedReads.set(left, known = new WeakMap());
  known.set(right, same);
  return same;
}

const comparedReads = new WeakMap<readonly unknown[], WeakMap<readonly unknown[], boolean>>();
