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
 * between two columns, which is the list's.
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
  const blocks = [...column.querySelectorAll<HTMLElement>("[data-block-id]")].filter((block) => block.parentElement?.closest("[data-block-id]") === list);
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
