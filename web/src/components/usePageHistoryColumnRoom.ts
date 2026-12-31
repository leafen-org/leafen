import { type RefObject, useLayoutEffect } from "react";

/** How wide the page behind a version's history is when it lays itself out with 96px sides: under 708 + 2 × 96. */
const NARROW_PAGE = 900;

/**
 * The row an inline database takes in a version's preview: the database's box spans the preview's width W inside its
 * scroll bar. While the page behind the history is narrower than 900 (the
 * window less its sidebar, its scroll bar in), it keeps 96px sides, and so
 * does the box: the row is min(900, W − 192) (333 at 860, 573 at 1100 with
 * the sidebar open, 473 at 1000 with it open). From 900 on the box's row is
 * the preview's column, min(900, W − 40) (625 at 1000 with the sidebar
 * closed, 805 at 1180 with it open), padded by what is left of W on either
 * side. The table scrolls on past the row by that side.
 */
export function pageHistoryDatabaseRow(previewWidth: number, pageBehindWidth: number) {
  const column = Math.min(900, previewWidth - 40);
  const row = pageBehindWidth < NARROW_PAGE ? Math.min(900, previewWidth - 192) : column;
  const side = pageBehindWidth < NARROW_PAGE ? Math.max(96, (previewWidth - 900) / 2) : (previewWidth - column) / 2;
  return { row: Math.max(row, 0), side: Math.max(side, 0) };
}

/**
 * Keeps on a version's column the row its inline databases take
 * (`--history-database-row`) and how far their tables scroll on past it
 * (`--history-database-side`), from the canvas it reads in — its width inside
 * its scroll bar — and the page the history stands over
 * (PageHistoryDatabaseRow.module.css). Beside them, what the canvas leaves on
 * either side of the column (`--history-side`), where the speech bubbles of
 * its comments stand (PageHistoryChangeMarks.module.css).
 */
export function usePageHistoryColumnRoom(ref: RefObject<HTMLElement | null>) {
  useLayoutEffect(() => {
    const column = ref.current, canvas = column?.parentElement;
    if (!column || !canvas) return;
    const page = document.querySelector<HTMLElement>("[data-app-main]");
    const keep = () => {
      const { row, side } = pageHistoryDatabaseRow(canvas.clientWidth, page?.getBoundingClientRect().width ?? Number.POSITIVE_INFINITY);
      column.style.setProperty("--history-database-row", `${row}px`);
      column.style.setProperty("--history-database-side", `${side}px`);
      column.style.setProperty("--history-side", `${Math.max(0, (canvas.clientWidth - column.offsetWidth) / 2)}px`);
    };
    keep();
    const observer = new ResizeObserver(keep);
    observer.observe(canvas);
    if (page) observer.observe(page);
    return () => observer.disconnect();
  }, [ref]);
}
