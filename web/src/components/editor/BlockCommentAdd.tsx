import { useCallback, type PointerEvent, type RefObject } from "react";
import { isManagedFileBlock, type GraphBlock } from "@/contentGraph";
import { CommentAddIcon } from "@/icons/leafen";
import { holdsHoverStill } from "@/lib/pointerHover";
import { readsRightToLeft } from "@/lib/readingDirection";
import { blockItemText } from "./blockItemLabels";
import { useWordlessBlock } from "./blockOwnComment";
import { raiseColumnMarks } from "./columnMarks";
import { useHandlesDrawn } from "./drawnHandles";
import { useHoldsPlaced } from "./boxHoldsPlaced";
import type { NativeEditorGraphAdapter } from "./editorRuntimeTypes";
import styles from "./editorStyles.generated.module.css";

/**
 * The blocks whose line offers "💬+" at its end (at 1440 and 1024 alike): a
 * line of text of any kind, a heading, a
 * list item, a to-do, a toggle, a quote, a callout and code, held in another
 * block too, once it holds a word (BlockCommentAdd). A simple table, a
 * divider and an equation offer none, nor does a block in a column.
 */
const OFFERS_COMMENT_ADD = new Set([
  "paragraph", "heading_1", "heading_2", "heading_3", "heading_4",
  "toggle_heading_1", "toggle_heading_2", "toggle_heading_3", "toggle_heading_4",
  "bulleted_list_item", "numbered_list_item", "to_do", "toggle", "quote", "callout", "code",
]);

/**
 * Whether a block's line offers "💬+": a line of text's kinds above, a file's
 * row holding a file, uploaded or linked, and an uploaded audio's player, for
 * whoever may edit and whoever may only comment alike (by the row's end,
 * level with its handles). An empty file or audio block offers none, nor does
 * a linked audio, which is drawn through its link (a reachable one too), nor a
 * bookmark, a page, a link to one, contents or a breadcrumb.
 */
export function offersCommentAdd(block: GraphBlock) {
  if (OFFERS_COMMENT_ADD.has(block.type)) return true;
  if (block.type === "audio") return isManagedFileBlock(block);
  if (block.type !== "file") return false;
  return isManagedFileBlock(block)
    || (block.content.source === "external" && typeof block.content.url === "string" && block.content.url.trim() !== "");
}

/**
 * How much of a block's width, from its end, is its end: the pointer there
 * puts the block's handles away and brings its "💬+": the last 30% of the
 * block's box, at any width, with the discussions beside the page or not.
 */
const BLOCK_END_SHARE = 0.3;
/**
 * "💬+" stands 4px past the end of the page's column, 6px outside its
 * editor, however much narrower its blocks keep (1046.5 by a column to 1042.5
 * and blocks to 955.5 with discussions beside them; 1348 by a full-width
 * column to 1344 and blocks to 1329).
 */
const COMMENT_ADD_GAP = 4;
const COLUMN_PAST_EDITOR = 6;

/**
 * Marks a block's row with the pointer at its end (`data-pointer-end`),
 * which its CSS reads (EditorBlockHandles): only the row the pointer is
 * on, not the rows of the blocks around it, and none in a column, whose
 * blocks keep their handles there. A block held
 * in another puts its "💬+" where the top block's stands. A row a database
 * stands in (data-holds-database) is marked too while the pointer is on its
 * own part, not on a block it holds (`data-pointer-on`): its handles show by
 * that mark, not by its pointer state (EditorBlockHandles).
 */
export function trackBlockEnd(event: PointerEvent<HTMLElement>) {
  const row = event.currentTarget;
  const group = row.parentElement;
  const own = event.target instanceof Element && event.target.closest(`.${styles.blockRow}`) === row;
  if (own && row.dataset.holdsDatabase) { if (row.dataset.pointerOn !== "true") row.dataset.pointerOn = "true"; }
  else if (row.dataset.pointerOn) delete row.dataset.pointerOn;
  let atEnd = false;
  if (event.pointerType === "mouse" && own && group && !group.closest("[data-column-id]")) {
    const box = group.getBoundingClientRect();
    const rtl = readsRightToLeft(group);
    atEnd = (rtl ? event.clientX - box.left : box.right - event.clientX) <= box.width * BLOCK_END_SHARE;
    if (atEnd && row.dataset.pointerEnd !== "true") placeCommentAdd(row);
  }
  if (atEnd) row.dataset.pointerEnd = "true";
  else delete row.dataset.pointerEnd;
}

/**
 * How far past its row's end each row's "💬+" stands, measured as the
 * pointer came to that end (placeCommentAdd) and kept while it stays there.
 */
const commentAddGaps = new WeakMap<HTMLElement, number>();

/** A block row's own "💬+", if drawn: one of its children. */
function commentAddOf(row: HTMLElement) {
  for (const child of row.children) if (child instanceof HTMLElement && child.classList.contains(styles.blockCommentAdd)) return child;
  return null;
}

function standCommentAdd(add: HTMLElement, gap: number) {
  // On the "💬+" itself, its only reader: set on the row, every box in the
  // block took it again (2026-11-12: about 80 ms as the pointer came to a
  // database block's end, a table of 30 rows by 40 properties).
  add.style.setProperty("--block-comment-add-gap", `${gap}px`);
}

/**
 * Stands a block row's "💬+" past the page's column, from the row's end, as
 * the pointer comes to that end: measured then, as the pointer's way through
 * the page has just read it laid out (trackBlockEnd, useBlockHoverReach),
 * and kept for a "💬+" drawn after (BlockCommentAdd). Measured as it was
 * drawn, the page was laid out again under the press of the handles being
 * put in (drawnHandles): some 55 ms each line's end reached on a page of
 * 30,000 lines at CPU ×2.
 */
export function placeCommentAdd(row: HTMLElement) {
  const group = row.parentElement ?? row;
  const rtl = readsRightToLeft(group);
  const editor = group.closest<HTMLElement>("[data-editor-root]:not([data-editor-nested])");
  const column = (editor ?? group.closest<HTMLElement>('[data-depth="0"]') ?? group).getBoundingClientRect();
  const past = editor ? COLUMN_PAST_EDITOR : 0;
  const line = row.getBoundingClientRect();
  const gap = (rtl ? line.left - column.left : column.right - line.right) + past + COMMENT_ADD_GAP;
  commentAddGaps.set(row, gap);
  const add = commentAddOf(row);
  if (add) standCommentAdd(add, gap);
}

export function leaveBlockEnd(event: PointerEvent<HTMLElement>) {
  delete event.currentTarget.dataset.pointerEnd;
  delete event.currentTarget.dataset.pointerOn;
}

const MARK_HEIGHT = 24;
// Kinds whose marks stand by the block's box, not its words' line.
const BOXED_MARKS = new Set(["quote", "callout", "code", "equation", "table"]);

/**
 * How high a block's marks stand and how far in, with inline comments
 * minimal (for every kind): 1px
 * under its own words' first line — a paragraph's, a heading's, a list
 * item's, a to-do's, a toggle's — or, a quote, code, a callout, an equation, a
 * table or a block with no line of words of its own, 11px under the block's
 * top and 2px nearer the text. A block lower than a mark, a divider, has it
 * at its middle: 11px under its top it lay over the next line's mark.
 */
function marksLevel(row: HTMLElement) {
  const group = row.closest<HTMLElement>("[data-block-id]");
  const boxed = BOXED_MARKS.has(group?.dataset.blockType ?? "");
  const words = boxed ? undefined
    : [...row.querySelectorAll<HTMLElement>('[data-native-text="true"]')].find((field) => field.closest("[data-block-id]") === group);
  const field = words?.querySelector<HTMLElement>("[data-rt-editable]") ?? words;
  if (!field) {
    const { top, height } = (group ?? row).getBoundingClientRect();
    return { top: top + (height < MARK_HEIGHT ? (height - MARK_HEIGHT) / 2 : 11), inset: 2 };
  }
  return { top: field.getBoundingClientRect().top + (Number.parseFloat(getComputedStyle(field).paddingTop) || 0) + 1, inset: 0 };
}

/**
 * Stands a block's marks ("💬 N", "☺ N") just past its top block's box,
 * whichever block within it they belong to, so a block's marks line up
 * however deep its line is held (a page of the usual width and a full-width
 * one alike: a line's, a reaction's and a nested line's marks all at its top
 * block's end, 913 by a nested line ending at 907). A block row ends at its text, 6px inside its
 * box and 6px more for each block it is held in, so the marks go that much
 * past their row (--block-marks-past). A block in a column keeps them at its
 * line's end, over the next column's (columnMarks.ts).
 */
export function placeBlockMarks(marks: HTMLElement | null) {
  const row = marks?.parentElement;
  const top = row?.closest<HTMLElement>('[data-depth="0"]');
  if (!marks || !row || !top) return;
  if (row.closest("[data-column-id]")) return raiseColumnMarks(marks);
  const place = () => {
    const box = top.getBoundingClientRect();
    const line = row.getBoundingClientRect();
    const { top: markTop, inset } = marksLevel(row);
    marks.style.setProperty("--block-marks-past", `${(readsRightToLeft(top) ? line.left - box.left : box.right - line.right) - inset}px`);
    marks.style.setProperty("--block-marks-top", `${markTop - line.top}px`);
  };
  place();
  const observer = new ResizeObserver(place);
  observer.observe(top);
  observer.observe(row);
  return () => observer.disconnect();
}

/**
 * A block's "💬+": a new comment on the whole block, as its menu's "댓글".
 * Drawn while its row draws its handles (drawnHandles), out of the Tab
 * order, as the handles are.
 */
export function BlockCommentAdd({ row, adapter, block, onComment }: {
  row: RefObject<HTMLElement | null>; adapter: NativeEditorGraphAdapter; block: GraphBlock; onComment: () => void;
}) {
  const drawn = useHandlesDrawn(row);
  // A line with no words of its own offers none, kept up as they are typed (wordlessBlock).
  const wordless = useWordlessBlock(adapter, block, drawn);
  useHoldsPlaced(row, drawn && !wordless);
  // Drawn with the pointer already at the row's end, it takes the place
  // measured as the pointer came there; it carries the pointer's still mark,
  // as the handles do (pointerHover.ts).
  const place = useCallback((add: HTMLElement | null) => {
    const at = row.current;
    if (add && at?.dataset.pointerEnd === "true") {
      const gap = commentAddGaps.get(at);
      if (gap === undefined) placeCommentAdd(at);
      else standCommentAdd(add, gap);
    }
    return holdsHoverStill(add);
  }, [row]);
  if (!drawn || wordless) return null;
  return (
    <span ref={place} className={styles.blockCommentAdd} contentEditable={false} data-edit-control>
      <button type="button" tabIndex={-1} className={styles.blockCommentAddButton} aria-label={blockItemText("comments.add")}
        onClick={onComment}><CommentAddIcon size="small" aria-hidden="true" /></button>
    </span>
  );
}
