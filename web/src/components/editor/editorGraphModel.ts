import { graphWireBounds } from "@/contentGraphWire.generated";
import { newCalloutLook } from "@/lib/blockDefaults";
import { newId } from "@/lib/ids";
import { databaseViewBlock } from "@/lib/nativeDataSourceManagement";
import type {
  ContentGraph, GraphBlock, GraphBlockType, GraphDatabaseContainer, GraphOperation, GraphViewType,
} from "@/contentGraph";
import {
  editorBlockChildren, editorBlockChildrenNow, editorBlockNeighbors, editorDescendantIds, newBlockPlace, newBlockPlaces, siblingPlace,
} from "./editorBlockIndex";
import { editorBlockMoves, moveEditorBlock } from "./editorBlockMoves";
import { holdsNoBlocks } from "./leafBlockLines";

export { editorBlockById, editorBlockChildren, editorBlockNeighbors, editorDescendantIds } from "./editorBlockIndex";
export { editorBlockMoves, moveEditorBlock } from "./editorBlockMoves";
export { duplicateEditorBlocks, editorSelectionRoots } from "./editorBlockCopies";
export { applyEditorBlockChanges } from "./editorGraphChanges";

export function insertEditorBlock(
  graph: ContentGraph,
  afterId: string | null,
  type: GraphBlockType = "paragraph",
  content: Record<string, unknown> = {},
) {
  const after = afterId ? graph.blocks.find((block) => block.id === afterId) : undefined;
  const placed = placeNewEditorBlock(graph, {
    id: newId(), parentId: after?.parentId ?? null, afterId, position: "", type, content,
  });
  return { ...placed, operations: [{ kind: "upsertBlock", block: placed.block }] as GraphOperation[] };
}

/**
 * New blocks, each right after the block it names, in one change, as
 * insertEditorBlock puts one: placed between that block and the one after it
 * by the page as it stands, read once — one by one, the page's index of its
 * blocks was made again for each (the links of 1,001 lines made pages). One
 * with no room there goes as insertEditorBlock puts it. `blocks` are in the
 * order asked.
 */
export function insertEditorBlocksAfter(
  graph: ContentGraph, items: readonly { afterId: string; type: GraphBlockType; content: Record<string, unknown> }[],
) {
  const byId = new Map(graph.blocks.map((block) => [block.id, block]));
  const placed: GraphBlock[] = [], crowded: number[] = [], taken = new Set<string>();
  items.forEach((item, index) => {
    const after = byId.get(item.afterId);
    const position = after && !taken.has(item.afterId) ? newBlockPlace(after, editorBlockNeighbors(graph, after).next) : null;
    taken.add(item.afterId);
    if (after && position !== null) {
      placed[index] = { id: newId(), parentId: after.parentId ?? null, afterId: item.afterId, position, type: item.type, content: item.content };
    } else crowded.push(index);
  });
  let next: ContentGraph = { ...graph, blocks: [...graph.blocks, ...placed.filter(Boolean)] };
  for (const index of crowded) {
    const made = insertEditorBlock(next, items[index]!.afterId, items[index]!.type, items[index]!.content);
    next = made.graph;
    placed[index] = made.block;
  }
  return { graph: next, blocks: placed, operations: placed.map((block): GraphOperation => ({ kind: "upsertBlock", block })) };
}

// placeNewEditorBlock puts a new block after the block it names in its
// container, or last there. The new block shows in place at once, the server
// ordering it by the block it follows: it takes a place between its new
// neighbours' places, theirs left as they are (2026-11-15: every sibling
// placed anew for each line pasted, some 4 ms of a six-line paste in a
// 1,031-block page at CPU ×2). Where theirs leave no place between them,
// the siblings take places around it here, as a move does.
function placeNewEditorBlock(graph: ContentGraph, block: GraphBlock) {
  const siblings = editorBlockChildrenNow(graph, block.parentId);
  const after = block.afterId ? siblings.findIndex((candidate) => candidate.id === block.afterId) : -1;
  const insertionIndex = after >= 0 ? after + 1 : siblings.length;
  const between = newBlockPlace(siblings[insertionIndex - 1], siblings[insertionIndex]);
  if (between !== null) {
    const placed = { ...block, position: between };
    return { block: placed, graph: { ...graph, blocks: [...graph.blocks, placed] } };
  }
  const ordered = [...siblings];
  ordered.splice(insertionIndex, 0, block);
  const positions = new Map(ordered.map((candidate, index) => [candidate.id, siblingPlace(index, candidate.id)]));
  const placed = { ...block, position: positions.get(block.id) ?? block.position };
  return {
    block: placed,
    graph: {
      ...graph,
      blocks: [...graph.blocks.map((candidate) => {
        const position = positions.get(candidate.id);
        return position ? { ...candidate, position } : candidate;
      }), placed],
    },
  };
}

/**
 * A database a line's menu adds goes by that line: in the
 * line's place when the line is empty and goes, or right after it. A new
 * database starts as the view the menu names.
 */
export type EditorDatabaseChoice = {
  lineId: string;
  replaceLine: boolean;
  view?: GraphViewType;
  /** The view's first settings, as a chart's kind. */
  viewConfig?: Record<string, unknown>;
  /**
   * Makes the new database at once, for the menu's database and view items;
   * a linked view of a data source asks which source instead.
   */
  create?: boolean;
  /**
   * Made to show a data source linked into it ("데이터 소스 보기 연결"): the
   * new block waits, empty, for its source.
   */
  link?: boolean;
  /** Told what the database's making changed, for the page's history. */
  made?: (before: ContentGraph, after: ContentGraph, operations: readonly GraphOperation[]) => void;
};

/**
 * Puts a new database, made to go at the end of the body, by the line a
 * menu chose: its block goes right after the line in the line's container,
 * and a line that goes, empty and holding no blocks, is deleted after it.
 * Returns the placed block and container, the body's blocks and the
 * database's operations, or null when the line is gone.
 */
export function placeNewDatabase(
  graph: ContentGraph,
  database: { block: GraphBlock; container: GraphDatabaseContainer; operations: readonly GraphOperation[] },
  choice: EditorDatabaseChoice,
) {
  const line = graph.blocks.find((block) => block.id === choice.lineId);
  if (!line) return null;
  const placed = placeNewEditorBlock(graph, { ...database.block, parentId: line.parentId, afterId: line.id });
  const replaced = choice.replaceLine && editorBlockChildren(graph, line.id).length === 0;
  const operations = database.operations.map((operation): GraphOperation => (
    operation.kind === "upsertBlock" && operation.block.id === placed.block.id
      ? { kind: "upsertBlock", block: placed.block }
      : operation
  ));
  if (replaced) operations.push({ kind: "deleteBlock", deletion: { blockId: line.id } });
  return {
    block: placed.block,
    container: { ...database.container, parentBlockId: placed.block.parentId, position: placed.block.position },
    blocks: replaced ? placed.graph.blocks.filter((block) => block.id !== line.id) : placed.graph.blocks,
    operations,
  };
}

/**
 * A new block last in its container (null: the page's own lines) or, with
 * `after`, right after that child or first (null) there — one change, as a
 * table's row put between two others.
 */
export function insertEditorChildBlock(
  graph: ContentGraph,
  parentId: string | null,
  type: GraphBlockType = "paragraph",
  content: Record<string, unknown> = {},
  after?: string | null,
): { block: GraphBlock; graph: ContentGraph; operations: GraphOperation[] } {
  const siblings = editorBlockChildren(graph, parentId);
  if (after !== undefined && after !== (siblings.at(-1)?.id ?? null)) {
    const added = insertEditorChildBlock(graph, parentId, type, content);
    const moved = moveEditorBlock(added.graph, added.block.id, parentId, after);
    if (!moved) return added;
    const block = moved.graph.blocks.find((candidate) => candidate.id === added.block.id) ?? added.block;
    return { block, graph: moved.graph, operations: [...added.operations, ...moved.operations] };
  }
  // Last among them, placed as a sibling is (placeNewEditorBlock): its own
  // position alone would sort before positions the server gave (2026-10-31:
  // a table made by the API took its new row at the top).
  const placed = placeNewEditorBlock(graph, {
    id: newId(), parentId, afterId: siblings.at(-1)?.id ?? null, position: "", type, content,
  });
  return { ...placed, operations: [{ kind: "upsertBlock", block: placed.block }] as GraphOperation[] };
}

/** How many tabs a new tab block starts with ("탭 1–3"). */
const NEW_TAB_BLOCK_TABS = 3;

/** New blocks one after another in a parent that holds none yet. */
export function newBlocksIn(parentId: string, count: number, type: GraphBlockType, content: () => Record<string, unknown>): GraphBlock[] {
  const ids = Array.from({ length: count }, () => newId());
  const places = newBlockPlaces(undefined, undefined, count);
  return ids.map((id, index) => ({ id, parentId, afterId: ids[index - 1] ?? null, position: places?.[index] ?? siblingPlace(index, id), type, content: content() }));
}

function addEditorTabItems(graph: ContentGraph, parentId: string, count: number) {
  let nextGraph = graph;
  const items: GraphBlock[] = [];
  const operations: GraphOperation[] = [];
  for (let index = 0; index < count; index++) {
    const item = insertEditorChildBlock(nextGraph, parentId, "paragraph", {});
    nextGraph = item.graph;
    items.push(item.block);
    operations.push(...item.operations);
  }
  return { graph: nextGraph, items, operations };
}

/** A new tab block: its tabs, still empty, whose names the caller writes. */
export function insertEditorTabBlock(
  graph: ContentGraph,
  afterId: string | null,
  content: Record<string, unknown> = {},
) {
  const container = insertEditorBlock(graph, afterId, "tab", content);
  const tabs = addEditorTabItems(container.graph, container.block.id, NEW_TAB_BLOCK_TABS);
  return { block: container.block, items: tabs.items, graph: tabs.graph, operations: [...container.operations, ...tabs.operations] };
}

/** An empty line becomes a new tab block in its place. */
export function turnEditorBlockIntoNewTabs(graph: ContentGraph, blockId: string) {
  const source = graph.blocks.find((block) => block.id === blockId);
  if (!source) return null;
  const { label: _label, ...content } = source.content;
  const container = { ...source, type: "tab" as const, content };
  const turned = { ...graph, blocks: graph.blocks.map((candidate) => candidate.id === source.id ? container : candidate) };
  const tabs = addEditorTabItems(turned, source.id, NEW_TAB_BLOCK_TABS);
  return { block: container, items: tabs.items, graph: tabs.graph,
    operations: [{ kind: "upsertBlock", block: container } as GraphOperation, ...tabs.operations] };
}

function emptyTableCells(width: number) {
  return Array.from({ length: width }, () => [] as Array<Record<string, unknown>>);
}

/** A new simple table's columns and rows, as "/표" makes it (3×3). */
export const NEW_TABLE_SIZE = 3;

const newTableRows = (tableId: string, width: number) => newBlocksIn(tableId, NEW_TABLE_SIZE, "table_row", () => ({ cells: emptyTableCells(width) }));

/** A new simple table: empty cells, no header row or column. */
export function insertEditorTableBlock(
  graph: ContentGraph,
  afterId: string | null,
  content: Record<string, unknown> = {},
) {
  const width = Math.max(1, Math.min(graphWireBounds.tableWidth, Number(content.tableWidth) || NEW_TABLE_SIZE));
  const container = insertEditorBlock(graph, afterId, "table", {
    tableWidth: width,
    hasColumnHeader: content.hasColumnHeader === true,
    hasRowHeader: content.hasRowHeader === true,
    ...(Array.isArray(content.columnWidths) ? { columnWidths: content.columnWidths } : {}),
  });
  const rows = newTableRows(container.block.id, width);
  return {
    block: container.block,
    rows,
    graph: { ...container.graph, blocks: [...container.graph.blocks, ...rows] },
    operations: [...container.operations, ...rows.map((block): GraphOperation => ({ kind: "upsertBlock", block }))],
  };
}

export function changeEditorBlocksToTables(
  graph: ContentGraph,
  blockIds: readonly string[],
  columnWidths: (blockId: string) => readonly number[] | undefined = () => undefined,
) {
  const selected = new Set(blockIds);
  const tables = graph.blocks.filter((block) => selected.has(block.id) && block.type !== "table" && !editorBlockChildrenNow(graph, block.id).length)
    .map((source) => {
      const widths = columnWidths(source.id);
      const container: GraphBlock = {
        ...source,
        type: "table",
        content: { tableWidth: NEW_TABLE_SIZE, hasColumnHeader: false, hasRowHeader: false, ...(widths ? { columnWidths: [...widths] } : {}) },
      };
      return { container, rows: newTableRows(source.id, NEW_TABLE_SIZE) };
    });
  const containers = new Map(tables.map(({ container }) => [container.id, container]));
  return {
    graph: { ...graph, blocks: [...graph.blocks.map((block) => containers.get(block.id) ?? block), ...tables.flatMap(({ rows }) => rows)] },
    operations: tables.flatMap(({ container, rows }) => [container, ...rows]).map((block): GraphOperation => ({ kind: "upsertBlock", block })),
  };
}

/** A tab added to a tab block, empty as "+" adds it. */
export function insertEditorTabItem(
  graph: ContentGraph,
  parentId: string,
) {
  const item = insertEditorChildBlock(graph, parentId, "paragraph", {});
  return { item: item.block, graph: item.graph, operations: item.operations };
}

export function updateEditorBlock(
  graph: ContentGraph,
  block: GraphBlock,
  content: Record<string, unknown>,
) {
  const next = { ...block, content: { ...block.content, ...content } };
  return {
    graph: { ...graph, blocks: graph.blocks.map((candidate) => candidate.id === block.id ? next : candidate) },
    operations: [{ kind: "upsertBlock", block: next }] as GraphOperation[],
  };
}

/** Writes a block's content and, with it, the blocks inside it that are its own: `made`, or `gone` with what they hold. */
export function fillEditorBlock(graph: ContentGraph, block: GraphBlock, content: Record<string, unknown>,
  { made = [], gone = [] }: { made?: readonly GraphBlock[]; gone?: readonly string[] } = {}) {
  const filled = updateEditorBlock(graph, block, content), left = removeEditorBlocks(filled.graph, gone);
  return {
    graph: made.length ? { ...left.graph, blocks: [...left.graph.blocks, ...made] } : left.graph,
    operations: [...filled.operations, ...left.operations, ...made.map((part) => ({ kind: "upsertBlock", block: part }) as GraphOperation)],
  };
}

export function replaceEditorBlocks(graph: ContentGraph, blocks: readonly GraphBlock[]) {
  const replacements = new Map(blocks.map((block) => [block.id, block]));
  return {
    graph: {
      ...graph,
      blocks: graph.blocks.map((block) => replacements.get(block.id) ?? block),
    },
    operations: blocks.map((block) => ({ kind: "upsertBlock", block }) as GraphOperation),
  };
}

// A list's marker format belongs to its kind of list: a numbered list's
// "a." is no bullet's, so a block turned into the other kind of list leaves
// it behind.
const LIST_TYPES: ReadonlySet<GraphBlockType> = new Set(["bulleted_list_item", "numbered_list_item"]);

function withoutListFormat(content: GraphBlock["content"]) {
  if (!("listFormat" in content)) return content;
  const { listFormat: _listFormat, ...rest } = content;
  return rest;
}

// What a block keeps when it turns into another type: a list item leaves
// its list format, and a block turned into a callout takes a new callout's
// icon and, without a color of its own, its color (newCalloutLook).
function turnedContent(block: GraphBlock, type: GraphBlockType): GraphBlock["content"] {
  if (block.type === type) return block.content;
  if (LIST_TYPES.has(type)) return withoutListFormat(block.content);
  if (type === "callout") {
    const colorless = block.content.color === undefined || block.content.color === "default";
    return { ...block.content, ...newCalloutLook(), ...(colorless ? {} : { color: block.content.color }) };
  }
  return block.content;
}

export function changeEditorBlockTypes(
  graph: ContentGraph,
  blockIds: readonly string[],
  type: GraphBlockType,
) {
  const ids = new Set(blockIds);
  const changed = graph.blocks.filter((block) => ids.has(block.id)).map((block) => (
    // A block turned into a page is that page's block, named by its own ID;
    // a sub-page turned into a block keeps nothing of the page's link.
    type === "child_page" && block.type !== "child_page"
      ? { ...block, type, content: { childPageId: block.id } }
      : block.type === "child_page" && type !== "child_page"
        ? { ...block, type, content: {} }
        : { ...block, type, content: turnedContent(block, type) }
  ));
  // The server turns such a page back into its block, taking its blocks
  // inside and the page to the trash, only when the change asks.
  const unmade = new Set(graph.blocks.filter((block) => ids.has(block.id) && block.type === "child_page" && type !== "child_page")
    .map((block) => block.id));
  const byId = new Map(changed.map((block) => [block.id, block]));
  // A simple table turned into another block leaves its rows behind; which
  // were tables is told by the blocks read above, not by a search through the
  // page for each (30,000 lines chosen turned into headings searched the page
  // 30,000 times).
  const removed = editorDescendantIds(
    graph,
    graph.blocks.filter((block) => block.type === "table" && ids.has(block.id)).map((block) => block.id),
  );
  for (const block of changed) removed.delete(block.id);
  const turned: { graph: ContentGraph; operations: GraphOperation[] } = {
    graph: {
      ...graph,
      blocks: graph.blocks.filter((block) => !removed.has(block.id))
        .map((block) => byId.get(block.id) ?? block),
    },
    operations: [
      ...changed.map((block) => ({ kind: "upsertBlock",
        block: unmade.has(block.id) ? { ...block, restorePageConversion: true } : block }) as GraphOperation),
      ...[...removed].map((blockId) => ({ kind: "deleteBlock", deletion: { blockId } }) as GraphOperation),
    ],
  };
  if (type === "child_page" || !holdsNoBlocks(type)) return turned;
  // A block turned into one that holds no blocks (code, a block equation) lets its own go, each right after it where
  // it stands, the last first so no move's anchor has moved; a page keeps them as its content.
  const moves = editorBlockMoves(turned.graph);
  for (const leaf of changed) {
    for (const child of moves.children(leaf.id).reverse()) moves.move(child, moves.parentOf(leaf.id) ?? null, leaf.id);
  }
  const { graph: moved, operations } = moves.done();
  return { graph: moved, operations: [...turned.operations, ...operations] };
}

export function changeEditorBlocksToTabs(
  graph: ContentGraph,
  blockIds: readonly string[],
) {
  const ids = new Set(blockIds);
  // Each block becomes the tab block, what it held going into its one tab; one that held nothing gets an empty line there.
  const turns = graph.blocks.filter((block) => ids.has(block.id) && block.type !== "tab").map((source) => {
    const { label: _label, ...content } = source.content;
    const held = editorBlockChildren(graph, source.id), last = held.at(-1), item = newId();
    const [body] = held.length ? [] : newBlocksIn(item, 1, "paragraph", () => ({}));
    return {
      source, held, body, container: { ...source, type: "tab" as const, content },
      item: { id: item, parentId: source.id, afterId: last?.id ?? null, type: "paragraph", content: {},
        position: newBlockPlace(last, undefined) ?? siblingPlace(held.length, item) } as GraphBlock,
    };
  });
  const containers = new Map(turns.map(({ container }) => [container.id, container]));
  const moves = editorBlockMoves({ ...graph, blocks: [
    ...graph.blocks.map((block) => containers.get(block.id) ?? block),
    ...turns.flatMap(({ item, body }) => body ? [item, body] : [item]),
  ] });
  const operations: GraphOperation[] = [];
  for (const { container, item, body, held } of turns) {
    for (const block of [{ ...container, parentId: moves.parentOf(container.id) ?? null }, item, ...(body ? [body] : [])]) {
      operations.push({ kind: "upsertBlock", block });
    }
    let afterId: string | null = null;
    for (const child of held) {
      if (!moves.move(child.id, item.id, afterId)) continue;
      operations.push({ kind: "moveBlock", move: { blockId: child.id, parentId: item.id, afterId } });
      afterId = child.id;
    }
  }
  return { graph: moves.done().graph, operations, transfers: turns.map(({ source, item }) => ({ source, item })) };
}

// editorSelectionOwnsDatabase reports whether blocks, or blocks under them,
// include an inline database that owns its data rather than a linked view.
export function editorSelectionOwnsDatabase(graph: ContentGraph, blockIds: readonly string[]) {
  const ids = editorDescendantIds(graph, blockIds);
  return graph.blocks.some((block) => ids.has(block.id) && block.type === "inline_database"
    && block.content.linkedDatabaseSource !== true);
}

// editorSelectionCopiesDatabase reports whether blocks, or blocks under them,
// include a database a duplicate copies with its pages or without them
// ("복제 ›", ⌘⇧D): one that isn't a view block, whose duplicate is "복제 ⌘D"
// alone (databaseViewBlock), as its
// own block menu's (BlockMenuDatabase.copiesWithoutContent).
export function editorSelectionCopiesDatabase(graph: ContentGraph, blockIds: readonly string[]) {
  const ids = editorDescendantIds(graph, blockIds);
  return graph.blocks.some((block) => ids.has(block.id) && block.type === "inline_database"
    && !databaseViewBlock(block, graph.views));
}

/** Takes blocks off with what's inside them; a synced original among `syncedCopiesGo` takes its copies, past ten, along. */
export function removeEditorBlocks(graph: ContentGraph, blockIds: readonly string[], syncedCopiesGo?: ReadonlySet<string>) {
  const removed = editorDescendantIds(graph, blockIds);
  return {
    graph: { ...graph, blocks: graph.blocks.filter((block) => !removed.has(block.id)) },
    operations: [...removed].map((blockId) => ({ kind: "deleteBlock",
      deletion: syncedCopiesGo?.has(blockId) ? { blockId, syncedCopiesGo: true } : { blockId } }) as GraphOperation),
  };
}
