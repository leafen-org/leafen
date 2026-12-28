import { inlineScrolled, inlineSign } from "@/lib/readingDirection";

// How far in from the table's end a cell the table rolls to stands (from its start too, an opened cell; the page's ends too).
const END_ROOM = 64;
// How far over the foot of the box the page scrolls in, and under its top, a cell the keys choose stands.
const KEY_FOOT_ROOM = 48;
const KEY_TOP_ROOM = 96;

/**
 * Chooses a table's cell from the keys, the table rolled sideways: for a cell
 * starting in the table's last 64px or past its end, until its end stands 64px
 * in from it (in a table ending at 1440, a 200px column from 1454 to
 * 1176–1375, then the next from 1376 to 1177–1376; one from 1254 or 1349,
 * partly shown, not at all); for one wholly before its start, until its start
 * meets it (the title at 269 of a table from 270; one at 177–376 not at all).
 * Frozen columns are the start of what rolls, and a frozen cell rolls nothing.
 * Up and down, the page rolls by the rule a cell's opening rolls it
 * (rollPageToOpenedCell), 48px in from the foot of the box it scrolls in and
 * 96px from its top: in the box to 723, a cell starting at 675 or lower rolls
 * until its foot, its 1px line aside, stands at 675 (a 37px row from 675, 686
 * or 703 to 639–676, a 79px one from 681 to 597–676, a row far under the page
 * alike; a 37px one from 674, a 79px one from 645 or 660 partly hidden, not at
 * all; to 623, one from 576 to 538–576, from 574 not at all); one whose foot
 * stands at 140 or higher rolls until its top stands at 140 (a 37px row from
 * 104, 80 or 60, a 79px one from 62 and a row far over the page to 140; a 37px
 * one from 106, a 79px one from 100, not at all) — never to the middle.
 */
export function chooseCellByKey(cell: HTMLElement) {
  const scroller = cell.closest<HTMLElement>("[data-table-scroll]");
  cell.focus({ preventScroll: true });
  rollPageToCell(cell, KEY_TOP_ROOM, KEY_FOOT_ROOM);
  if (!scroller || cell.dataset.frozen === "true") return;
  const { at, roomStart, roomEnd, cellStart, cellEnd, roll } = alongRoom(scroller, cell);
  if (at(cellStart) >= at(roomEnd) - END_ROOM) roll(at(cellEnd) - (at(roomEnd) - END_ROOM));
  else if (at(cellEnd) <= at(roomStart)) roll(at(cellStart) - (at(roomStart) - 1));
}

/**
 * Brings the moving end of a range the keys grow or shrink into view: up and
 * down as a chosen cell comes, 64px in from the foot of the box the page
 * scrolls in; across, once it ends past the table's end or stands before its
 * start, as a chosen cell comes too, but no further than brings the range's
 * chosen cell (in `column`) to where the table starts at rest, its first
 * column's place, or past its frozen ones: a range wider than the table keeps
 * that one there, its moving end past the edge.
 */
export function showRangeEnd(cell: HTMLElement, column: number) {
  const scroller = cell.closest<HTMLElement>("[data-table-scroll]");
  rollPageToCell(cell, KEY_TOP_ROOM, END_ROOM);
  if (!scroller || cell.dataset.frozen === "true") return;
  const { at, roomStart, roomEnd, cellStart, cellEnd, roll } = alongRoom(scroller, cell);
  const inRow = (index: number) => cell.parentElement?.querySelector<HTMLElement>(`:scope > [data-table-cell][data-col-index="${index}"]:not([data-frozen="true"])`);
  const from = inRow(column), first = from ? alongRoom(scroller, from) : null, leading = inRow(0);
  if (at(cellEnd) > at(roomEnd)) {
    const start = Math.max(at(roomStart), leading ? at(alongRoom(scroller, leading).cellStart) + inlineScrolled(scroller) : -Infinity);
    const by = at(cellEnd) - (at(roomEnd) - END_ROOM);
    roll(first ? Math.min(by, Math.max(0, at(first.cellStart) - start)) : by);
  } else if (at(cellStart) < at(roomStart)) {
    const by = at(cellStart) - (at(roomStart) - 1);
    roll(first ? Math.max(by, Math.min(0, at(first.cellEnd) - at(roomEnd))) : by);
  }
}

/**
 * Brings a table's cell whose value opens — its box written in over it, or
 * the picker or window it opens — into its room, before that opens over it:
 * the table rolled sideways (rollTableToOpenedCell) and, on a computer, the
 * page up or down (rollPageToOpenedCell), for its value's editor opened by
 * a press or by Enter on the chosen cell alike. A phone's pickers are
 * sheets of their own.
 */
export function revealOpenedCell(cell: HTMLElement) {
  rollTableToOpenedCell(cell);
  if (!cell.closest('[data-phone="true"]')) rollPageToOpenedCell(cell);
}

/**
 * Rolls a table sideways as a cell's value opens in it: a cell ending in the
 * table's first 64px or before it, its 1px end line aside, rolls until its
 * start stands 64px in from the table's start (in a table from -6, a 200px
 * cell from -141 to -195 to 58; from -140, its end 59 without its line, not
 * at all, nor from -38 to -130); one starting in its last 64px or past its
 * end rolls until its end, its line aside, stands 64px in from the table's
 * end (in a table ending at 396, a cell from 332, 333 or 340 to 133–333;
 * from 331 or 320 not at all). A computer's alike. A cell showing more stays
 * where it is, its box kept inside the window (cellBoxInWindow.ts). Frozen
 * columns are the start of what rolls, and a frozen cell rolls nothing.
 */
export function rollTableToOpenedCell(cell: HTMLElement) {
  const scroller = cell.closest<HTMLElement>("[data-table-scroll]");
  if (!scroller || cell.dataset.frozen === "true") return;
  const { at, sign, roomStart, roomEnd, cellStart, cellEnd, roll } = alongRoom(scroller, cell);
  const lineEnd = cellEnd - sign;
  if (at(cellStart) >= at(roomEnd) - END_ROOM) roll(at(lineEnd) - (at(roomEnd) - END_ROOM));
  else if (at(lineEnd) <= at(roomStart) + END_ROOM) roll(at(cellStart) - (at(roomStart) + END_ROOM));
}

/**
 * Rolls the page up or down as a table's cell's value opens, by the same rule
 * as sideways with the box the page scrolls in as the room: a cell starting
 * in the room's last 64px or past its foot rolls until its foot, its 1px line
 * aside, stands 64px over the room's (a 37px row from 686, 671 or 661 to
 * 623–660, a 79px one from 680 to 581–660; one from 658, a 79px one from 644
 * or 654 partly hidden, not at all); one ending in its first 64px or over it,
 * until its top stands 64px under the room's (a row from 70, 60 or 50 to 108;
 * from 75, 78 or 100 not at all).
 */
export function rollPageToOpenedCell(cell: HTMLElement) {
  rollPageToCell(cell, END_ROOM, END_ROOM);
}

/**
 * Rolls the page up or down to a table's cell, the box the page scrolls in
 * as the room: a cell starting in the room's last `footRoom` px or past its
 * foot rolls until its foot, its 1px line aside, stands that far over the
 * room's; one ending in its first `topRoom` px or over it, until its top
 * stands that far under the room's.
 */
function rollPageToCell(cell: HTMLElement, topRoom: number, footRoom: number) {
  let page = cell.parentElement;
  while (page && !(page.scrollHeight > page.clientHeight && /(auto|scroll)/u.test(getComputedStyle(page).overflowY))) page = page.parentElement;
  if (!page) return;
  const room = page.getBoundingClientRect(), box = cell.getBoundingClientRect();
  const top = Math.max(0, room.top + page.clientTop), bottom = Math.min(window.innerHeight, room.top + page.clientTop + page.clientHeight);
  const lineFoot = box.bottom - 1;
  if (box.top >= bottom - footRoom) page.scrollTop += lineFoot - (bottom - footRoom);
  else if (lineFoot <= top + topRoom) page.scrollTop += box.top - (top + topRoom);
}

/**
 * Along the reading direction: where a table's room starts (past any frozen
 * columns) and ends, where its cell starts and ends, and how to roll the
 * table on by so much.
 */
function alongRoom(scroller: HTMLElement, cell: HTMLElement) {
  const sign = inlineSign(scroller);
  const [left, right] = tableRoom(scroller);
  const frozen = cell.parentElement?.querySelector<HTMLElement>(":scope > [data-frozen-edge=\"true\"]")?.getBoundingClientRect();
  const box = cell.getBoundingClientRect();
  return {
    sign,
    at: (x: number) => x * sign,
    roomStart: sign > 0 ? Math.max(left, frozen?.right ?? left) : Math.min(right, frozen?.left ?? right),
    roomEnd: sign > 0 ? right : left,
    cellStart: sign > 0 ? box.left : box.right,
    cellEnd: sign > 0 ? box.right : box.left,
    roll: (by: number) => { if (by) scroller.scrollLeft += by * sign; },
  };
}

/**
 * Where a table's room starts and ends across the window: its scroller's
 * inside. A table on its database's own page has its own scroller inside
 * the page's, ending at the bar, so where it runs to the page's edge on a
 * side, its room runs on to the page's box there, over the bar.
 */
export function tableRoom(scroller: HTMLElement): [number, number] {
  const box = scroller.getBoundingClientRect();
  let left = box.left + scroller.clientLeft, right = left + scroller.clientWidth;
  const page = scroller.closest<HTMLElement>('[data-database-page="true"]')?.closest<HTMLElement>("[data-page-scroll]")
    ?? null;
  if (!page) return [left, right];
  const outer = page.getBoundingClientRect();
  const inner = outer.left + page.clientLeft;
  if (Math.abs(left - inner) < 1) left = outer.left;
  if (Math.abs(right - (inner + page.clientWidth)) < 1) right = outer.right;
  return [left, right];
}
