import type { ContentGraph } from "@/contentGraph";
import { keptOutOfSyncedBlocks, TAKES_FIRST_CHILD_BLOCK_TYPES, TOGGLE_BLOCK_TYPES } from "@/lib/blockSemantics";
import { blockLine, takesDroppedChildren, type BlockDrop } from "./blockDropModel";
import { editorBlockChildren, editorSelectionRoots } from "./editorGraphModel";
import { syncedBlockKeepingOut } from "./syncedBlockModel";
import { readsRightToLeft } from "@/lib/readingDirection";
import { columnGap, columnRoomDrop, gapColumnDrop } from "./columnRoomDrop";

// Where the blocks land, the line or tint that shows it, and the block they
// land inside, which tints faintly.
export type DropTarget = BlockDrop & { rect: DOMRect; line?: { left: number; right: number; top: number }; parent?: DOMRect };

// How far left of a block a drag is still over it:
// further out, to the page's edge, it makes columns with it.
const LEFT_STRIP = 30;

// The page's sides as it reads: where it reads from the right its blocks'
// handles, gutter and text start stand on their right. `before(x, edge)`: x
// is on the start side of the edge. Columns stand from the left whichever
// way it reads (NativeTiptapChildrenView), so a drop beside a block makes
// its column on the screen's side the pointer is on: "left" before the
// block, "right" after it.
function sides(root: Element) {
  const rtl = readsRightToLeft(root);
  return {
    start: (rect: { left: number; right: number }) => rtl ? rect.right : rect.left,
    end: (rect: { left: number; right: number }) => rtl ? rect.left : rect.right,
    before: (x: number, edge: number) => rtl ? x > edge : x < edge,
    out: (edge: number, by: number) => rtl ? edge + by : edge - by,
    startMode: (rtl ? "right" : "left") as "left" | "right",
    endMode: (rtl ? "left" : "right") as "left" | "right",
    rtl,
  };
}

// The blocks something can land beside: all but a table's rows, which stand in the table alone and hold only words.
const LANDED_BESIDE = "[data-block-id]:not([data-table-row-id])";

/**
 * The block a drag over this element is over: over a table's cell, the table.
 * Its row had the line and could take neither blocks nor files: a drop
 * moved nothing, and a file's was refused.
 */
export function blockDraggedOver(target: Element | null | undefined) {
  return target?.closest<HTMLElement>(LANDED_BESIDE) ?? null;
}

/**
 * The block across a height nearest a pointer out in the page's margin, the
 * deepest of those as near: beside columns, the first column's block on the
 * left and the last one's on the right.
 */
function blockBeside(root: HTMLElement, x: number, y: number) {
  let nearest: HTMLElement | null = null;
  let nearestDistance = Number.POSITIVE_INFINITY;
  for (const element of root.querySelectorAll<HTMLElement>(LANDED_BESIDE)) {
    const rect = element.getBoundingClientRect();
    if (rect.height <= 0 || y < rect.top || y > rect.bottom) continue;
    const distance = x < rect.left ? rect.left - x : x > rect.right ? x - rect.right : 0;
    if (distance <= nearestDistance) {
      nearest = element;
      nearestDistance = distance;
    }
  }
  return nearest;
}

/**
 * Left of the block pointed at, in its gutter, the pointer is as out in the margin: a block's handles stand there, in the
 * gap between two columns too, and the block dragged keeps its own shown.
 */
function inGutterOf(block: HTMLElement, x: number) {
  const side = sides(block);
  return side.before(x, side.start(block.getBoundingClientRect()));
}

/** A block's own line: its text, without the blocks inside it. */
function ownLine(block: HTMLElement) {
  return [...block.querySelectorAll<HTMLElement>(".node-nativeText")].find((node) => node.closest("[data-block-id]") === block) ?? null;
}

/** The blocks right inside a block, as drawn. */
function ownChildBlocks(block: HTMLElement) {
  return [...block.querySelectorAll<HTMLElement>("[data-block-id]")].filter((node) => node.parentElement?.closest("[data-block-id]") === block);
}

/** The block a block stands in, when it is one that takes blocks (a column's isn't tinted). */
function holderOf(root: HTMLElement, block: HTMLElement) {
  const holder = block.parentElement?.closest<HTMLElement>("[data-block-id]");
  if (!holder || !root.contains(holder) || !takesDroppedChildren(holder.dataset.blockType ?? "") || holder.dataset.blockType === "column") return undefined;
  return holder.getBoundingClientRect();
}

/** Where a line's own text starts: blocks inside it stand from there. */
function textStart(line: HTMLElement) {
  return sides(line).start((line.querySelector<HTMLElement>("[data-rt-editable]") ?? line).getBoundingClientRect());
}

/** The line where a block inside a block would stand: from the text's start to 6px short of the block's end. */
function insideLine(line: HTMLElement, rect: DOMRect, top: number) {
  const side = sides(line), at = textStart(line), short = side.rtl ? rect.left + 6 : rect.right - 6;
  return { left: Math.min(at, short), right: Math.max(at, short), top };
}

// Blocks whose inside ends with their box: under it, a drop goes after them however far in the pointer is.
const ENDS_WITH_ITS_BOX = new Set<string>([...TOGGLE_BLOCK_TYPES, "callout", "quote"]);

/** The last block inside a block, where the pointer is under it, in the block's own foot: a callout's padding, an open toggle's last pixels. */
function lastOverFoot(block: HTMLElement, y: number) {
  const last = takesDroppedChildren(block.dataset.blockType ?? "") ? ownChildBlocks(block).at(-1) : undefined;
  return last && y >= last.getBoundingClientRect().bottom ? last : null;
}

/**
 * The place right after a block, as deep as the pointer reaches: right of
 * the start of the text of a block that
 * takes blocks, the place is inside it — its first block when it holds none
 * (a line of text only when it already holds some), else after its last one,
 * looked at the same way; left of it, or under a box (ENDS_WITH_ITS_BOX),
 * after the block.
 */
function placeAfter(root: HTMLElement, graph: ContentGraph, block: HTMLElement, x: number, y: number): DropTarget | null {
  const id = block.dataset.blockId;
  if (!id) return null;
  const rect = block.getBoundingClientRect(), type = block.dataset.blockType ?? "";
  const after: DropTarget = { id, mode: "after", rect, parent: holderOf(root, block) };
  if (ENDS_WITH_ITS_BOX.has(type) && y >= rect.bottom) return after;
  const line = ownLine(block);
  const collapsed = TOGGLE_BLOCK_TYPES.has(type as never) && graph.blocks.find((candidate) => candidate.id === id)?.content.collapsed === true;
  if (!line || collapsed || !takesDroppedChildren(type) || sides(root).before(x, textStart(line))) return after;
  const last = ownChildBlocks(block).at(-1);
  if (last) return placeAfter(root, graph, last, x, y) ?? after;
  if (!TAKES_FIRST_CHILD_BLOCK_TYPES.has(type as never)) return after;
  const own = line.getBoundingClientRect();
  return { id, mode: "start", rect, line: insideLine(line, rect, own.bottom - 2), parent: rect };
}

/**
 * Where the blocks dragged (blockIds) land over this element:
 * where the pointer is (pointedDropTarget), or beside a synced block for a
 * synced block it would stand in (besideSyncedBlock).
 */
export function dropTargetAt(
  root: HTMLElement, graph: ContentGraph, target: EventTarget | null, x: number, y: number, blockIds: readonly string[] = [], copies = false,
): DropTarget | null {
  // Blocks copied stay where they are, so a column's end is a place for them there too (columnRoomDrop).
  const pointed = pointedDropTarget(root, graph, target, x, y, copies ? [] : blockIds);
  const drop = pointed && blockIds.length > 0 ? besideOwnPlace(root, graph, pointed, blockIds, x) : pointed;
  return drop && blockIds.length > 0 ? besideSyncedBlock(root, graph, drop, blockIds, y) : drop;
}

// How far in from a picture's sides a drag at the dragged blocks' own place
// makes columns with it.
const OWN_PLACE_SIDE = 200;

/**
 * Before the block right after the blocks dragged is where they already
 * stand, so another place is offered there: beside a
 * picture, within 200px of its sides, columns with it, and none between; a
 * block that takes blocks (a list item) takes them as its first, a callout
 * with no words of its own before the first it holds.
 */
function besideOwnPlace(root: HTMLElement, graph: ContentGraph, drop: DropTarget, blockIds: readonly string[], x: number): DropTarget | null {
  if (drop.mode !== "before") return drop;
  const block = graph.blocks.find((candidate) => candidate.id === drop.id);
  if (!block) return drop;
  const siblings = editorBlockChildren(graph, block.parentId ?? null);
  const before = siblings[siblings.findIndex((candidate) => candidate.id === block.id) - 1];
  if (!before || !editorSelectionRoots(graph, blockIds).some((root) => root.id === before.id)) return drop;
  const element = root.querySelector<HTMLElement>(`[data-block-id="${CSS.escape(block.id)}"]`);
  if (!element) return drop;
  const rect = element.getBoundingClientRect(), side = sides(root);
  if (block.type === "image") {
    const reach = Math.min(OWN_PLACE_SIDE, rect.width / 2);
    if (Math.abs(x - side.start(rect)) <= reach) return { id: block.id, mode: side.startMode, rect };
    if (Math.abs(side.end(rect) - x) <= reach) return { id: block.id, mode: side.endMode, rect };
    return null;
  }
  const line = ownLine(element), first = !line && block.type === "callout" ? ownChildBlocks(element)[0] : undefined;
  if (first?.dataset.blockId) return { id: first.dataset.blockId, mode: "before", rect: first.getBoundingClientRect(), parent: rect };
  const collapsed = TOGGLE_BLOCK_TYPES.has(block.type as never) && block.content.collapsed === true;
  if (!line || collapsed || !TAKES_FIRST_CHILD_BLOCK_TYPES.has(block.type as never)) return drop;
  return { id: block.id, mode: "start", rect, line: insideLine(line, rect, line.getBoundingClientRect().bottom - 2), parent: rect };
}

/**
 * A synced block dragged where it would stand inside a synced block, at any
 * depth, has no place there (
 * keptOutOfSyncedBlocks): out past the edges it goes into columns with the
 * outermost one, and over it before it, or, nearer the end of the block after
 * it, after that block (the line then stands there, and a drop puts it
 * there). None where that synced block isn't drawn here, as in an editor
 * showing one's content; a block dropped into itself is left to the drop.
 */
function besideSyncedBlock(root: HTMLElement, graph: ContentGraph, drop: DropTarget, blockIds: readonly string[], y: number): DropTarget | null {
  const dragged = new Set(blockIds);
  if (!graph.blocks.some((block) => dragged.has(block.id) && keptOutOfSyncedBlocks(block.type))) return drop;
  const roots = editorSelectionRoots(graph, blockIds);
  const holderId = drop.mode === "inside" || drop.mode === "start" ? drop.id : graph.blocks.find((block) => block.id === drop.id)?.parentId ?? null;
  const outer = syncedBlockKeepingOut(graph, holderId, roots.map((block) => block.type));
  if (!outer) return drop;
  const line = blockLine(graph, outer.id);
  if (roots.some((block) => line.has(block.id))) return drop;
  const element = (id: string) => root.querySelector<HTMLElement>(`[data-block-id="${CSS.escape(id)}"]`);
  const outerElement = element(outer.id);
  if (!outerElement) return null;
  const rect = outerElement.getBoundingClientRect();
  if (drop.mode === "left" || drop.mode === "right") return { id: outer.id, mode: drop.mode, rect };
  const moving = new Set(roots.map((block) => block.id));
  const siblings = editorBlockChildren(graph, outer.parentId).filter((block) => !moving.has(block.id));
  const next = siblings[siblings.findIndex((block) => block.id === outer.id) + 1];
  const nextElement = next ? element(next.id) : null;
  const box = nextElement?.getBoundingClientRect();
  if (next && nextElement && box && y > (rect.top + box.bottom) / 2) {
    return { id: next.id, mode: "after", rect: box, parent: holderOf(root, nextElement) };
  }
  return { id: outer.id, mode: "before", rect, parent: holderOf(root, outerElement) };
}

// How far in from a PDF's sides a drag over its frame makes columns with it,
// and how far inside the block its frame starts and ends.
const PDF_SIDE = 199;
const PDF_FRAME_INSET = 4;

/**
 * Over a PDF's or an embed's frame, covered while blocks are dragged: a
 * PDF's frame makes columns with it within
 * 199px of its sides and has no place between them; an embed's upper half
 * goes before it and its lower half makes columns on the side of the
 * column's middle it is on. Undefined for any other block or place.
 */
function frameDropTarget(
  side: ReturnType<typeof sides>, type: string, rect: DOMRect, x: number, y: number, halves: () => DropTarget,
): DropTarget | null | undefined {
  const id = halves().id;
  if (type === "pdf" && y >= rect.top + PDF_FRAME_INSET && y <= rect.bottom - PDF_FRAME_INSET) {
    const reach = Math.min(PDF_SIDE, rect.width / 2);
    if (Math.abs(x - side.start(rect)) <= reach) return { id, mode: side.startMode, rect };
    if (Math.abs(side.end(rect) - x) <= reach) return { id, mode: side.endMode, rect };
    return null;
  }
  if (type === "embed") {
    if (y - rect.top <= rect.height / 2) return halves();
    return { id, mode: x < (rect.left + rect.right) / 2 ? "left" : "right", rect };
  }
  return undefined;
}

/**
 * What a drag over a column list, and no block in it, is over: a place of the
 * list's own — in a column's room (columnRoomDrop), or a new column in the
 * gap between two (gapColumnDrop) — or, in the gap by the column after it,
 * the block at that height there. Null where it is over neither.
 */
function overColumnList(list: HTMLElement, x: number, y: number, moving: ReadonlySet<string>): { drop: DropTarget | null } | { over: HTMLElement } | null {
  const room = columnRoomDrop(list, x, y, moving);
  if (room !== undefined) return { drop: room };
  const gap = columnGap(list, x);
  if (!gap) return null;
  if (!gap.by) return { drop: gapColumnDrop(list, gap, moving) };
  const beside = columnRoomDrop(list, gap.inside, y, moving);
  if (beside !== undefined) return { drop: beside };
  const over = blockBeside(gap.column, x, y);
  return over ? { over } : null;
}

/**
 * Where blocks dragged over this element land: more than 30px left of a
 * block, or anywhere
 * right of it, makes columns with it, out to the page's edges, whatever the
 * block; nearer its left edge goes before or after the whole block, by which
 * half it is beside. Over a column's empty space, down to the end of its list,
 * goes at the column's end, and between two columns in one of its own
 * (overColumnList); over a
 * block's own line, its upper half goes in the place after the block before
 * it (placeAfter: inside that block when the pointer is right of its text's
 * start) or else before the block, and its lower half into it first, when it
 * takes blocks even empty (TAKES_FIRST_CHILD_BLOCK_TYPES) or, a line of text,
 * already holds some, and the pointer is right of its text's start, or else
 * after it; in the foot of a block under the blocks it holds goes after the
 * last of them (lastOverFoot); over the middle of a closed toggle goes in it last; over a PDF's
 * or an embed's frame, as its frame takes it (frameDropTarget); anywhere else
 * goes before or after the block, by which half it is over, its middle
 * before. Inside a block that takes blocks, that block tints faintly. A
 * drawing pointed at — an icon, a database row's page mark — is pointed at
 * as the block it is in: before, a drag let go over one landed nowhere.
 */
function pointedDropTarget(
  root: HTMLElement, graph: ContentGraph, target: EventTarget | null, x: number, y: number, moving: readonly string[],
): DropTarget | null {
  if (!(target instanceof Element)) return null;
  const side = sides(root);
  let blockElement = blockDraggedOver(target);
  if (!blockElement || inGutterOf(blockElement, x)) blockElement = blockBeside(root, x, y);
  if (blockElement?.dataset.blockType === "column_list") {
    const found = overColumnList(blockElement, x, y, new Set(editorSelectionRoots(graph, moving).map((block) => block.id)));
    if (found && "drop" in found) return found.drop;
    if (found) blockElement = found.over;
  }
  const columnElement = target.closest<HTMLElement>("[data-column-id]");
  if (columnElement?.dataset.columnId && (!blockElement || blockElement.contains(columnElement))) {
    return { id: columnElement.dataset.columnId, mode: "inside", rect: columnElement.getBoundingClientRect() };
  }
  const id = blockElement?.dataset.blockId;
  if (!blockElement || !id) return null;
  const rect = blockElement.getBoundingClientRect();
  const type = blockElement.dataset.blockType ?? "";
  // Columns are not nested, so a column list only takes blocks before or after it.
  // "left" and "right" are before and after it, the columns laid from the left.
  if (type !== "column_list") {
    if (side.before(x, side.out(side.start(rect), LEFT_STRIP))) return { id, mode: side.startMode, rect };
    if (side.before(side.end(rect), x)) return { id, mode: side.endMode, rect };
  }
  const parent = holderOf(root, blockElement);
  // Its upper half, to its middle, is before it.
  const halves = (): DropTarget => ({ id, mode: y - rect.top <= rect.height / 2 ? "before" : "after", rect, parent });
  // Just left of a synced block, beside it or the blocks in it, is no place.
  const synced = blockElement.closest<HTMLElement>('[data-block-type="synced_block"]');
  if (synced && root.contains(synced) && side.before(x, side.start(synced.getBoundingClientRect()))) return null;
  const framed = frameDropTarget(side, type, rect, x, y, halves);
  if (framed !== undefined) return framed;
  // Just left of the block, it goes before or after the whole block.
  if (side.before(x, side.start(rect)) || !takesDroppedChildren(type)) return halves();
  if (TOGGLE_BLOCK_TYPES.has(type as never) && graph.blocks.find((block) => block.id === id)?.content.collapsed === true) {
    const offset = y - rect.top;
    if (offset >= rect.height * 0.28 && offset <= rect.height * 0.72) return { id, mode: "inside", rect };
    return halves();
  }
  const last = lastOverFoot(blockElement, y);
  if (last) return placeAfter(root, graph, last, x, y);
  const line = ownLine(blockElement);
  if (!line) return halves();
  const own = line.getBoundingClientRect();
  const holds = editorBlockChildren(graph, id).length > 0;
  if (x >= own.left && x <= own.right && y <= own.bottom) {
    if (y <= own.top + own.height / 2) {
      const siblings = editorBlockChildren(graph, graph.blocks.find((block) => block.id === id)?.parentId ?? null);
      const before = siblings[siblings.findIndex((block) => block.id === id) - 1];
      const beforeElement = before ? root.querySelector<HTMLElement>(`[data-block-id="${CSS.escape(before.id)}"]`) : null;
      const placed = beforeElement ? placeAfter(root, graph, beforeElement, x, y) : null;
      // Reaching inside the block before, it goes there; else before this one.
      if (placed && !(placed.mode === "after" && placed.id === before?.id)) return placed;
      return { id, mode: "before", rect, parent };
    }
    // Holding none yet, it goes inside only right of the text's start.
    if (!holds && (!TAKES_FIRST_CHILD_BLOCK_TYPES.has(type as never) || side.before(x, textStart(line)))) return { id, mode: "after", rect, parent };
    // The line runs where a block inside it stands: from the text's start to 6px short of the block's end.
    return { id, mode: "start", rect, line: insideLine(line, rect, own.bottom - 2), parent: rect };
  }
  // In the margin beside the blocks inside it: before or after the one there.
  if (holds && y > own.bottom) {
    const beside = ownChildBlocks(blockElement).find((child) => {
      const box = child.getBoundingClientRect();
      return box.top <= y && y <= box.bottom;
    });
    const childId = beside?.dataset.blockId;
    if (beside && childId) {
      const box = beside.getBoundingClientRect();
      return { id: childId, mode: y - box.top <= box.height / 2 ? "before" : "after", rect: box, parent: rect };
    }
  }
  return halves();
}

/**
 * Where files let go over a block land: before it over its upper half, after
 * it from its middle down (on a 40px line of text, 1–19px down before, 20–39
 * after). A block holding blocks is halved over its own line alone.
 */
function fileDropMode(block: HTMLElement, y: number): "before" | "after" {
  const rect = block.getBoundingClientRect(), line = ownChildBlocks(block).length ? ownLine(block) : null;
  const bottom = line ? line.getBoundingClientRect().bottom : rect.bottom;
  return y < (rect.top + bottom) / 2 ? "before" : "after";
}

/**
 * Where files dragged over a block land: before or after it (fileDropMode);
 * where dragged blocks do in a column's room, between two columns and in the
 * foot of a block that holds blocks.
 */
export function fileDropTarget(root: HTMLElement, pointed: HTMLElement, x: number, y: number): DropTarget | null {
  const element = inGutterOf(pointed, x) ? blockBeside(root, x, y) ?? pointed : pointed;
  const found = element.dataset.blockType === "column_list" ? overColumnList(element, x, y, new Set()) : null;
  if (found && "drop" in found) return found.drop;
  const over = found?.over ?? element, last = lastOverFoot(over, y), block = last ?? over, id = block.dataset.blockId;
  return id ? { id, mode: last ? "after" : fileDropMode(over, y), rect: block.getBoundingClientRect() } : null;
}

// A 4px line across the block, or down beside it; a block taking blocks inside tints whole.
export function indicatorStyle(target: DropTarget) {
  const { rect } = target;
  if (target.mode === "left" || target.mode === "right") {
    // On the side the new column stands, the columns laid from the left.
    const onLeft = target.mode === "left";
    return { position: "fixed" as const, left: onLeft ? rect.left - 8 : rect.right + 4, top: rect.top, width: 4, height: rect.height };
  }
  if (target.mode === "inside") return { position: "fixed" as const, left: rect.left, top: rect.top, width: rect.width, height: rect.height, opacity: 0.35 };
  if (target.line) return { position: "fixed" as const, left: target.line.left, top: target.line.top, width: target.line.right - target.line.left, height: 4 };
  const top = target.mode === "before" ? rect.top - 2 : rect.bottom - 2;
  return { position: "fixed" as const, left: rect.left, top, width: rect.width, height: 4 };
}

// The block the blocks land inside: a faint blue 2px inside its edge.
export function holderStyle(rect: DOMRect) {
  return { position: "fixed" as const, left: rect.left + 2, top: rect.top + 2, width: rect.width - 4, height: rect.height - 4,
    background: "rgba(35, 131, 226, 0.07)", zIndex: 3, pointerEvents: "none" as const };
}
