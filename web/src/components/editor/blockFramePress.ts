import { graphLeafBlockTypes } from "@/contentGraphWire.generated";
import { caretInMarginOf } from "./caretBesideLine";
import { requestEditorBlockSelection } from "./editorCommands";
import { focusEditable, getEditable } from "./focus";
import { dropTextRangeIn } from "./editorScope";
import styles from "./editorStyles.generated.module.css";

type Point = { x: number; y: number };

/**
 * A press beside a block, off its own box, that is the page's: in a simple
 * table's frame or the room over its grid, or beside a framed block — an
 * embed's room beside its frame, the page's margin at a picture's height —
 * whose caret goes before or after it (`way`).
 */
export type FrameRoomPress = { block: HTMLElement; over: boolean; way?: "before" | "after" };

/** An editor's own lines as drawn: its text and code fields, not a nested editor's, not a closed toggle's. */
export function shownEditorLines(root: HTMLElement | null) {
  return [...root?.querySelectorAll<HTMLElement>(".node-nativeText, .node-nativeCode") ?? []]
    .filter((field) => field.closest("[data-editor-drop-layer]") === root && !field.querySelector(".node-nativeText, .node-nativeCode"))
    .map((field) => ({ field, rect: field.getBoundingClientRect() }))
    .filter(({ rect }) => rect.height > 0);
}

// A simple table is its own block — the grid, 8px of room over it and 24px
// under it, where its "+" bar stands — inside an 8px frame that runs across
// the page's whole width.
const TABLE_ROOM_ABOVE = 8;
const TABLE_ROOM_BELOW = 24;

/** Where `y` falls in `block`, a simple table drawn with rows: its frame, the room over its grid, or neither. */
function tableRoomAt(block: HTMLElement, y: number): FrameRoomPress | null {
  const rows = [...block.querySelectorAll<HTMLElement>("[data-table-row-id]")].map((row) => row.getBoundingClientRect()).filter((row) => row.height > 0);
  const box = block.getBoundingClientRect();
  if (!rows.length || y < box.top || y > box.bottom) return null;
  const top = rows[0].top, bottom = rows[rows.length - 1].bottom;
  if (y < top - TABLE_ROOM_ABOVE || y > bottom + TABLE_ROOM_BELOW) return { block, over: false };
  return y < top ? { block, over: true } : null;
}

// The blocks a press beside, off their own box, is no press on — a frame
// with nothing to type in, drawn already, not an empty row. An embed is a
// block only as wide as its frame; a picture's, a player's and a bookmark's
// is its row's whole width, so a press beside a picture in its row chooses
// it. Off that box — beside a narrower embed's frame, under the handles in
// their column, in the page's margin at its height — the press on the page
// or in a column puts the caret before or after the block by the side it is
// on, and in a block, a toggle's, is that block's press, which chooses it.
// A divider, an equation and a sub-page's line are such blocks in the page's
// margin and beside their handles. A file row takes no such press: a letter
// typed after one from either margin goes nowhere.
const FRAMED_BLOCKS = new Set(["embed", "image", "video", "bookmark", "divider", "equation", "child_page"]);

/** A framed block's own box: an embed's frame when narrower than its row, else the block's; null for any other block. */
function framedBox(block: HTMLElement) {
  if (!FRAMED_BLOCKS.has(block.dataset.blockType ?? "") || block.querySelector("[data-block-empty]")) return null;
  if (block.dataset.blockType !== "embed") return block.getBoundingClientRect();
  const frame = [...block.querySelectorAll<HTMLElement>(`figure.${styles.embedBlock}`)].find((figure) => figure.closest(`.${styles.blockGroup}`) === block);
  const row = frame?.parentElement?.getBoundingClientRect(), own = frame?.getBoundingClientRect();
  if (!row || !own || own.width <= 0) return null;
  return own.width < row.width - 1 ? own : block.getBoundingClientRect();
}

// The column a block's "+ ⋮⋮" stand in, off the two: between them and the
// block's words, and under them. It lies beside the block, not in it, and is
// drawn there only for the handles to stay as the pointer crosses to them. It
// reaches the block's row, though, 6px into the block's own box: of a block
// with no words of its own — a picture, an equation, a file's row, a divider —
// a press there is the block's, as at its box's other edges. A line's words
// start at its row, and the room before them stays the margin's.
const WITH_THEIR_OWN = new Set(["code", "inline_database", "table_row"]);
const WORDLESS_BLOCKS: ReadonlySet<string> = new Set(graphLeafBlockTypes.filter((type) => !WITH_THEIR_OWN.has(type)));
function besideHandles(target: Element, x: number) {
  if (!target.classList.contains(styles.gutter)) return false;
  const block = target.closest<HTMLElement>(`.${styles.blockGroup}`);
  if (!block || !WORDLESS_BLOCKS.has(block.dataset.blockType ?? "")) return true;
  const box = framedBox(block) ?? block.getBoundingClientRect();
  return x < box.left || x > box.right;
}

/** The block a press beside `block`'s box is a press on: the block it stands in, or null when that is the page or its columns. */
function blockAroundFrame(block: HTMLElement): HTMLElement | null {
  const outer = outerBlock(block);
  return outer?.dataset.blockType === "column_list" ? null : outer;
}

function outerBlock(block: HTMLElement) {
  const outer = block.parentElement?.closest<HTMLElement>(`.${styles.blockGroup}`);
  return outer && outer.closest("[data-editor-drop-layer]") === block.closest("[data-editor-drop-layer]") ? outer : null;
}

/**
 * The block a press beside `block`'s "+ ⋮⋮" is on: the one it stands in, as
 * a toggle's or a callout's line, and the columns' for a line of any column
 * but the first, whose handles stand on the gap before it; or null, the page's
 * margin.
 */
function blockUnderHandles(block: HTMLElement): HTMLElement | null {
  const outer = outerBlock(block);
  if (outer?.dataset.blockType !== "column_list") return outer;
  return outer.querySelector("[data-native-column]") === block.closest("[data-native-column]") ? blockUnderHandles(outer) : outer;
}

/** A press off a block's own box: that block, and the one the press is on instead, null for the page's (blockAroundFrame, blockUnderHandles). */
export type BesidePress = { block: HTMLElement; on: HTMLElement | null };

/** The press at `x` on `target` beside a block's "+ ⋮⋮" and off its box, or off a framed block's own box — beside an embed's frame — or null. */
export function pressBeside(target: Element, x: number): BesidePress | null {
  const block = target.closest<HTMLElement>(`.${styles.blockGroup}`);
  if (block && besideHandles(target, x)) return { block, on: blockUnderHandles(block) };
  if (!block || target.closest("figure, button, a, [data-native-caption], [data-rt-editable]")) return null;
  const box = framedBox(block);
  return box && (x < box.left || x > box.right) ? { block, on: blockAroundFrame(block) } : null;
}

/** Whether a press at `x` beside a block's "+ ⋮⋮" is the page's, as one further out in its margin at that height: the caret goes to the start of the line there. */
export const pageMarginBeside = (target: Element, x: number) => besideHandles(target, x) && pressBeside(target, x)?.on === null;

/** Which side of a framed block's own box `x` is on, in its reading direction. */
function sideOf(block: HTMLElement, x: number): "before" | "after" {
  const box = framedBox(block) ?? block.getBoundingClientRect();
  return (getComputedStyle(block).direction === "rtl" ? x > box.right : x < box.left) ? "before" : "after";
}

/**
 * The page's press at `point` off a block's box: a simple table's room off
 * its grid, or a framed block's room off its box — beside an embed's frame,
 * under its handles — on the page or in a column. Its mousedown reaches
 * neither the engine nor the block; the press is finished by
 * pressFrameRoom. Under a table's grid, its first 8px choose the table and
 * the next 16px are its "+" bar's. In a block's other room —
 * under a cell's text, beside a toggle's embed — the block takes it
 * (BlockFrame).
 */
export function pressedFrameRoom(target: Element, point: Point): FrameRoomPress | null {
  const block = target.closest<HTMLElement>(`.${styles.blockGroup}`);
  if (block?.dataset.blockType === "table") return tableRoomAt(block, point.y);
  const beside = pressBeside(target, point.x);
  return beside && !beside.on && framedBox(beside.block)
    ? { block: beside.block, over: false, way: besideHandles(target, point.x) ? "before" : sideOf(beside.block, point.x) } : null;
}

/**
 * A press in a block's room off its box. In a table's frame the caret goes
 * to the text beside the table: the start of the first line after it, from
 * under it, over it and from the page's margin at that height. Beside a
 * framed block it goes before the block — the end of the last line before
 * it — from the side its words start on, and after it from the other
 * (beside an embed's frame and in the page's margin at the height of one of
 * FRAMED_BLOCKS). With no line that way, the nearest the other way, past
 * a divider between too; with no line at all, the page's title — its end when pressed past the title's
 * words, else its start — when the block is the page's own and not in an
 * editor inside a block. In the room over a table's grid the press leaves no
 * caret and chooses nothing: a letter typed then goes nowhere, the caret a
 * line had before let go too. Picture, code and equation blocks have no such
 * frame: a press in their own 8px under them chooses the block, as
 * BlockFrame's press does.
 */
export function pressFrameRoom({ block, over, way = "after" }: FrameRoomPress, lines: readonly { field: HTMLElement }[], pageId: string, x: number) {
  if (over) {
    if (document.activeElement instanceof HTMLElement && document.activeElement.isContentEditable) document.activeElement.blur();
    dropTextRangeIn(block.closest("[data-editor-drop-layer]"));
    return false;
  }
  const beside = (field: HTMLElement, side: number) => !block.contains(field) && Boolean(block.compareDocumentPosition(field) & side);
  const after = lines.find(({ field }) => beside(field, Node.DOCUMENT_POSITION_FOLLOWING));
  const before = [...lines].reverse().find(({ field }) => beside(field, Node.DOCUMENT_POSITION_PRECEDING));
  const toStart = way === "after" ? Boolean(after) : !before;
  const id = (toStart ? after : before)?.field.closest<HTMLElement>("[data-block-id]")?.dataset.blockId;
  if (id) return focusEditable(id, toStart ? "start" : "end");
  if (block.closest("[data-editor-drop-layer]")?.parentElement?.closest("[data-editor-drop-layer]")) return false;
  const title = getEditable(`title:${pageId}`), box = title ? wordsBox(title) : null;
  const past = !!title && !!box && (getComputedStyle(title).direction === "rtl" ? x < box.left : x > box.right);
  return focusEditable(`title:${pageId}`, past ? "end" : "start");
}

/** How far across a field's words reach, its letters' own boxes, not its lines'. */
function wordsBox(field: HTMLElement) {
  const texts = document.createTreeWalker(field, NodeFilter.SHOW_TEXT), range = document.createRange();
  let left = Infinity, right = -Infinity;
  for (let node = texts.nextNode(); node; node = texts.nextNode()) {
    range.selectNodeContents(node);
    for (const rect of range.getClientRects()) { left = Math.min(left, rect.left); right = Math.max(right, rect.right); }
  }
  return right > left ? { left, right } : null;
}

/** The framed block of this editor drawn at `point`'s height nearest across, innermost — a toggle's embed, not the toggle. */
function framedBlockAt(root: HTMLElement, point: Point) {
  const blocks = [...root.querySelectorAll<HTMLElement>([...FRAMED_BLOCKS].map((type) => `.${styles.blockGroup}[data-block-type="${type}"]`).join(","))]
    .filter((block) => block.closest("[data-editor-drop-layer]") === root && framedBox(block))
    .map((block) => ({ block, rect: block.getBoundingClientRect() }))
    .filter(({ rect }) => rect.height > 0 && rect.top <= point.y && point.y <= rect.bottom);
  const across = (rect: DOMRect) => point.x < rect.left ? rect.left - point.x : point.x > rect.right ? point.x - rect.right : 0;
  return blocks.sort((left, right) => across(left.rect) - across(right.rect))[0]?.block ?? null;
}

/** The page's block drawn level with `point`, at the side of the column the point is on: the outermost, and of this editor. */
function pageBlockAt(root: HTMLElement, point: Point) {
  const column = root.getBoundingClientRect(), x = Math.min(Math.max(point.x, column.left + 8), column.right - 8);
  const at = document.elementFromPoint(x, point.y);
  let found: HTMLElement | null = null;
  for (let block = at?.closest<HTMLElement>(`.${styles.blockGroup}`); block && root.contains(block); block = block.parentElement?.closest<HTMLElement>(`.${styles.blockGroup}`)) {
    if (block.dataset.blockType !== "column_list" && block.closest("[data-editor-drop-layer]") === root) found = block;
  }
  return found;
}

/** A press in the page's margin level with a synced block, on either side, chooses that block: its lines are other pages' too. */
export function chooseSyncedBeside(root: HTMLElement | null, point: Point) {
  const block = root && pageBlockAt(root, point);
  return block?.dataset.blockType === "synced_block" && requestEditorBlockSelection(block.dataset.blockId!, false, block);
}

/** The line nearest `point`'s height in the page's block level with it, whose own room over or under its words it is beside (a callout's); null beside one with none. */
function lineOfBlockAt(root: HTMLElement, point: Point) {
  const block = pageBlockAt(root, point);
  if (!block) return null;
  const off = ({ rect }: { rect: DOMRect }) => Math.max(rect.top - point.y, point.y - rect.bottom, 0);
  return shownEditorLines(root).filter(({ field }) => block.contains(field)).sort((left, right) => off(left) - off(right))[0]?.field ?? null;
}

/**
 * A press beside the blocks, in the page's margin, off any line: at the
 * height of a table's frame of this editor it is one in that frame; at a
 * framed block's, it goes before or after that block by its side; and level
 * with another block's own room, on the nearest of its lines.
 */
export function caretBesideMarginFrame(root: HTMLElement | null, point: Point, pageId: string) {
  if (!root) return false;
  const tables = [...root.querySelectorAll<HTMLElement>(`.${styles.blockGroup}[data-block-type="table"]`)]
    .filter((table) => table.closest("[data-editor-drop-layer]") === root);
  const framed = framedBlockAt(root, point);
  const room = tables.map((table) => tableRoomAt(table, point.y)).find((found) => found && !found.over)
    ?? (framed ? { block: framed, over: false, way: sideOf(framed, point.x) } : null);
  if (room) return pressFrameRoom(room, shownEditorLines(root), pageId, point.x);
  const line = lineOfBlockAt(root, point);
  return line ? caretInMarginOf(line, point) : false;
}
