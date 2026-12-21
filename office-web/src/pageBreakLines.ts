// Where a sheet's printed pages end, and where they do once the person has dragged a line between two (PageBreaks.tsx):
// rows and columns by their places from 0, a line being before the first row or column of the page after it.
import { rangeOf } from "./menus/sheetCells";

export type Axis = "row" | "column";
/** The person's own breaks, and the percent the sheet is printed at. */
export type Breaks = { rows: number[]; columns: number[]; scale: number };
/** The pages as the engine lists them (file.printPreview): the cells of each, and the percent it is printed at. */
export type PageList = { range: string; scale: number }[];
/** What is printed, from its first row or column up to `end`, and where its pages after the first start. */
export type Edges = Record<Axis, { start: number; end: number; starts: number[] }>;

export function edgesOf(pages: PageList): Edges {
  const ranges = pages.map(({ range }) => rangeOf(range));
  const along = (which: 0 | 1) => {
    const starts = [...new Set(ranges.map(({ from }) => from[which] - 1))].sort((one, other) => one - other);
    return { start: starts[0], end: Math.max(...ranges.map(({ to }) => to[which])), starts: starts.slice(1) };
  };
  return { column: along(0), row: along(1) };
}

/** The place whose edge in `sizes` is nearest to `at`, past the first. */
export function nearest(sizes: number[], at: number): number {
  let best = 1;
  for (let place = 1; place < sizes.length; place += 1) if (Math.abs(sizes[place] - at) < Math.abs(sizes[best] - at)) best = place;
  return best;
}

/**
 * The breaks once the line before `from` is let go before `to`: there a break of the person's own, in place of it and
 * of those it was dragged over. Dragged further on, all from the line before it fits one page: smaller by as much as
 * that is longer than what the page held, as the engine then finds out (`within`, the two lines). Let go at the end of
 * what is printed, no line is left there.
 */
export function afterDrag(breaks: Breaks, edges: Edges, sizes: number[], axis: Axis, from: number, to: number):
  { breaks: Breaks; /** Where this axis' pages start, as far as it is known before they are laid out. */ starts: number[]; within: [number, number] | null } {
  const which = axis === "row" ? "rows" : "columns";
  const { start, end, starts } = edges[axis];
  const over = (at: number) => at === from || (at > Math.min(from, to) && at < Math.max(from, to));
  const kept = breaks[which].filter((at) => !(to > from ? over(at) : at === from));
  const own = to >= end ? kept : [...new Set([...kept, to])].sort((one, other) => one - other);
  const ends = to >= end ? [] : [to];
  const left = [...new Set([...starts.filter((at) => !over(at)), ...ends])].sort((one, other) => one - other);
  if (to < from) return { breaks: { ...breaks, [which]: own }, starts: left, within: null };
  const before = starts.filter((at) => at < from).at(-1) ?? start;
  const held = sizes[from] - sizes[before], wanted = sizes[Math.min(to, end)] - sizes[before];
  // The page held at least as much as stood on it; where a break of the person's own ended it, maybe more.
  const most = Math.max(10, Math.ceil((breaks.scale * held) / wanted));
  const scale = breaks[which].includes(from) ? breaks.scale : most;
  return { breaks: { ...breaks, [which]: own, scale }, starts: left, within: [before, Math.min(to, end)] };
}
