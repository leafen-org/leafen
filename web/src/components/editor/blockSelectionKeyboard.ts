import type { ContentGraph, GraphBlock, GraphBlockMove, GraphOperation } from "@/contentGraph";
import {
  STRUCTURAL_BLOCK_TYPES, TAB_INTO_BLOCK_TYPES, TAKES_FIRST_CHILD_BLOCK_TYPES, TOGGLE_BLOCK_TYPES,
} from "@/lib/blockSemantics";
import { tidyColumns, type EditorGraphChange } from "./columnLayoutModel";
import type { NativeEditorGraphAdapter } from "./editorRuntimeTypes";
import {
  editorBlockById, editorBlockChildren, editorBlockMoves, editorBlockNeighbors, editorDescendantIds, editorSelectionRoots, updateEditorBlock,
} from "./editorGraphModel";
import { editorBlockChildrenNow, editorBlockListPlaces, editorBlockSiblingPlace } from "./editorBlockIndex";
import { syncedBlockKeepingOut, syncedBlockSource } from "./syncedBlockModel";
import { syncedCopyCrossingNow, syncedCopyEnterable, syncedCopyLeavable, type SyncedCopyCrossing } from "./syncedCopyPlaces";
import { drawnBlocks, type DrawnBlock } from "./blockOccurrences";
import { drawnOrder, walkable } from "./drawnBlockOrder";
import { keepsItsBlocks } from "./outdentBoundary";

/**
 * Blocks in reading order, without the children of collapsed toggles; an
 * editor showing one block's content reads from under that block.
 */
function visibleOrder(graph: ContentGraph, rootId: string | null) {
  const order: GraphBlock[] = [];
  const visit = (parentId: string | null) => {
    for (const block of editorBlockChildren(graph, parentId)) {
      order.push(block);
      if (!(TOGGLE_BLOCK_TYPES.has(block.type as never) && block.content.collapsed === true)) visit(block.id);
    }
  };
  visit(rootId);
  return order;
}

/**
 * The selected blocks whose parents are not selected, in reading order. A
 * few are each placed by the blocks around them (readingPlace); many, or on
 * a page where an ID stands twice, the page's order is read through. Read
 * through for each key, one line chosen in 30,000 had every key over it —
 * a Shift held alone too — go through them all.
 */
export function selectedRootsInOrder(
  graph: ContentGraph, selection: ReadonlySet<string>, rootId: string | null = null,
): GraphBlock[] {
  const roots = editorSelectionRoots(graph, [...selection]);
  if (roots.length * 8 <= graph.blocks.length && editorBlockListPlaces(graph)) {
    const placed = roots.flatMap((block) => {
      const place = readingPlace(graph, block, rootId);
      return place ? [{ block, place }] : [];
    });
    return placed.sort((left, right) => compareReadingPlaces(left.place, right.place)).map(({ block }) => block);
  }
  const ids = new Set(roots.map((block) => block.id));
  return visibleOrder(graph, rootId).filter((block) => ids.has(block.id));
}

/**
 * Where a block stands in reading order (visibleOrder): its place among its
 * siblings under each block around it, from the editor's root down; null
 * when it is not shown there — outside the root, or in a closed toggle.
 */
function readingPlace(graph: ContentGraph, block: GraphBlock, rootId: string | null): number[] | null {
  const place: number[] = [];
  // No more steps than the page has blocks, should parents name each other in a ring.
  for (let at = block, steps = graph.blocks.length; steps > 0; steps -= 1) {
    const index = editorBlockSiblingPlace(graph, at.id);
    if (index === undefined) return null;
    place.push(index);
    if (at.parentId === rootId) return place.reverse();
    const parent = at.parentId == null ? undefined : editorBlockById(graph, at.parentId);
    if (!parent || TOGGLE_BLOCK_TYPES.has(parent.type as never) && parent.content.collapsed === true) return null;
    at = parent;
  }
  return null;
}

function compareReadingPlaces(left: readonly number[], right: readonly number[]) {
  for (let step = 0; step < Math.min(left.length, right.length); step += 1) {
    if (left[step] !== right[step]) return left[step]! - right[step]!;
  }
  return left.length - right.length;
}

/** Tab: each selected root goes inside the block before it, keeping its order, all in one change; a closed toggle opens for it. */
export function indentSelectedBlocks(adapter: NativeEditorGraphAdapter, selection: ReadonlySet<string>) {
  const graph = adapter.graph, moves = editorBlockMoves(graph), opening = new Set<GraphBlock>();
  for (const root of selectedRootsInOrder(graph, selection)) {
    const before = moves.previous(root.id), previous = before ? editorBlockById(graph, before) : undefined;
    // A synced block's original takes it too, as its last child, under a
    // selected block's Tab; a copy shows another's.
    const syncedOriginal = previous?.type === "synced_block" && !syncedBlockSource(previous, adapter.pageId, graph.blocks).copy;
    if (!previous || !(TAB_INTO_BLOCK_TYPES.has(previous.type as never) || syncedOriginal)) continue;
    if (TOGGLE_BLOCK_TYPES.has(previous.type as never) && previous.content.collapsed === true) opening.add(previous);
    moves.move(root.id, previous.id, moves.last(previous.id));
  }
  for (const toggle of opening) adapter.updateBlock(toggle, { collapsed: false });
  movedInOneChange(adapter, moves.done().operations);
}

// The moves worked out on the page as it stood, made on it as it stands now (a toggle opened for them).
function movedInOneChange(adapter: NativeEditorGraphAdapter, operations: readonly GraphOperation[]) {
  const asked = operations.flatMap((operation): GraphBlockMove[] => operation.kind === "moveBlock" ? [operation.move] : []);
  if (!asked.length) return;
  adapter.changeLayout((graph) => {
    const moves = editorBlockMoves(graph), left = new Set(asked.flatMap(({ blockId }) => moves.parentOf(blockId) ?? []));
    for (const { blockId, parentId, afterId } of asked) moves.move(blockId, parentId, afterId);
    const moved = moves.done(), tidied = tidyColumns(moved.graph, left);
    return { graph: tidied.graph, operations: [...moved.operations, ...tidied.operations] };
  });
}

/**
 * Shift+Tab: the selected roots leave their parent and follow it, in order.
 * An editor showing one block's content keeps them inside that block.
 */
export function outdentSelectedBlocks(
  adapter: NativeEditorGraphAdapter, selection: ReadonlySet<string>, rootId: string | null = null,
) {
  const graph = adapter.graph, moves = editorBlockMoves(graph), afterByParent = new Map<string, string>();
  for (const root of selectedRootsInOrder(graph, selection, rootId)) {
    const parent = root.parentId ? editorBlockById(graph, root.parentId) : undefined;
    // A column's or a tab's blocks stay in it, as a line's ⇧Tab keeps them (keepsItsBlocks).
    const holder = parent?.parentId ? editorBlockById(graph, parent.parentId) : undefined;
    if (!parent || parent.id === rootId || keepsItsBlocks(parent.type, holder?.type)) continue;
    moves.move(root.id, parent.parentId, afterByParent.get(parent.id) ?? parent.id);
    afterByParent.set(parent.id, root.id);
  }
  movedInOneChange(adapter, moves.done().operations);
}

/**
 * Cmd/Ctrl+Shift+Arrow: the selected blocks go one step up or down the page,
 * together and as one step to undo. They pass
 * the block beside them, or go into it when it takes blocks: last in it going
 * up, first going down. A list item, to-do, open toggle, quote, callout or
 * synced block takes them even when empty, a line of text once it holds
 * blocks, and a column list in its last or first column; a closed toggle is
 * passed. From the top or bottom of what holds them they come out before or
 * after it, a column's into the column beside it first. Going up, a synced
 * block stays where it is rather than go anywhere inside a synced block; going
 * down it goes in (keptOutOfSyncedBlocks). An
 * editor showing one block's content keeps them inside that block.
 *
 * A synced block's copy takes them too, into its original, and from the top
 * or bottom of its content they come out before or after the copy, not its
 * original, on the original's page and on
 * another page alike. `shownIn` names the copy on this page whose content
 * shows the line the caret is in. It answers what is left past this page's
 * own change (moveBlocksByKeys): blocks crossing to another page, and the
 * line that came out of a copy here.
 */
export function moveSelectedBlocks(
  adapter: NativeEditorGraphAdapter, selection: ReadonlySet<string>, direction: "up" | "down", rootId: string | null = null,
  shownIn: string | null = null,
): { crossing?: { blocks: GraphBlock[]; crossing: SyncedCopyCrossing }; outOfCopy?: string } {
  if (syncedCopyCrossingNow()) return {};
  const crossings: { blocks: GraphBlock[]; crossing: SyncedCopyCrossing }[] = [];
  const outOfCopy: string[] = [];
  adapter.changeLayout((graph) => {
    const runs: GraphBlock[][] = [];
    for (const root of selectedRootsInOrder(graph, selection, rootId)) {
      const run = runs.at(-1);
      if (run && editorBlockNeighbors(graph, root).previous?.id === run.at(-1)!.id) run.push(root);
      else runs.push([root]);
    }
    let current = graph;
    const operations: GraphOperation[] = [];
    for (const run of direction === "up" ? runs : runs.reverse()) {
      const blocks = run.map((root) => editorBlockById(current, root.id) ?? root);
      const place = stepPlace(current, blocks, direction, selection, rootId, {
        pageId: adapter.pageId, shownIn, wholePage: rootId === null && !!adapter.moveContext?.syncedCopy,
        leaves: () => syncedCopyLeavable(adapter, blocks),
        enters: (copy) => syncedCopyEnterable(adapter, copy, blocks),
      });
      if (place && "crossing" in place) { if (!crossings.length) crossings.push({ blocks, crossing: place.crossing }); continue; }
      if (!place || (direction === "up" && syncedBlockKeepingOut(current, place.parentId, blocks.map((block) => block.type)))) continue;
      if (place.outOfCopy) outOfCopy.push(blocks[0]!.id);
      const moves = editorBlockMoves(current);
      blocks.every((block, at) => moves.move(block.id, place.parentId, blocks[at - 1]?.id ?? place.afterId));
      const moved = moves.done(), tidied = tidyColumns(moved.graph, blocks.flatMap((block) => block.parentId ? [block.parentId] : []));
      current = tidied.graph;
      operations.push(...moved.operations, ...tidied.operations);
    }
    return operations.length ? { graph: current, operations } : null;
  });
  return { crossing: crossings[0], outOfCopy: outOfCopy[0] };
}

/** What moving blocks know of synced copies around them (moveSelectedBlocks). */
type CopyEdges = {
  pageId: string;
  /** The copy on this page whose content shows the moving line. */
  shownIn: string | null;
  /** Whether this editor draws a whole page's body inside a synced copy on another page: its top level is the copy's edge. */
  wholePage: boolean;
  /** Whether they may leave the editor's root for the copy, on another page, it is shown in. */
  leaves(): boolean;
  /** Whether they may go into this copy's original, on another page. */
  enters(copy: GraphBlock): boolean;
};

/** Where blocks side by side under one parent go one step up or down (moveSelectedBlocks); null when nowhere. */
function stepPlace(
  graph: ContentGraph, blocks: readonly GraphBlock[], direction: "up" | "down", selection: ReadonlySet<string>, rootId: string | null,
  copies: CopyEdges,
): { parentId: string | null; afterId: string | null; outOfCopy?: boolean } | { crossing: SyncedCopyCrossing } | null {
  const up = direction === "up", edge = up ? blocks[0]! : blocks.at(-1)!;
  const byId = (id: string | null) => graph.blocks.find((block) => block.id === id);
  const into = (holder: GraphBlock) => ({ parentId: holder.id, afterId: up ? editorBlockChildren(graph, holder.id).at(-1)?.id ?? null : null });
  const beside = (block: GraphBlock) => {
    const siblings = editorBlockChildren(graph, block.parentId);
    return { parentId: block.parentId, afterId: up ? siblings[siblings.findIndex(({ id }) => id === block.id) - 1]?.id ?? null : block.id };
  };
  if (blocks.some((block) => block.parentId !== edge.parentId)) return null;
  const siblings = editorBlockChildren(graph, edge.parentId);
  const neighbour = siblings[siblings.findIndex(({ id }) => id === edge.id) + (up ? -1 : 1)];
  if (neighbour) {
    if (selection.has(neighbour.id)) return null;
    const source = neighbour.type === "synced_block" ? syncedBlockSource(neighbour, copies.pageId, graph.blocks) : null;
    if (source?.copy) {
      const original = source.pageId === copies.pageId ? byId(source.blockId) : undefined;
      if (original && !editorDescendantIds(graph, [original.id]).has(neighbour.id)) return into(original);
      return source.pageId !== copies.pageId && copies.enters(neighbour) ? { crossing: { kind: "enter", copy: neighbour } } : beside(neighbour);
    }
    const columns = neighbour.type === "column_list" && !blocks.some((block) => block.type === "column_list")
      ? editorBlockChildren(graph, neighbour.id) : [];
    const holder = neighbour.type === "column_list" ? (up ? columns.at(-1) : columns[0]) : takesBlocks(graph, neighbour) ? neighbour : undefined;
    return holder ? into(holder) : beside(neighbour);
  }
  if ((rootId !== null || copies.wholePage) && edge.parentId === rootId) return copies.leaves() ? { crossing: { kind: "leave" } } : null;
  const parent = edge.parentId === rootId ? undefined : byId(edge.parentId);
  if (!parent) return null;
  const shown = parent.type === "synced_block" && copies.shownIn ? byId(copies.shownIn) : undefined;
  if (shown?.type === "synced_block" && syncedBlockSource(shown, copies.pageId, graph.blocks).blockId === parent.id) {
    return { ...beside(shown), outOfCopy: true };
  }
  // A tab's blocks stand as a page's do: from its top or bottom they go no further, a tab of their own (keepsItsBlocks).
  if (parent.parentId && byId(parent.parentId)?.type === "tab") return null;
  if (parent.type !== "column") return beside(parent);
  const columns = editorBlockChildren(graph, parent.parentId);
  const next = columns[columns.findIndex(({ id }) => id === parent.id) + (up ? -1 : 1)];
  if (next) return into(next);
  const list = parent.parentId === rootId ? undefined : byId(parent.parentId);
  return list ? beside(list) : null;
}

/** Whether a block takes blocks moved into it by Cmd/Ctrl+Shift+Arrow. */
function takesBlocks(graph: ContentGraph, block: GraphBlock) {
  if (TOGGLE_BLOCK_TYPES.has(block.type as never)) return block.content.collapsed !== true;
  if (block.type === "synced_block") return !syncedBlockSource(block, "").copy;
  return TAKES_FIRST_CHILD_BLOCK_TYPES.has(block.type as never)
    || block.type === "paragraph" && editorBlockChildren(graph, block.id).length > 0;
}

/** A Shift+arrow selection's ends: where it started from and where the end that moves is (occurrences, blockOccurrences). */
export type BlockSelectionWalk = { anchor: string; focus: string };

/**
 * Drawn blocks chosen together, with where each was chosen: what a synced
 * copy draws goes with the copy when the copy is among them.
 */
function chosenDrawn(drawn: readonly DrawnBlock[]) {
  // In reading order a copy's blocks follow it, named under it.
  const kept: DrawnBlock[] = [];
  let under = "";
  for (const entry of drawn) {
    if (under && entry.at.startsWith(under)) continue;
    kept.push(entry);
    under = `${entry.at}/`;
  }
  return { selection: new Set(kept.map(({ block }) => block.id)), places: new Map(kept.map(({ block, at }) => [block.id, at] as const)) };
}

/**
 * Arrow keys move the selection to the block before or after it in the
 * keyboard's order; Shift moves the selection's far end from the block it
 * started from: downward it steps over
 * what the far end holds; upward it stops at each block, or, coming back
 * towards the start, at the outermost block between them. A block taken
 * whole with the start inside becomes the start. So a column list is taken
 * whole only after everything in it.
 *
 * The order is the page as drawn (drawnBlocks): a synced copy on its
 * original's page holds the original's blocks again, and a block chosen
 * there walks from there — Shift+↑ takes the copy, not the original.
 * `chosen.at` says where a chosen block was
 * chosen (chosenPlace); the result's `places` where the new one's are.
 */
export function arrowBlockSelection(
  graph: ContentGraph, selection: ReadonlySet<string>, direction: "up" | "down", extend: boolean,
  rootId: string | null = null, walk: BlockSelectionWalk | null = null,
  chosen: { pageId: string; at?(id: string): string; openTab?(tabsAt: string): string | undefined } = { pageId: "" },
): { selection: Set<string>; walk: BlockSelectionWalk | null; places: Map<string, string> } {
  // A tabs block's tab names one by one, then its open tab's blocks (drawnBlocks).
  const drawn = drawnOrder(graph, rootId, chosen.pageId, chosen.openTab);
  const selectable = drawn.walkable;
  const { order, places, firsts } = [...selection].some((id) => selectable.firsts.has(id)) ? selectable : drawn.shown;
  const unchanged = () => ({ selection: new Set(selection), walk, places: new Map<string, string>() });
  const edges: number[] = [];
  for (const root of editorSelectionRoots(graph, [...selection])) {
    const edge = places.get(chosen.at?.(root.id) ?? root.id) ?? firsts.get(root.id);
    if (edge !== undefined) edges.push(edge);
  }
  if (!edges.length) return unchanged();
  const [top, bottom] = [Math.min(...edges), Math.max(...edges)];
  if (!extend) {
    const target = order[direction === "up" ? top - 1 : bottom + 1];
    if (!target) return unchanged();
    return { ...chosenDrawn([target]), walk: { anchor: target.at, focus: target.at } };
  }
  const at = (place: string | undefined) => place === undefined ? -1 : places.get(place) ?? -1;
  let [anchor, focus] = [at(walk?.anchor), at(walk?.focus)];
  if (anchor < 0 || focus < 0) [anchor, focus] = direction === "up" ? [bottom, top] : [top, bottom];
  const parents = drawn.parents;
  const within = (index: number, outer: number) => {
    for (let parent = parents.get(order[index]!.at); parent; parent = parents.get(parent)) if (parent === order[outer]!.at) return true;
    return false;
  };
  let next: number;
  if (direction === "down") {
    next = focus + 1;
    while (next < order.length && within(next, focus)) next += 1;
  } else {
    next = focus - 1;
    if (focus > anchor) for (let outer = anchor; outer < next; outer += 1) if (within(next, outer)) { next = outer; break; }
  }
  if (next < 0 || next >= order.length) return unchanged();
  if (within(anchor, next)) anchor = next;
  const [from, to] = anchor < next ? [anchor, next] : [next, anchor];
  return { ...chosenDrawn(order.slice(from, to + 1)), walk: { anchor: order[anchor]!.at, focus: order[next]!.at } };
}

/**
 * Blocks the keyboard selects, in reading order: shown blocks other than
 * columns and table rows. A column list is one block of its own, before
 * the blocks in its columns.
 */
function selectableOrder(graph: ContentGraph, rootId: string | null) {
  return visibleOrder(graph, rootId).filter((block) => block.type === "column_list" || !STRUCTURAL_BLOCK_TYPES.has(block.type as never));
}

/**
 * The blocks from one to another in reading order, both ends taken, as a
 * Shift+press in another block chooses them from the caret's. The ends are
 * where they are drawn (occurrences, a block's
 * id where it stands itself), the order the page as drawn (drawnBlocks).
 * Empty when either is not shown here.
 */
export function spanBlockSelection(graph: ContentGraph, from: string, to: string, rootId: string | null = null, pageId = "") {
  const order = drawnBlocks(graph, rootId, pageId).filter(walkable);
  const start = order.findIndex(({ at }) => at === from), end = order.findIndex(({ at }) => at === to);
  if (start < 0 || end < 0) return { selection: new Set<string>(), places: new Map<string, string>() };
  return chosenDrawn(order.slice(Math.min(start, end), Math.max(start, end) + 1));
}

/** The last block of the page or of the block whose body this is. */
export function lastTopLevelBlock(graph: ContentGraph, rootId: string | null = null) {
  return editorBlockChildrenNow(graph, rootId).at(-1);
}

/** Cmd/Ctrl+A selects every block. */
export function allBlockSelection(graph: ContentGraph, rootId: string | null = null): Set<string> {
  return new Set(selectableOrder(graph, rootId).map((block) => block.id));
}

/** ⌘↑ and ⌘↓ select the first or last block (useBlockSelectionKeys); with `extend`, the selection reaches it. */
export function edgeBlockSelection(
  graph: ContentGraph, selection: ReadonlySet<string>, edge: "first" | "last", extend: boolean,
  rootId: string | null = null,
): Set<string> {
  const order = selectableOrder(graph, rootId);
  const target = edge === "first" ? 0 : order.length - 1;
  // A page with no block to choose: its first one too (↓ or ⌘↑ from nothing chosen on an empty page).
  if (!order.length) return new Set(selection);
  const indexes = order.flatMap((block, index) => selection.has(block.id) ? [index] : []);
  if (!extend || indexes.length === 0) return new Set([order[target]!.id]);
  const [from, to] = edge === "first" ? [0, Math.max(...indexes)] : [Math.min(...indexes), target];
  return new Set(order.slice(from, to + 1).map((block) => block.id));
}

function contentChange(graph: ContentGraph, changes: readonly [GraphBlock, Record<string, unknown>][]): EditorGraphChange | null {
  if (changes.length === 0) return null;
  let current = graph;
  const operations: GraphOperation[] = [];
  for (const [block, content] of changes) {
    const updated = updateEditorBlock(current, current.blocks.find((candidate) => candidate.id === block.id) ?? block, content);
    current = updated.graph;
    operations.push(...updated.operations);
  }
  return { graph: current, operations };
}

/**
 * Space and Cmd/Ctrl+Enter check the selected to-dos, or uncheck them when
 * all are checked, and open the selected toggles, or close them when all are
 * open; null when none is selected.
 */
export function blockStateChange(graph: ContentGraph, selection: ReadonlySet<string>): EditorGraphChange | null {
  const selected = graph.blocks.filter((block) => selection.has(block.id));
  const todos = selected.filter((block) => block.type === "to_do");
  const toggles = selected.filter((block) => TOGGLE_BLOCK_TYPES.has(block.type as never));
  const checked = todos.some((block) => block.content.checked !== true);
  const collapsed = toggles.some((block) => block.content.collapsed !== true);
  return contentChange(graph, [
    ...todos.map((block) => [block, { checked }] as [GraphBlock, Record<string, unknown>]),
    ...toggles.map((block) => [block, { collapsed }] as [GraphBlock, Record<string, unknown>]),
  ]);
}

/**
 * Left and Right close or open the selected toggles; null when none changes.
 * Left closes and Right opens whichever way the screen or the toggle's line
 * reads, unlike the arrows that step along a row: they keep their sides on
 * an Arabic screen, on an English line and on an Arabic one whose triangle
 * stands on the right and points left while closed.
 */
export function togglesCollapsedChange(graph: ContentGraph, selection: ReadonlySet<string>, collapsed: boolean): EditorGraphChange | null {
  return contentChange(graph, graph.blocks
    .filter((block) => selection.has(block.id) && TOGGLE_BLOCK_TYPES.has(block.type as never)
      && (block.content.collapsed === true) !== collapsed)
    .map((block) => [block, { collapsed }]));
}
