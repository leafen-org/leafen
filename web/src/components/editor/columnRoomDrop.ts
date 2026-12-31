import { readsRightToLeft } from "@/lib/readingDirection";
import type { DropTarget } from "./editorDropTarget";
import { ownColumns } from "./columnRoomPress";

/**
 * Where something let go in a column's own room lands. A list's columns stand
 * only as tall as their blocks, so the room under a shorter one's is the
 * list's; it is the column's all the same, down to the list's end, as a press
 * there is (columnRoomPress.ts): what is let go within the column's width
 * goes after its last block, or, in the list's frame over the columns, before
 * its first. A column with no blocks takes it as its first.
 *
 * `moving` are the blocks dragged, which their place is found without (none
 * where they are copied, which leaves them there); null
 * where they already stand there, so there is nowhere to go, and undefined
 * where the pointer is in no column's room: over a block, or in the gap
 * between two columns (columnGap).
 */
export function columnRoomDrop(list: HTMLElement, x: number, y: number, moving: ReadonlySet<string> = new Set()): DropTarget | null | undefined {
  const across = ownColumns(list).filter((candidate) => {
    const box = candidate.getBoundingClientRect();
    return box.left <= x && x <= box.right;
  });
  // Stacked, a phone's, the room under one is the last above it.
  const column = across.filter((candidate) => candidate.getBoundingClientRect().top <= y).at(-1) ?? across[0];
  const columnElement = column?.querySelector<HTMLElement>("[data-column-id]"), columnId = columnElement?.dataset.columnId;
  if (!column || !columnElement || !columnId) return undefined;
  const blocks = columnBlocks(list, column);
  const inside: DropTarget = { id: columnId, mode: "inside", rect: columnElement.getBoundingClientRect() };
  if (!blocks.length) return inside;
  const first = blocks[0].getBoundingClientRect(), last = blocks[blocks.length - 1].getBoundingClientRect();
  const under = y >= last.bottom;
  if (!under && y >= first.top) return undefined;
  const moves = (block: HTMLElement) => moving.has(block.dataset.blockId ?? "");
  const stays = blocks.filter((block) => !moves(block)), gone = blocks.length - stays.length;
  // The blocks dragged are this column's end, or its start, already.
  if (gone > 0 && gone === moving.size && (under ? blocks.slice(stays.length) : blocks.slice(0, gone)).every(moves)) return null;
  const beside = under ? stays.at(-1) : stays[0], id = beside?.dataset.blockId;
  return id ? { id, mode: under ? "after" : "before", rect: under ? last : first } : inside;
}

/** The blocks right in a list's column, as drawn. */
function columnBlocks(list: HTMLElement, column: HTMLElement) {
  return [...column.querySelectorAll<HTMLElement>("[data-block-id]")].filter((block) => block.parentElement?.closest("[data-block-id]") === list);
}

// How far before a column's blocks the gap is still theirs, as the room before any block is (editorDropTarget LEFT_STRIP).
const GAP_STRIP = 30;

/**
 * The gap between two columns a pointer at `x` is in, or null: the column
 * after it as the page reads, and whether the pointer is by that one's
 * blocks, within 30px of them, where it is over the line at that height
 * (`inside`, a point across that column), or nearer the column before, where
 * what is let go makes a column between the two (gapColumnDrop). Stacked, a
 * phone's columns have none.
 */
export function columnGap(list: HTMLElement, x: number) {
  const columns = ownColumns(list), boxes = columns.map((column) => column.getBoundingClientRect());
  const right = boxes.findIndex((box, index) => index > 0 && boxes[index - 1].right <= x && x <= box.left);
  if (right < 1) return null;
  const rtl = readsRightToLeft(list), later = rtl ? right - 1 : right, box = boxes[later];
  return { columns: [columns[right - 1], columns[right]], column: columns[later], side: rtl ? "right" as const : "left" as const,
    by: rtl ? x <= box.right + GAP_STRIP : x >= box.left - GAP_STRIP, inside: (box.left + box.right) / 2 };
}

/**
 * A new column in a gap, its line down the whole list beside the column after
 * the gap. None (null) for blocks that are all of a column beside it: they
 * stand there already.
 */
export function gapColumnDrop(list: HTMLElement, gap: NonNullable<ReturnType<typeof columnGap>>, moving: ReadonlySet<string>): DropTarget | null {
  const id = gap.column.querySelector<HTMLElement>("[data-column-id]")?.dataset.columnId;
  const all = (column: HTMLElement) => {
    const blocks = columnBlocks(list, column);
    return blocks.length > 0 && blocks.length === moving.size && blocks.every((block) => moving.has(block.dataset.blockId ?? ""));
  };
  if (!id || gap.columns.some(all)) return null;
  const { left, width } = gap.column.getBoundingClientRect(), { top, height } = list.getBoundingClientRect();
  return { id, mode: gap.side, rect: new DOMRect(left, top, width, height) };
}
