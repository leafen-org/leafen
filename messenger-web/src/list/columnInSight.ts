import { inlineSign, sidesOf } from "@leafen/shared-web/readingSides";

/** Scrolls a list across until a column of it can be seen whole — its start,
 * where it is wider than what is shown —, clear of the first where that stays
 * put (stuck). */
export function columnInSight(page: HTMLElement, column: string, stuck: boolean) {
  const cell = page.querySelector<HTMLElement>(`[data-column="${CSS.escape(column)}"]`);
  const first = cell?.parentElement?.firstElementChild as HTMLElement | undefined;
  if (!cell || !first || (stuck && cell === first)) return;
  const [shown, at] = [sidesOf(page.getBoundingClientRect()), sidesOf(cell.getBoundingClientRect())];
  const start = shown.start + (stuck ? first.offsetWidth : 0);
  const past = at.start < start || at.end - at.start > shown.end - start ? at.start - start : Math.max(0, at.end - shown.end);
  // The first column's lines begin a little in from the edge: there, it is scrolled all the way back.
  if (past) page.scrollLeft = cell === first ? 0 : page.scrollLeft + past * inlineSign();
}
