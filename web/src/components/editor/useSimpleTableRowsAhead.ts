import { type RefObject, useLayoutEffect } from "react";
import { inSlices } from "@/lib/afterPress";

const ROW = '[role="row"]';
// A table that leaves its rows out of view unlaid (NativeTiptap.module.css).
const TABLE = '[role="table"][data-table-large="true"]:not([data-table-merged="true"])';
/** How far past the view, up and down, its rows are laid out (px): more than a page thrown fast goes between two frames. */
const AHEAD = 3_000;
/** The cells laid out at once, as rows come in or the page scrolls to them; more than these, as in a table of many columns, follow in slices. */
const CELLS_AT_ONCE = 1_500;
/** The cells of rows laid out together in a slice: each time the browser lays out, it looks over the whole table. */
const CELLS_TOGETHER = 60;
/** How soon after a table changed, or began to come in, its rows ahead are looked for (ms): once for what changes meanwhile. */
const SOON = 100;

/** The first of `count` things in order, from the top down, whose foot is past `line`; `count` where none's is. */
function firstPast(count: number, line: number, foot: (index: number) => number) {
  let from = 0, to = count;
  while (from < to) {
    const middle = (from + to) >> 1;
    if (foot(middle) > line) to = middle;
    else from = middle + 1;
  }
  return from;
}

/** The rows of `table` in view or within AHEAD of it, those nearest the view's top first. */
function rowsAround(table: Element): HTMLElement[] {
  // A table in a closed toggle or tab stands nowhere.
  if (!table.getBoundingClientRect().height) return [];
  // The rows stand each in a box of its own in one list.
  let row = table.querySelector(ROW)?.parentElement;
  while (row && row !== table && row.parentElement?.childElementCount === 1) row = row.parentElement;
  const lines = row && row !== table ? row.parentElement?.children : null;
  if (!lines) return [];
  const foot = (index: number) => lines[index].getBoundingClientRect().bottom;
  const from = firstPast(lines.length, -AHEAD, foot), at = firstPast(lines.length, 0, foot), to = firstPast(lines.length, window.innerHeight + AHEAD, foot);
  const around: HTMLElement[] = [];
  const take = (index: number) => {
    const line = index >= from && index <= to ? lines[index]?.querySelector<HTMLElement>(ROW) : null;
    if (line) around.push(line);
  };
  for (let away = 0; at + away <= to || at - away > from; away += 1) {
    take(at + away);
    take(at - away - 1);
  }
  return around;
}

/**
 * Has a large simple table's rows laid out before they come into view. Its
 * rows out of view hold a one-line row's place till they are laid out
 * (NativeTiptap.module.css), which Safari and Firefox do only once they are in
 * view and Chrome a page and a half ahead: on a page scrolled fast, rows of
 * several lines came in at one line's height and, a frame later, pushed those
 * under them down. Those within AHEAD of the view are marked to be laid out
 * instead (data-near), as the page scrolls and as a table comes in or changes —
 * a long one comes in over some seconds, and may be scrolled from the first;
 * the browser keeps the height each had for when it is let go of.
 */
export function useSimpleTableRowsAhead(scrollerRef: RefObject<HTMLElement | null>) {
  useLayoutEffect(() => {
    const scroller = scrollerRef.current;
    if (!scroller) return undefined;
    const near = new Set<HTMLElement>();
    let slices = new AbortController(), soon = 0;
    const mark = (line: HTMLElement) => {
      near.add(line);
      line.dataset.near = "true";
    };
    const lookAhead = () => {
      slices.abort();
      const table = scroller.querySelector(TABLE), around = table ? rowsAround(table) : [], kept = new Set(around);
      for (const line of near) if (!kept.has(line)) {
        near.delete(line);
        delete line.dataset.near;
      }
      const lacking = around.filter((line) => !near.has(line)), columns = Math.max(1, Number(table?.getAttribute("aria-colcount")));
      lacking.splice(0, Math.floor(CELLS_AT_ONCE / columns)).forEach(mark);
      if (!lacking.length) return;
      const together: HTMLElement[][] = [], each = Math.max(1, Math.floor(CELLS_TOGETHER / columns));
      while (lacking.length) together.push(lacking.splice(0, each));
      slices = new AbortController();
      void inSlices(together, (lines) => {
        lines.forEach(mark);
        // Laid out here, so a slice is as long as what it had laid out.
        lines[0].getBoundingClientRect();
      }, { signal: slices.signal });
    };
    const scrolled = (event: Event) => {
      // The table's own scrolling, sideways, brings no row.
      if (event.target !== scroller && event.target instanceof Node && event.target.contains(scroller)) lookAhead();
    };
    const changed = new ResizeObserver(() => {
      soon ||= window.setTimeout(() => {
        soon = 0;
        lookAhead();
      }, SOON);
    });
    document.addEventListener("scroll", scrolled, { capture: true, passive: true });
    changed.observe(scroller);
    return () => {
      document.removeEventListener("scroll", scrolled, true);
      changed.disconnect();
      window.clearTimeout(soon);
      slices.abort();
      for (const line of near) delete line.dataset.near;
    };
  }, [scrollerRef]);
}
