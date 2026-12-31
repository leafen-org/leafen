import { type RefObject, useLayoutEffect, useRef } from "react";
import { watchPageSize } from "../page/pageSizeWatch";
import { flushHeldStyleWrites, holdStyleWrite, startWithMeasures } from "./heldStyleWrites";
import { handDownAgain } from "./handDownAgain";
import { useWindowedTableRows } from "./useWindowedTableRows";
import { peekRoomMotion } from "../shell/peekRoomMotion";
import { appReadsFromRight } from "@/lib/textDirection";

/**
 * A wide table in a page's text scrolls across the page's margins (at
 * 1280px and 900px, normal and full width): when its columns are wider than
 * the text, its scroller runs from the page's left edge to its right one,
 * its first column still where the text starts and as much room after its
 * last one, and scrolled sideways it slides into the left margin. A table
 * that fits stays as it is; a table in a column, a callout, a list, a row's
 * page but its full page's layout tab, or a dashboard's widget keeps its box.
 * One with toggles alone over it (at 1440px), headings' too, is as in the
 * page's text; on a phone, not measured there, it keeps its box.
 */
export function usePageWideTable(ref: RefObject<HTMLElement | null>, columnsWidth: number, { wide = true }: {
  /** Off, it keeps its database's box, marked "boxed" where it could have gone wide. */
  wide?: boolean;
} = {}) {
  // A table this wide draws its wrapped rows.
  useWindowedTableRows(ref, columnsWidth);
  const laidOut = useRef(false);
  useLayoutEffect(() => {
    const scroller = ref.current;
    if (!scroller) return undefined;
    // Its sideways bar gone, WebKit (Safari, the Mac app) kept the boxes
    // around the scroller as tall as with it. Each time its own size changes
    // its box is laid out once more, which the boxes around it then follow: a
    // scroller's least width is 0 and its own width more than 1px, so a 1px
    // least width for that moment changes nothing (its least height is the
    // own page's fill, useOwnPageViewFill). As the table is first laid out
    // there is nothing to follow yet. Blink lays them out again itself
    // (Chrome 157), so there each resize of a table's scroller laid the page
    // out once more for nothing.
    if (laysOutAroundScrollbars) return undefined;
    const relayout = new ResizeObserver(() => {
      if (!laidOut.current) {
        laidOut.current = true;
        return;
      }
      scroller.style.minWidth = "1px";
      void scroller.offsetHeight;
      scroller.style.removeProperty("min-width");
    });
    relayout.observe(scroller);
    return () => relayout.disconnect();
  }, [ref, columnsWidth, wide]);
  // A timeline's table shown or shut changes what its box hands down (DatabaseTimelineTable --timeline-cover).
  useLayoutEffect(() => handDownAgain(ref.current), [ref, wide]);
  // Started with the view's other first measures (startWithMeasures): what
  // its box is drawn as is worked out with theirs, for the whole page once.
  // A view put in another's place in the same database starts drawn as that
  // one was last worked out, where it is sure to be drawn so too (carried).
  useLayoutEffect(() => { carryWideOver(ref.current, columnsWidth, wide); return startWithMeasures(() => {
    const scroller = ref.current;
    // Its box, past wrappers that draw none of their own.
    let host = scroller?.parentElement ?? null;
    while (host && getComputedStyle(host).display === "contents") host = host.parentElement;
    const page = scroller?.closest<HTMLElement>("[data-page-scroll]");
    const block = scroller?.closest<HTMLElement>('[data-block-type="inline_database"]');
    const holders = block && block.dataset.depth !== "0" ? holdersOf(block) : [];
    if (!scroller || !host || !page || !scroller.closest('[data-placement="inline"]') || (holders.length && scroller.closest('[data-phone="true"]'))
      // A full page's layout tab spreads as its text's databases do.
      || (scroller.closest('[data-row-page="true"]') && !scroller.closest('[data-row-page-mode="full"] [data-row-layout-tab-panel]'))
      || scroller.closest('[data-column-id], [data-imported-database-section="true"], [data-database-view-embedded]')) {
      return undefined;
    }
    const clear = () => writeWide(scroller, null);
    let live = true;
    // What it measures it writes after the view's other hooks have measured
    // too (heldStyleWrites): one restyling of the table for them all.
    const apply = () => {
      if (!live) return;
      const section = scroller.closest<HTMLElement>('[data-placement="inline"]')!;
      // Under any other block than a toggle its database keeps its box.
      if (holders.some((holder) => !holder.dataset.blockType?.startsWith("toggle"))) {
        carried.set(section, null);
        holdStyleWrite(clear);
        return;
      }
      // Behind a side peek a database's own page keeps its width (pageColumn.module.css), its view's box running on under the
      // peek; a view that scrolls sideways itself stands in what shows, `over` short of its box.
      const doc = scroller.closest<HTMLElement>('[data-page-search-root][data-database-page="true"]');
      const over = doc ? Math.max(0, doc.offsetWidth - page.clientWidth) : 0;
      if (!wide) {
        const boxed = { boxed: true, over } as const;
        carried.set(section, boxed);
        holdStyleWrite(() => writeWide(scroller, boxed));
        return;
      }
      const box = host.getBoundingClientRect();
      // While a side peek's room moves, a table across the page keeps where it stands, its width following the page (heldAcross).
      const held = heldAcross(scroller, apply);
      if (held) {
        const across = { ...held, pageWidth: page.clientWidth, room: box.width };
        carried.set(section, across);
        holdStyleWrite(() => writeWide(scroller, across));
        return;
      }
      // With the text moved towards its start for the discussions beside it, its box
      // moves as far with it.
      const offset = Math.round((startGap(page, box) + marginShift(page, scroller)) * 10) / 10;
      // A table needs its columns and its "+ ⋯" after them, and in a page's
      // text at least what its styles hold it at past its row controls'
      // margin (700px, --table-least). A database's own page keeps its own
      // edges. What it needs is the same whichever way it stands; the width
      // it is drawn at is not, as it also fills what holds it (its box, 8px
      // wider than the text, or the text across the page) and its least held
      // only in its box: measured as drawn, an inline table at 768 needed 700
      // in its box, went across the page, needed only the text's 545 there
      // and came back, every 0.4s for ever.
      const table = scroller.closest('[data-database-page="true"]') ? null : scroller.firstElementChild;
      // A reader's has no "+ ⋯", and its lines run on for its room all the same
      // (READER_ROOM) where its columns fit the text; wider ones end at their last,
      // and so do a phone's, which would scroll sideways to that room alone.
      const added = table ? addColumnWidth(table) : 0;
      const lines = table && !added && columnsWidth <= box.width && scroller.matches('[data-table-scroll]:not([data-phone="true"] *)')
        ? columnsWidth + READER_ROOM : 0;
      const need = table ? Math.max(columnsWidth + added, lines,
        parseFloat(getComputedStyle(table).getPropertyValue("--table-least")) || 0) : columnsWidth;
      const pageWidth = page.clientWidth;
      // It fits when its box holds it: the box starts 8px into the text and
      // ends with it, so its two margins differ.
      if (offset <= 0 || need <= box.width - over) {
        carried.set(section, null);
        holdStyleWrite(clear);
        return;
      }
      // Its first column stays where it is, with the page's centred margin (as
      // if its text were 708 wide) and 8px before it, and that margin after its
      // last column's end: its box starts 6px left of the page's edge once the
      // text stands centred, and as far into its own end — a table's, a board's
      // and a timeline's alike. The margin is taken from a little under
      // 96px, where the text still keeps 96, so there the box stands a little
      // right of the page. At the page's edge where the margin is less, on a
      // full width page, on a database's own page and in a side peek, whose
      // text is not centred. A phone's is never centred either, held sideways
      // too: its box is the screen's width, from one side of it to the other.
      const margin = (pageWidth - 708) / 2;
      const indent = holders.length ? Math.round(indentUnder(holders.at(-1)!, block!) * 10) / 10 : 0;
      const centred = margin >= CENTRED_MARGIN_FROM
        && !scroller.closest('[data-full-width="true"], [data-database-page="true"], [data-page-peek][data-mode="side"], [data-phone="true"]');
      const edge = centred ? Math.round((margin + 8 - (offset - indent)) * 10) / 10 : 0;
      const across = { offset, pageWidth, edge, indent, room: box.width, gutterRoom: offset, lines };
      carried.set(section, across);
      holdStyleWrite(() => writeWide(scroller, across));
    };
    apply();
    // Measured with the page's other measures as its size changes, written
    // after them all (pageSizeWatch): its own observer measured after the
    // writes of those before it, laying the page out again each time.
    const stopPage = watchPageSize(page, apply);
    const stopHost = watchPageSize(host, apply);
    // The text moving aside for discussions moves it without resizing it;
    // the page's other variables on its text move it only as they resize it.
    const doc = scroller.closest<HTMLElement>("[data-page-search-root]");
    const moved = new MutationObserver((changes) => {
      if (doc?.dataset.marginDiscussions === "true" || changes.some(({ attributeName }) => attributeName === "data-margin-discussions")) apply();
    });
    if (doc) moved.observe(doc, { attributes: true, attributeFilter: ["data-margin-discussions", "style"] });
    // A block over it turned into another stays in its place, and so does all it holds.
    const turned = holders.length ? new MutationObserver(apply) : null;
    for (const holder of holders) turned!.observe(holder, { attributes: true, attributeFilter: ["data-block-type"] });
    return () => {
      live = false;
      stopPage();
      stopHost();
      moved.disconnect();
      turned?.disconnect();
      flushHeldStyleWrites();
      clear();
    };
  }); }, [ref, columnsWidth, wide]);
}

/** The blocks a database stands in, the nearest first and the page's own last. */
function holdersOf(block: HTMLElement) {
  const holders: HTMLElement[] = [], over = (element: HTMLElement) => element.parentElement?.closest<HTMLElement>("[data-block-id][data-block-type]");
  for (let holder = over(block); holder; holder = over(holder)) holders.push(holder);
  return holders;
}

/** How far a block starts past the page's own one over it, the way the app reads. */
function indentUnder(top: HTMLElement, block: HTMLElement) {
  const outer = top.getBoundingClientRect(), inner = block.getBoundingClientRect();
  return appReadsFromRight() ? outer.right - inner.right : inner.left - outer.left;
}

/** What a reader's table keeps after its last column: the width of the "+" and "⋯" an editor has there. */
const READER_ROOM = 64;

/** The least centred margin a wide table is laid by. */
const CENTRED_MARGIN_FROM = 88.5;

/** How a view's box is drawn: across the page by its measures and its box's width (room), its block's start past the text's (indent), a reader's rows as wide as its lines, in its box (`over` short of it), or as it is (null). */
type WideDrawing = { offset: number; pageWidth: number; edge: number; indent: number; room: number; gutterRoom: number; lines: number } | { boxed: true; over: number } | null;
const isBoxed = (drawing: WideDrawing): drawing is { boxed: true; over: number } => drawing !== null && "boxed" in drawing;

// The motion each table waits for before it takes the place it settles at.
const awaited = new WeakMap<HTMLElement, Animation>();

/**
 * Where a table across the page stands while a side peek's room moves: the
 * margin before its first column, its edge and its row controls' margin
 * (--page-wide-gutter-room, DatabaseTableChrome) as they were, taken again
 * as the motion ends; its width follows the page. The margins a motion
 * passes through are gone a frame later: a page with discussions beside its
 * text went 233, 68, 42 and 104 as a peek opened, the row controls — whose
 * width inherits into every element of the table — 86, 68, 42 and 86 wide,
 * each change restyling all of a 60-row table's 5,000 elements; and as the
 * text glides with the motion (docStartGlide.ts), its first column moved
 * every frame and its rows were laid out again each time. Either way some
 * 90 ms a frame on the NAS condition at CPU ×2, what was typed or pressed
 * then waiting behind them. Nothing while it is not across the page.
 */
function heldAcross(scroller: HTMLElement, again: () => void) {
  const motion = peekRoomMotion();
  if (!motion || scroller.dataset.pageWide !== "true") return null;
  const read = (name: string) => parseFloat(scroller.style.getPropertyValue(name));
  const held = { offset: read("--page-wide-offset"), edge: read("--page-wide-edge"), gutterRoom: read("--page-wide-gutter-room"), indent: read("--page-wide-indent") || 0 };
  if (![held.offset, held.edge, held.gutterRoom].every(Number.isFinite)) return null;
  const lines = parseFloat(gridOf(scroller)?.style.getPropertyValue("--table-lines") ?? "") || 0;
  if (awaited.get(scroller) !== motion) {
    awaited.set(scroller, motion);
    motion.finished.then(again, again);
  }
  return { ...held, lines };
}

const gridOf = (scroller: HTMLElement) => scroller.querySelector<HTMLElement>(":scope > [role='grid']");

// Each database's last worked out (by its inline section, which its views share).
const carried = new WeakMap<Element, WideDrawing>();

/**
 * A view put in another's place starts drawn as the last was worked out where
 * it is sure to be drawn so: in its box, or across the page when its own
 * columns alone need more than its box holds. Worked out after its first
 * layout (above), a timeline beside its table was laid out in its box, then
 * styled and laid out again across the page, ~40 ms at CPU ×2 inside its view
 * tab's press; written before it, its first layout is the one drawn and the
 * same values worked out change nothing (writeWide).
 */
function carryWideOver(scroller: HTMLElement | null, columnsWidth: number, wide: boolean) {
  const section = scroller?.closest<HTMLElement>('[data-placement="inline"]');
  if (!scroller || !section || scroller.dataset.pageWide !== undefined || !carried.has(section)) return;
  const last = carried.get(section) ?? null;
  if (!wide ? isBoxed(last) : last !== null && !isBoxed(last) && columnsWidth > last.room) writeWide(scroller, last);
}

/**
 * Marks and sizes a scroller as `drawing` says, changing only what differs,
 * which would restyle it all; what it changed is handed down again to the
 * boxes under it that take it (handDownAgain).
 */
function writeWide(scroller: HTMLElement, drawing: WideDrawing) {
  const boxed = isBoxed(drawing) ? drawing : null, across = drawing !== null && !isBoxed(drawing) ? drawing : null;
  const mark = across ? "true" : boxed ? "boxed" : undefined;
  let changed = false;
  if (scroller.dataset.pageWide !== mark) {
    changed = true;
    if (mark === undefined) delete scroller.dataset.pageWide;
    else scroller.dataset.pageWide = mark;
  }
  const values: Record<string, string | null> = {
    "--page-wide-offset": across && `${across.offset}px`, "--page-wide-width": across && `${across.pageWidth}px`,
    "--page-wide-edge": across && `${across.edge}px`, "--page-wide-reach": across && `${across.offset + across.edge}px`,
    "--page-wide-gutter-room": across && `${across.gutterRoom}px`, "--page-wide-indent": across?.indent ? `${across.indent}px` : null, "--page-wide-over": boxed?.over ? `${boxed.over}px` : null,
  };
  for (const [name, value] of Object.entries(values)) {
    if ((scroller.style.getPropertyValue(name) || null) === value) continue;
    changed = true;
    if (value === null) scroller.style.removeProperty(name);
    else scroller.style.setProperty(name, value);
  }
  if (changed) handDownAgain(scroller);
  // A table is given the room before its first column on itself, as the
  // stylesheet works it out on the scroller: WebKit (the Mac app, Safari, iOS)
  // kept what the table took of it with `inherit` as it changed, its first
  // column where the page's earlier width put it.
  const table = gridOf(scroller);
  const ofTable: Record<string, string | null> = {
    "--table-scroll-pad": across && `calc(${across.offset + across.edge}px - var(--table-gutter-width))`,
    "--table-lines": across?.lines ? `${across.lines}px` : null,
  };
  for (const [name, value] of table ? Object.entries(ofTable) : []) {
    if ((table!.style.getPropertyValue(name) || null) === value) continue;
    if (value === null) table!.style.removeProperty(name);
    else table!.style.setProperty(name, value);
  }
}

/** Blink (Chrome, Edge, Android's web views): its user agent names Chrome, a headless one's HeadlessChrome; WebKit's (Safari, the Mac app, iOS) and Gecko's don't. */
const laysOutAroundScrollbars = typeof navigator !== "undefined" && /Chrome\//u.test(navigator.userAgent);

/**
 * How wide a table's "+ ⋯" after its last column is drawn: its buttons from
 * the cell's start, or the new column's box while it is open. The cell itself
 * stretches to the table's end, so it is not read.
 */
function addColumnWidth(table: Element) {
  const cell = table.querySelector<HTMLElement>("[data-table-add-property]");
  if (!cell) return 0;
  const box = cell.getBoundingClientRect();
  if (cell.dataset.open === "true") return box.width;
  const rtl = getComputedStyle(cell).direction === "rtl";
  let end = parseFloat(getComputedStyle(cell).minWidth) || 0;
  for (const child of cell.children) {
    const own = child.getBoundingClientRect();
    end = Math.max(end, rtl ? box.right - own.left : own.right - box.left);
  }
  return end;
}

/**
 * How far inside the page a box starts: from its left, or from its right where the app reads from there, the scroll bar aside.
 * Measured on what scrolls, not on what shows: read from the right, a page whose scroll bar comes is moved by its width until the
 * table is laid again, and a table laid by that place would keep the page there.
 */
function startGap(page: HTMLElement, box: DOMRect) {
  const inner = page.getBoundingClientRect().left + page.clientLeft - page.scrollLeft;
  return appReadsFromRight() ? inner + page.clientWidth - box.right : box.left - inner;
}

/** How far before the middle the page's text starts for the discussions beside it (PageView). */
function marginShift(page: HTMLElement, element: Element) {
  const doc = element.closest<HTMLElement>('[data-margin-discussions="true"]');
  if (!doc) return 0;
  return Math.max(0, (page.clientWidth - doc.offsetWidth) / 2 - startGap(page, doc.getBoundingClientRect()));
}
