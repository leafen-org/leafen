import { blockAnchorId } from "@/components/editor/blockHandleModel";
import { shownBlockElement } from "@/lib/shownBlockCopy";
import { MARGIN_ANCHOR_RISE } from "./marginDiscussionLayout";
import type { QuoteWordsLine } from "./quoteWordsLine";

const rowCell = (blockId: string) => `[data-table-cell^="${CSS.escape(`${blockId}:`)}"]:not([data-table-covered])`;

/**
 * Where a block stands for its discussions: its drawn box — the shown copy's,
 * or the one inside `root` — or, for a simple table's row, which draws no box
 * of its own (its cells stand in the table's grid), its first cell shown.
 */
export function commentBlockElement(blockId: string, root?: ParentNode): HTMLElement | null {
  if (typeof document === "undefined") return null;
  const own = root ? root.querySelector<HTMLElement>(`#${CSS.escape(blockAnchorId(blockId))}`) : shownBlockElement(blockId);
  return own ?? (root ?? document).querySelector<HTMLElement>(rowCell(blockId));
}

// What holds a block's own words as drawn: its box, or a simple table row's
// element, which its cells' words stand in.
const WORDS_HOLDER = '[id^="block-"], [data-table-row-id]';

/** The element holding a block's own words — a table row's as well — as drawn. */
export function commentWordsHolder(blockId: string): HTMLElement | null {
  if (typeof document === "undefined") return null;
  return shownBlockElement(blockId) ?? document.querySelector<HTMLElement>(`[data-table-row-id="${CSS.escape(blockId)}"]`);
}

/** Whether a mark stands in the block's own words, not a block or row inside it. */
export function inCommentWordsHolder(mark: Element, holder: Element) {
  return mark.closest(WORDS_HOLDER) === holder;
}

/** The block whose words an element stands in: a table cell's, its row. */
export function commentWordsBlockId(element: Element): string | null {
  const holder = element.closest<HTMLElement>(WORDS_HOLDER);
  return holder ? holder.getAttribute("data-table-row-id") ?? holder.id.slice("block-".length) : null;
}

/**
 * Where a discussion stands while the page has it by a block no longer drawn:
 * the block holding its mark now, inside `root` — a line joined into the one
 * above takes its words and their mark along, and the page's discussions read
 * again name that block (comment_original_gone.go).
 */
export function commentMarkBlockElement(threadId: string, root: ParentNode): HTMLElement | null {
  const mark = root.querySelector(`[data-rt-editable] [data-comment-id~="${CSS.escape(threadId)}"]`);
  const blockId = mark ? commentWordsBlockId(mark) : null;
  return blockId ? commentBlockElement(blockId, root) : null;
}

/** A simple table row's cell (from 0) as drawn: the field holding its words. */
export function commentCellText(blockId: string, cell: number): HTMLElement | null {
  return document.querySelector<HTMLElement>(`[data-table-cell="${CSS.escape(`${blockId}:${cell}`)}"] [data-rt-editable]`);
}

/**
 * The top a block's cards stand by (MARGIN_ANCHOR_RISE over it, a new
 * comment's field DRAFT_DROP under that): its box's, or for a table row's
 * cell 2 over the cell's, so a card by a cell's words stands 9.5 over
 * the cell's box and its new comment's field 4.5 under it.
 */
export function commentBlockTop(element: Element): number {
  return element.getBoundingClientRect().top - (element.hasAttribute("data-table-cell") ? ROW_RISE : 0);
}

const ROW_RISE = 2;

/** A new comment's field on words stands lower than a card: 6.5px under its block's top. */
const DRAFT_DROP = 14;
// A discussion on the block itself, no words marked, stands 18 over what the
// block draws, and its new comment's field 4 over the top of what the block
// draws within its room: the 8px a block keeps over its picture, player,
// code, callout or table, or none over a file's row, which a file draws from
// its top.
const BLOCK_CARD_RISE = 18;
const BLOCK_ROOM = 8;
const BLOCK_DRAFT_RISE = 4;
const BLOCKS_WITHOUT_ROOM: ReadonlySet<string> = new Set(["file"]);

/** The room a block keeps over what it draws (BLOCK_ROOM, or none over a file's row), and as much under it. */
function blockRoom(element: Element) {
  const kind = element.closest<HTMLElement>("[data-block-type]")?.dataset.blockType;
  return kind && BLOCKS_WITHOUT_ROOM.has(kind) ? 0 : BLOCK_ROOM;
}

// The kinds that draw a box rather than a line of words: a card under or
// over one keeps 4px off the box within its room (anchoredCardPlace).
const DRAWN_BOX_KINDS: ReadonlySet<string> = new Set(["file", "image", "video", "audio", "pdf", "embed", "code", "callout", "equation", "bookmark"]);

/**
 * The box a block draws within the room it keeps over and under it — a
 * file's row, a picture, a player, a PDF, code, a callout — or null for a
 * block of words or of other blocks. A card opened under such a block on a
 * page with no room beside its text stands 4px under the box, or 4px over it
 * where it goes above.
 */
export function commentDrawnBox(block: Element | null | undefined): DOMRect | null {
  const kind = block?.getAttribute("data-block-type");
  if (!block || !kind || !DRAWN_BOX_KINDS.has(kind)) return null;
  const box = block.getBoundingClientRect(), room = blockRoom(block);
  return new DOMRect(box.left, box.top + room, box.width, Math.max(0, box.height - 2 * room));
}

/** What a block draws, below any room it keeps over it: a table's grid, else the block. */
function drawnTop(element: Element) {
  const grid = element.closest('[data-kind="table"]') ? element.querySelector('[role="table"]') : null;
  return (grid ?? element).getBoundingClientRect().top;
}

// A heading's words stand under room its block keeps over them: a discussion
// on them stands by their first line, 9 over it.
const FIRST_LINE_RISE = 9;

/**
 * The top a discussion on a block's words stands by: the block's, or — a
 * heading, whose block keeps room over its words — 9 over its words' first
 * line; words in its caption by the caption's first line the same way, and
 * words on a later line of either as much lower as that line is
 * (quoteWordsLine). A cell's words stand by the row.
 */
function wordsTop(element: Element, line?: QuoteWordsLine | null) {
  const top = commentBlockTop(element);
  if (element.hasAttribute("data-table-cell")) return top;
  const words = line?.field ?? [...element.querySelectorAll<HTMLElement>("[data-rt-editable]")].find((field) => !field.closest("[data-native-caption]"));
  if (!words) return top;
  return Math.max(top, words.getBoundingClientRect().top + (Number.parseFloat(getComputedStyle(words).paddingTop) || 0) - FIRST_LINE_RISE)
    + (line?.drop ?? 0);
}

/**
 * Where a block's discussion card stands, from `origin`. One on words — a
 * block's text, a caption's, a cell's — stands MARGIN_ANCHOR_RISE over the
 * top its words stand by (wordsTop). One on the block itself, no words marked — a
 * table, a picture — stands 18 over what the block draws.
 */
export function commentCardTop(element: Element, origin: number, onWords: boolean, line?: QuoteWordsLine | null) {
  return onWords ? Math.round(wordsTop(element, line) - origin) - MARGIN_ANCHOR_RISE : Math.round(drawnTop(element) - origin) - BLOCK_CARD_RISE;
}

/**
 * Where a block's new comment's field stands: 14 under a card on words, or for
 * the block itself 4 over what it draws under its room (blockRoom).
 */
export function commentDraftTop(element: Element, origin: number, onWords: boolean, line?: QuoteWordsLine | null) {
  return onWords ? Math.round(wordsTop(element, line) - origin) - MARGIN_ANCHOR_RISE + DRAFT_DROP
    : Math.round(commentBlockTop(element) - origin) + blockRoom(element) - BLOCK_DRAFT_RISE;
}
