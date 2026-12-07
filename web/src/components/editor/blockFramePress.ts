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

// Notion draws a simple table as its own block — the grid, 8px of room over
// it and 24px under it, where its "+" bar stands — inside an 8px frame that
// runs across the page's whole width (seen 2026-11-20 in Chrome 1440: a
// table block 260–414 from 278 to 1433, its own 268–406, the grid 276–382).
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
// with nothing to type in, drawn already, not an empty row. Notion's embed
// is a block only as wide as its frame (seen 2026-12-06 in Chrome 1440: a
// 400px embed's block 513–913 in a row 353–1073); a picture's, a player's
// and a bookmark's is its row's whole width, so a press beside a picture in
// its row chooses it. Off that box — beside a narrower embed's frame, under
// the handles in their column, in the page's margin at its height — the
// press on the page or in a column puts the caret before or after the
// block by the side it is on, and in a block, a toggle's, is that block's
// press, which chooses it (seen in two tabs, a letter typed after the
// press). Notion's file row takes no such press: a letter typed after one
// from either margin went nowhere (seen twice), as here.
const FRAMED_BLOCKS = new Set(["embed", "image", "video", "bookmark"]);

/** A framed block's own box: an embed's frame when narrower than its row, else the block's; null for any other block. */
function framedBox(block: HTMLElement) {
  if (!FRAMED_BLOCKS.has(block.dataset.blockType ?? "") || block.querySelector("[data-block-empty]")) return null;
  if (block.dataset.blockType !== "embed") return block.getBoundingClientRect();
  const frame = [...block.querySelectorAll<HTMLElement>(`figure.${styles.embedBlock}`)].find((figure) => figure.closest(`.${styles.blockGroup}`) === block);
  const row = frame?.parentElement?.getBoundingClientRect(), own = frame?.getBoundingClientRect();
  if (!row || !own || own.width <= 0) return null;
  return own.width < row.width - 1 ? own : block.getBoundingClientRect();
}

/** The framed block `target` is in at `x` off its own box — beside an embed's frame, under its handles — or null. */
export function besideFrame(target: Element, x: number): HTMLElement | null {
  const block = target.closest<HTMLElement>(`.${styles.blockGroup}`);
  if (!block || target.closest("figure, button, a, [data-native-caption], [data-rt-editable]")) return null;
  const box = framedBox(block);
  return box && (x < box.left || x > box.right) ? block : null;
}

/** The block a press beside `block`'s box is a press on: the block it stands in, or null when that is the page or its columns. */
export function blockAroundFrame(block: HTMLElement): HTMLElement | null {
  const outer = block.parentElement?.closest<HTMLElement>(`.${styles.blockGroup}`);
  return outer && outer.closest("[data-editor-drop-layer]") === block.closest("[data-editor-drop-layer]")
    && outer.dataset.blockType !== "column_list" ? outer : null;
}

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
 * the next 16px are its "+" bar's, as Notion's. In a block's other room —
 * under a cell's text, beside a toggle's embed — the block takes it
 * (BlockFrame).
 */
export function pressedFrameRoom(target: Element, point: Point): FrameRoomPress | null {
  const block = target.closest<HTMLElement>(`.${styles.blockGroup}`);
  if (block?.dataset.blockType === "table") return tableRoomAt(block, point.y);
  const framed = besideFrame(target, point.x);
  return framed && !blockAroundFrame(framed) ? { block: framed, over: false, way: sideOf(framed, point.x) } : null;
}

/**
 * A press in a block's room off its box. In a table's frame the caret goes
 * to the text beside the table, as Notion's (seen 2026-11-20 in Chrome 1440,
 * no script in the page before the press, a letter typed after, each twice
 * in two tabs at two times): the start of the first line after it, from
 * under it, over it and from the page's margin at that height. Beside a
 * framed block it goes before the block — the end of the last line before
 * it — from the side its words start on, and after it from the other, as
 * Notion's (seen 2026-12-06 in Chrome 1440 the same way: beside an embed's
 * frame and in the page's margin at an embed's, a picture's, a player's or a
 * bookmark's height). With no line that way, the nearest the other way, past
 * a divider between too; with no line at all, the page's title — its end when pressed past the title's
 * words, else its start — when the block is the page's own and not in an
 * editor inside a block. In the room over a table's grid the press leaves no
 * caret and chooses nothing: a letter typed then goes nowhere, the caret a
 * line had before let go too. Notion's picture, code and equation blocks
 * have no such frame: a press in their own 8px under them chooses the block
 * (seen once each), as BlockFrame's press does here.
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

/**
 * A press beside the blocks, in the page's margin, off any line: at the
 * height of a table's frame of this editor it is one in that frame; at a
 * framed block's, it goes before or after that block by its side.
 */
export function caretBesideMarginFrame(root: HTMLElement | null, point: Point, pageId: string) {
  if (!root) return false;
  const tables = [...root.querySelectorAll<HTMLElement>(`.${styles.blockGroup}[data-block-type="table"]`)]
    .filter((table) => table.closest("[data-editor-drop-layer]") === root);
  const framed = framedBlockAt(root, point);
  const room = tables.map((table) => tableRoomAt(table, point.y)).find((found) => found && !found.over)
    ?? (framed ? { block: framed, over: false, way: sideOf(framed, point.x) } : null);
  return room ? pressFrameRoom(room, shownEditorLines(root), pageId, point.x) : false;
}
