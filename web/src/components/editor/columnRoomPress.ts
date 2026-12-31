import type { GraphBlock } from "@/contentGraph";
import { TOGGLE_BLOCK_TYPES } from "@/lib/blockSemantics";
import { afterSoftKeyboard } from "@/lib/softKeyboard";
import { editorBlockChildren } from "./editorBlockIndex";
import type { NativeEditorGraphAdapter } from "./editorRuntimeTypes";
import { focusEditable, focusEditableNextFrame, holdTypingForCaret } from "./focus";
import { heldBehindRow } from "./innerBlockWindows";
import styles from "./editorStyles.generated.module.css";

/**
 * A press in a column's room under its blocks, or in its list's frame under
 * the row of columns: the column it falls in; over the row (`top`), the first.
 */
export type ColumnRoomPress = { column: string; top?: true };

/** A column list's own columns, as drawn: a list in a column stands in that column too. */
export function ownColumns(list: HTMLElement) {
  return [...list.querySelectorAll<HTMLElement>("[data-native-column]")]
    .filter((column) => column.closest(`.${styles.blockGroup}`) === list);
}

/**
 * The column whose room under its blocks a press at `point` lands in, or
 * null. A list's columns stand only as tall as their blocks (NativeTiptap
 * .columns), so the room under a shorter column's blocks is the list's row
 * of columns itself: the press falls in the column whose width it is under.
 * So does a press in the list's own frame under the row (its 12px under the
 * columns) — the only room under a column whose last block is a list of
 * columns, which stands as tall as it — and one in the frame over the row,
 * which goes to the first column.
 * A press on a block in the column or on the gap's handle between two
 * columns is no press in a column's room.
 */
export function pressedColumnRoom(target: Element, point: { x: number; y: number }): ColumnRoomPress | null {
  const list = target.closest<HTMLElement>(`.${styles.blockGroup}`);
  if (list?.dataset.blockType !== "column_list") return null;
  const columns = ownColumns(list);
  const row = columns[0]?.parentElement?.parentElement;
  if (!row) return null;
  if (!row.contains(target)) return pressedListFrame(row, columns, point);
  // Stacked, a phone's, the press under one falls in the last above it.
  const inside = target.closest<HTMLElement>("[data-native-column]");
  const column = inside && columns.includes(inside) ? inside : columns.filter((candidate) => {
    const box = candidate.getBoundingClientRect();
    return box.left <= point.x && point.x <= box.right && box.top <= point.y;
  }).at(-1);
  const id = columnId(column);
  if (!column || !id) return null;
  // Under its blocks only: its last block's foot, a nested block's too.
  const blocks = [...column.querySelectorAll<HTMLElement>(`.${styles.blockGroup}`)]
    .filter((block) => block.closest("[data-native-column]") === column);
  const foot = blocks.reduce((bottom, block) => Math.max(bottom, block.getBoundingClientRect().bottom), column.getBoundingClientRect().top);
  return point.y >= foot ? { column: id } : null;
}

const columnId = (column: HTMLElement | undefined) => column?.querySelector<HTMLElement>("[data-column-id]")?.dataset.columnId;

/**
 * A press in a list's frame over or under its row of columns, within the
 * row's width: under it, the column whose width it is under (the last of a
 * phone's stacked columns); over it, the first column, whichever it is over.
 */
function pressedListFrame(row: HTMLElement, columns: readonly HTMLElement[], point: { x: number; y: number }): ColumnRoomPress | null {
  const box = row.getBoundingClientRect();
  if (point.x < box.left || point.x > box.right || point.y >= box.top && point.y <= box.bottom) return null;
  const top = point.y < box.top;
  const column = top ? columns[0] : columns.filter((candidate) => {
    const place = candidate.getBoundingClientRect();
    return place.left <= point.x && point.x <= place.right;
  }).at(-1);
  const id = columnId(column);
  if (!column || !id) return null;
  if (!top) return { column: id };
  // Over the row only where the column starts with a line of words: what
  // else stands first keeps the press the list's.
  const first = [...column.querySelectorAll<HTMLElement>(`.${styles.blockGroup}`)].find((block) => block.closest("[data-native-column]") === column);
  const words = first?.querySelector("[data-rt-editable]");
  return words && words.closest(`.${styles.blockGroup}`) === first ? { column: id, top: true } : null;
}

/**
 * A press in a column's room under its blocks puts the caret at the
 * column's end (a letter typed after it going there):
 * in the column's last line when it is an empty paragraph, else in a new
 * empty paragraph made after its last block — a line with words, a picture,
 * a database alike — and never a choice of the whole list, which it was:
 * what was typed next went nowhere. The gap between two columns chooses the
 * list (NativeTiptapColumnView).
 */
export function pressColumnRoom(adapter: NativeEditorGraphAdapter, { column, top }: ColumnRoomPress, finger: boolean) {
  // Over the row, the caret goes to the start of the list's first line.
  const first = top ? editorBlockChildren(adapter.graph, column)[0] : undefined;
  if (first) {
    if (finger) afterSoftKeyboard(() => focusEditable(first.id, "start"));
    return finger || focusEditable(first.id, "start");
  }
  const last = columnEnd(adapter, column);
  if (last && emptyParagraph(adapter, last)) return focusEditable(last.id, "end");
  return caretToNewLine(last ? adapter.insertAfter(last.id, "paragraph") : adapter.insertChild(column, "paragraph", {}, null), finger);
}

/**
 * The block a column's end follows: its last block, or, where that holds
 * blocks drawn under it — an open toggle, a quote, a list item, a to-do or a
 * line with lines nested in it — the last block inside it, as far in as they
 * go: the room under the column is drawn as theirs, so the new line goes on
 * in them, not out at the column's own level. A callout's box, a closed
 * toggle and a block whose lines stand behind a row keep the line after them.
 */
function columnEnd(adapter: NativeEditorGraphAdapter, column: string) {
  let last = editorBlockChildren(adapter.graph, column).at(-1);
  while (last && endsInside(last) && !heldBehindRow(last.id)) {
    const inner: GraphBlock | undefined = editorBlockChildren(adapter.graph, last.id).at(-1);
    if (!inner) break;
    last = inner;
  }
  return last;
}

const NESTING_TYPES: ReadonlySet<string> = new Set(["paragraph", "bulleted_list_item", "numbered_list_item", "to_do", "quote"]);
const endsInside = (block: GraphBlock) => NESTING_TYPES.has(block.type)
  || TOGGLE_BLOCK_TYPES.has(block.type as never) && block.content.collapsed !== true;

const emptyParagraph = (adapter: NativeEditorGraphAdapter, block: GraphBlock) =>
  block.type === "paragraph" && !adapter.text(block) && editorBlockChildren(adapter.graph, block.id).length === 0;

/**
 * The caret to a line just made by a press. It has no caret until the page
 * draws it: what is typed before then waits for it (2026-11-05: on a busy
 * page the first letters, or the whole first line, went nowhere). After a
 * finger's tap it waits for the keyboard as well, which the tap raises for
 * what holds the typing: on a phone a caret moved before the keyboard is up
 * lets it go (2026-11-09: the new line had its caret and the tools, but no
 * keyboard).
 */
export function caretToNewLine(created: GraphBlock | null, finger: boolean) {
  if (!created) return false;
  holdTypingForCaret();
  if (finger) afterSoftKeyboard(() => focusEditable(created.id, "start"));
  else focusEditableNextFrame(created.id, "start");
  return true;
}
