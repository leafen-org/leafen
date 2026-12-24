import { inlineScrolled, readsRightToLeft } from "@/lib/readingDirection";

/**
 * How far into a timeline's days, from their start edge along the reading
 * direction, the table laid over them reaches; 0 with it shut. The days
 * shown start past it: arrows and pulled-out titles stand beside
 * the table's edge.
 */
export function timelineTableCover(scroller: HTMLElement) {
  const table = scroller.parentElement?.querySelector("[data-timeline-table-pane]");
  if (!table) return 0;
  const view = scroller.getBoundingClientRect(), pane = table.getBoundingClientRect();
  return Math.max(0, readsRightToLeft(scroller) ? view.right - pane.left : pane.right - view.left);
}

/**
 * How far the days run under the page's margin before the box the timeline
 * stands in: on a database's own page its days start at the window's edge,
 * 96px before the text (DatabaseTimelineCore .timelineScroll); in a page's
 * text, 0.
 */
export function timelineMarginBleed(scroller: HTMLElement) {
  const box = scroller.parentElement;
  if (!box) return 0;
  const view = scroller.getBoundingClientRect(), own = box.getBoundingClientRect();
  return Math.max(0, readsRightToLeft(scroller) ? view.right - own.right : own.left - view.left);
}

/**
 * The time ‹ or › brings to the middle of a timeline's box: half the days
 * shown — past a table laid over them — before or after the time in its
 * middle now, from wherever its viewer has scrolled it, at every zoom alike.
 * `timeAt` reads the time a number of columns from the window's start.
 */
export function timelineSteppedMiddle(scroller: HTMLElement, direction: 1 | -1, dayWidth: number, timeAt: (columns: number) => number) {
  const half = (scroller.clientWidth - timelineTableCover(scroller)) / 2;
  return timeAt((inlineScrolled(scroller) + scroller.clientWidth / 2 + direction * half) / dayWidth);
}

// How near an end of its window the shown days come before it is drawn again
// around them: under 1000px, and nearer where its window is short.
const NEAR_END = 1000;

/** Whether the days shown have come that near an end of their window. */
export function timelineNearsEnd(scroller: HTMLElement) {
  const before = inlineScrolled(scroller), room = scroller.scrollWidth - scroller.clientWidth;
  return Math.min(before, room - before) < Math.min(NEAR_END, room / 3);
}
