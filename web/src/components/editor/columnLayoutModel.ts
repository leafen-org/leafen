import type { ContentGraph, GraphBlock, GraphOperation } from "@/contentGraph";
import {
  editorBlockChildren,
  editorBlockMoves,
  editorSelectionRoots,
  insertEditorBlock,
  insertEditorChildBlock,
  moveEditorBlock,
  newBlocksIn,
  removeEditorBlocks,
  updateEditorBlock,
} from "./editorGraphModel";

// A column stores its weight in the row as `width`, the block API's
// width_ratio × 100: above 0 and up to 100, a column without one weighing
// 100 (a ratio of 1), and each column takes its weight's part of the row
// (ratios 1 and 0.3125 stand at 76.19% and 23.81%, an unset ratio as 1).
// Every change here is one graph change, so it saves and undoes as one step.

export type EditorGraphChange = { graph: ContentGraph; operations: GraphOperation[] };
type Step = (graph: ContentGraph) => EditorGraphChange | null;

const MIN_SHARE = 8;

function block(graph: ContentGraph, id: string | null | undefined) {
  return id ? graph.blocks.find((candidate) => candidate.id === id) : undefined;
}

function storedWidth(column: GraphBlock) {
  const width = Number(column.content.width);
  return Number.isFinite(width) && width > 0 && width <= 100 ? width : null;
}

/** A column's ratio as the block API keeps it (width_ratio): its stored weight over 100; none where it weighs as the others. */
export function columnRatio(column: GraphBlock): number | undefined {
  const width = storedWidth(column);
  return width === null ? undefined : width / 100;
}

/** Each column's weight in its row: its stored width, or 100. */
export function columnWeights(columns: readonly GraphBlock[]) {
  return columns.map((column) => storedWidth(column) ?? 100);
}

/** Each column's share of its row in percent, adding up to 100. */
export function columnShares(columns: readonly GraphBlock[]) {
  return sharesOf(columnWeights(columns));
}

/** Weights as shares of the row in percent. */
export function sharesOf(weights: readonly number[]) {
  const total = weights.reduce((sum, weight) => sum + weight, 0);
  return weights.map((weight) => total > 0 ? (weight / total) * 100 : 100 / weights.length);
}

/**
 * The weights while the gap before column `index` is dragged `moved` pixels
 * along the reading direction in a row whose columns are `room` wide in all:
 * the gap follows the
 * pointer, the pair trading weight in steps of 100 ÷ (8 × columns) — 6.25
 * for two, 4.17 for three, 3.125 for four — rounded to the nearest, their
 * sum kept and neither below one step; a weight may pass 100 until the
 * pointer lets go (settledWeights).
 */
export function draggedWeights(weights: readonly number[], index: number, moved: number, room: number) {
  const step = 100 / (8 * weights.length), total = weights.reduce((sum, weight) => sum + weight, 0);
  const pair = weights[index - 1] + weights[index];
  const traded = Math.round((moved / Math.max(1, room)) * total / step) * step;
  const before = Math.max(step, Math.min(pair - step, weights[index - 1] + traded));
  return weights.map((weight, at) => at === index - 1 ? before : at === index ? pair - before : weight);
}

/** Let go, no weight stays above 100 (a ratio of 1.3125 kept as 1, the row's shares moving with it). */
export function settledWeights(weights: readonly number[]) {
  return weights.map((weight) => Math.min(100, weight));
}

function run(graph: ContentGraph, steps: readonly Step[]): EditorGraphChange | null {
  let current = graph;
  const operations: GraphOperation[] = [];
  for (const step of steps) {
    const change = step(current);
    if (!change) return null;
    current = change.graph;
    operations.push(...change.operations);
  }
  return { graph: current, operations };
}

function setWidths(graph: ContentGraph, widths: ReadonlyMap<string, number>): EditorGraphChange {
  return run(graph, [...widths].map(([id, width]) => (current: ContentGraph) => {
    const column = block(current, id);
    if (!column) return null;
    const rounded = Math.round(width * 100) / 100;
    return storedWidth(column) === rounded ? { graph: current, operations: [] } : updateEditorBlock(current, column, { width: rounded });
  })) ?? { graph, operations: [] };
}

function columnsOf(graph: ContentGraph, column: GraphBlock) {
  return editorBlockChildren(graph, column.parentId).filter((candidate) => candidate.type === "column");
}

/** A column with no blocks yet beside this one, on the side named, splitting its share with it. */
function columnBeside(graph: ContentGraph, column: GraphBlock | undefined, side: "left" | "right"): EditorGraphChange & { columnId: string } | null {
  if (column?.type !== "column" || !column.parentId) return null;
  const columns = columnsOf(graph, column);
  const shares = columnShares(columns);
  const index = columns.findIndex((candidate) => candidate.id === column.id);
  const half = shares[index] / 2, content = { width: Math.round(half * 100) / 100 };
  const widths = new Map(columns.map((candidate, at) => [candidate.id, at === index ? half : shares[at]]));
  const afterId = side === "right" ? column.id : columns[index - 1]?.id ?? null;
  let columnId = "";
  const change = run(graph, [
    (current) => setWidths(current, widths),
    (current) => {
      const added = afterId ? insertEditorBlock(current, afterId, "column", content) : insertEditorChildBlock(current, column.parentId, "column", content);
      columnId = added.block.id;
      if (afterId) return added;
      const first = moveEditorBlock(added.graph, added.block.id, column.parentId, null);
      return first ? { graph: first.graph, operations: [...added.operations, ...first.operations] } : null;
    },
  ]);
  return change ? { ...change, columnId } : null;
}

/** New blocks of these types, in order, in a column of their own beside this one (columnBeside). */
export function newBlocksBeside(graph: ContentGraph, columnId: string, types: readonly GraphBlock["type"][], side: "left" | "right") {
  const beside = types.length ? columnBeside(graph, block(graph, columnId), side) : null;
  if (!beside) return null;
  const ids: string[] = [];
  const change = run(beside.graph, types.map((type) => (current) => {
    const added = insertEditorChildBlock(current, beside.columnId, type);
    ids.push(added.block.id);
    return added;
  }));
  return change ? { graph: change.graph, operations: [...beside.operations, ...change.operations], ids } : null;
}

/** Adds an empty column after this one, splitting its share with it. */
export function addColumnAfter(graph: ContentGraph, columnId: string) {
  const added = newBlocksBeside(graph, columnId, ["paragraph"], "right");
  return added ? { graph: added.graph, operations: added.operations, focusId: added.ids[0] } : null;
}

/** Removes a column of three or more, giving its share to the column beside it. */
export function removeColumn(graph: ContentGraph, columnId: string) {
  const column = block(graph, columnId);
  if (!column || column.type !== "column") return null;
  const columns = columnsOf(graph, column);
  if (columns.length <= 2) return null;
  const shares = columnShares(columns);
  const index = columns.findIndex((candidate) => candidate.id === column.id);
  const neighbour = index > 0 ? index - 1 : index + 1;
  const widths = new Map(columns.flatMap((candidate, at) => at === index ? []
    : [[candidate.id, at === neighbour ? shares[at] + shares[index] : shares[at]] as const]));
  return run(graph, [(current) => setWidths(current, widths), (current) => removeEditorBlocks(current, [column.id])]);
}

/** Moves a column one place left or right. */
export function moveColumn(graph: ContentGraph, columnId: string, direction: -1 | 1) {
  const column = block(graph, columnId);
  if (!column || column.type !== "column") return null;
  const columns = columnsOf(graph, column);
  const index = columns.findIndex((candidate) => candidate.id === column.id);
  const target = index + direction;
  if (target < 0 || target >= columns.length) return null;
  const afterId = direction < 0 ? columns[index - 2]?.id ?? null : columns[index + 1].id;
  return moveEditorBlock(graph, column.id, column.parentId, afterId);
}

/** Stores the weights a drag of the gap before this column left (draggedWeights, settledWeights). */
export function setColumnWeights(graph: ContentGraph, columnId: string, weights: readonly number[]) {
  const column = block(graph, columnId);
  if (!column || column.type !== "column") return null;
  const columns = columnsOf(graph, column);
  if (columns.length !== weights.length) return null;
  const before = columnWeights(columns);
  return setWidths(graph, new Map(columns.flatMap((candidate, at) => before[at] === weights[at] ? [] : [[candidate.id, weights[at]] as const])));
}

/** Gives the column before this one `share` percent of the pair's width. */
export function resizeColumnPair(graph: ContentGraph, columnId: string, share: number) {
  const column = block(graph, columnId);
  if (!column || column.type !== "column") return null;
  const columns = columnsOf(graph, column);
  const index = columns.findIndex((candidate) => candidate.id === column.id);
  if (index < 1) return null;
  const shares = columnShares(columns);
  const pair = shares[index - 1] + shares[index];
  const minimum = Math.min(MIN_SHARE, pair / 4);
  const before = Math.max(minimum, Math.min(pair - minimum, share));
  const widths = new Map(columns.map((candidate, at) => [candidate.id,
    at === index - 1 ? before : at === index ? pair - before : shares[at]]));
  return setWidths(graph, widths);
}

/**
 * After blocks leave a column, an empty column goes and its share with it,
 * and a column list left with one column gives its blocks back to the page
 * in its place.
 */
export function tidyColumns(graph: ContentGraph, columnIds: Iterable<string>): EditorGraphChange {
  let current = graph;
  const operations: GraphOperation[] = [];
  for (const columnId of new Set(columnIds)) {
    const column = block(current, columnId);
    if (!column || column.type !== "column" || editorBlockChildren(current, column.id).length > 0) continue;
    const list = block(current, column.parentId);
    const removed = removeEditorBlocks(current, [column.id]);
    current = removed.graph;
    operations.push(...removed.operations);
    if (!list || list.type !== "column_list") continue;
    const remaining = editorBlockChildren(current, list.id).filter((candidate) => candidate.type === "column");
    if (remaining.length > 1) continue;
    const moves = editorBlockMoves(current);
    let afterId = list.id;
    for (const child of remaining.flatMap((last) => moves.children(last.id))) if (moves.move(child, list.parentId, afterId)) afterId = child;
    const moved = moves.done(), unwrapped = removeEditorBlocks(moved.graph, [list.id]);
    current = unwrapped.graph;
    operations.push(...moved.operations, ...unwrapped.operations);
  }
  return { graph: current, operations };
}

/** The columns a change made, and those that gave it room, as they were and as it left them. */
export function columnsTaken(before: ContentGraph, after: ContentGraph) {
  const was = new Map(before.blocks.map((candidate) => [candidate.id, candidate]));
  const columns = after.blocks.filter((candidate) => candidate.type === "column");
  return { made: columns.filter(({ id }) => !was.has(id)).map(({ id }) => id), narrowed: columns.flatMap((now) => {
    const then = was.get(now.id);
    return then && storedWidth(then) !== storedWidth(now) ? [{ then, now }] : [];
  }) };
}

/**
 * Takes back the columns a change made (columnsTaken) once what stood in them
 * is gone: they go, and with them gone each column that gave them room has
 * the width it had, unless it was resized since.
 */
export function columnsGivenBack(graph: ContentGraph, { made, narrowed }: ReturnType<typeof columnsTaken>): EditorGraphChange {
  const tidied = tidyColumns(graph, made);
  if (made.some((id) => block(tidied.graph, id))) return tidied;
  const wide = new Map(narrowed.flatMap(({ then, now }) => {
    const column = block(tidied.graph, then.id);
    if (!column || storedWidth(column) !== storedWidth(now)) return [];
    const { width: _, ...content } = column.content;
    return [[column.id, { ...column, content: "width" in then.content ? { ...content, width: then.content.width } : content }] as const];
  }));
  return { graph: { ...tidied.graph, blocks: tidied.graph.blocks.map((candidate) => wide.get(candidate.id) ?? candidate) },
    operations: [...tidied.operations, ...[...wide.values()].map((column) => ({ kind: "upsertBlock", block: column }) as GraphOperation)] };
}

// New columns weigh alike with no width stored: "/2개의 열" columns and the
// block API's read with no width_ratio, each taken as 1.
function newColumns(graph: ContentGraph, listId: string, count: number): EditorGraphChange & { columnIds: string[] } {
  const columns = newBlocksIn(listId, count, "column", () => ({}));
  return {
    graph: { ...graph, blocks: [...graph.blocks, ...columns] },
    operations: columns.map((column) => ({ kind: "upsertBlock", block: column })),
    columnIds: columns.map(({ id }) => id),
  };
}

/**
 * Turns a block into a column list of `count` columns: the block becomes the
 * first column's content and every other column starts with an empty
 * paragraph.
 */
export function wrapInColumns(graph: ContentGraph, blockId: string, count: number) {
  const target = block(graph, blockId);
  if (!target) return null;
  const columns = Math.max(2, Math.min(5, Math.floor(count)));
  let listId = "";
  let ids: string[] = [];
  const change = run(graph, [
    (current) => {
      const list = insertEditorBlock(current, target.id, "column_list");
      listId = list.block.id;
      return list;
    },
    (current) => {
      const made = newColumns(current, listId, columns);
      ids = made.columnIds;
      return made;
    },
    (current) => moveEditorBlock(current, target.id, ids[0], null),
  ]);
  if (!change) return null;
  const filled = run(change.graph, ids.slice(1).map((id) => (current: ContentGraph) => insertEditorChildBlock(current, id, "paragraph")));
  return filled ? { graph: filled.graph, operations: [...change.operations, ...filled.operations] } : null;
}

/** Gives each block, in order, a column of its own in a new column list where the first one was. */
export function spreadInColumns(graph: ContentGraph, blockIds: readonly string[]) {
  const [first] = blockIds;
  if (!first || blockIds.length < 2) return null;
  let listId = "";
  let ids: string[] = [];
  return run(graph, [
    (current) => {
      const list = insertEditorBlock(current, first, "column_list");
      listId = list.block.id;
      return list;
    },
    (current) => {
      const made = newColumns(current, listId, blockIds.length);
      ids = made.columnIds;
      return made;
    },
    (current) => {
      const moves = editorBlockMoves(current);
      return blockIds.every((id, at) => moves.move(id, ids[at], null)) ? moves.done() : null;
    },
  ]);
}

/** Adds a column list of `count` columns, each with an empty paragraph, after a block. */
export function insertColumnsAfter(graph: ContentGraph, afterId: string | null, count: number) {
  const columns = Math.max(2, Math.min(5, Math.floor(count)));
  let listId = "";
  let ids: string[] = [];
  const steps: Step[] = [
    (current) => {
      const list = insertEditorBlock(current, afterId, "column_list");
      listId = list.block.id;
      return list;
    },
    (current) => {
      const made = newColumns(current, listId, columns);
      ids = made.columnIds;
      return made;
    },
  ];
  const listed = run(graph, steps);
  if (!listed) return null;
  let firstParagraph = "";
  const change = run(listed.graph, ids.map((id, at) => (current: ContentGraph) => {
    const paragraph = insertEditorChildBlock(current, id, "paragraph");
    if (at === 0) firstParagraph = paragraph.block.id;
    return paragraph;
  }));
  return change ? { graph: change.graph, operations: [...listed.operations, ...change.operations], focusId: firstParagraph } : null;
}

/**
 * Drops blocks beside another: beside a block in a column, or a column
 * itself, they get a new column next to it, and beside any other block the
 * two sides become a new two-column list. The columns the blocks left are
 * tidied.
 */
export function placeBeside(graph: ContentGraph, targetId: string, blockIds: readonly string[], side: "left" | "right") {
  const target = block(graph, targetId);
  if (!target || target.type === "column_list") return null;
  const targetLine = new Set<string>();
  for (let at: GraphBlock | undefined = target; at; at = block(graph, at.parentId)) targetLine.add(at.id);
  const moving = editorSelectionRoots(graph, blockIds).filter((root) => !targetLine.has(root.id));
  if (moving.length === 0) return null;
  const sources = moving.map((root) => root.parentId).filter((id): id is string => Boolean(id));
  const column = target.type === "column" ? target : block(graph, target.parentId);
  let columnId = "";
  const steps: Step[] = [];
  if (column?.type === "column" && block(graph, column.parentId)?.type === "column_list") {
    steps.push((current) => {
      const added = columnBeside(current, column, side);
      columnId = added?.columnId ?? "";
      return added;
    });
  } else if (target.type === "column") return null;
  else {
    let listId = "";
    let ids: string[] = [];
    steps.push(
      (current) => {
        const list = insertEditorBlock(current, target.id, "column_list");
        listId = list.block.id;
        return list;
      },
      (current) => {
        const made = newColumns(current, listId, 2);
        ids = made.columnIds;
        return made;
      },
      (current) => {
        columnId = side === "right" ? ids[1] : ids[0];
        return moveEditorBlock(current, target.id, side === "right" ? ids[0] : ids[1], null);
      },
    );
  }
  steps.push((current) => {
    const moves = editorBlockMoves(current);
    return moving.every((root, at) => moves.move(root.id, columnId, moving[at - 1]?.id ?? null)) ? moves.done() : null;
  });
  const change = run(graph, steps);
  if (!change) return null;
  const tidied = tidyColumns(change.graph, sources);
  return { graph: tidied.graph, operations: [...change.operations, ...tidied.operations] };
}
