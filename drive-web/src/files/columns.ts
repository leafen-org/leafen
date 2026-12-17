// The columns a list has room for, in the original's measures: the name keeps
// its least width, the columns go from the last on as the list narrows — the
// one the list is about last of all —, and with room to spare they widen and
// the row's quick buttons come.
import { useLayoutEffect, useState, type RefObject } from "react";

export type Column =
  | "owner" | "modified" | "changed" | "size" | "sharedBy" | "sharedDate" | "reason" | "location" | "origin" | "opened" | "trashed" | "recency" | "used"
  | "activity";

/** Each column's width, and how much wider it gets with room to spare; the reason why a file is suggested shares the name's room, this its least. */
const widths: Record<Column, [number, number]> = {
  owner: [156, 75], sharedBy: [156, 75], modified: [140, 75], changed: [140, 75], opened: [140, 75], sharedDate: [144, 56], recency: [144, 62],
  trashed: [140, 75], size: [88, 0], used: [140, 0], location: [140, 75], origin: [140, 75], reason: [399, 0], activity: [256, 64],
};
/**
 * The name's least width, as the original's lists keep it: 413 in most, 514 in those about who shared a file or when it was opened,
 * and 499 beside the reason a file is suggested, which takes the rest of their room less 100.
 */
const nameLeast = (columns: Column[]) =>
  columns.includes("reason") ? 499 : columns.some((column) => column === "sharedBy" || column === "recency" || column === "activity") ? 514 : 413;
/** The Activity list's end holds the button that deals with an item and its menu at every width, as the original's (192). */
const endsWide = (columns: Column[]) => columns.includes("activity");
/** The room the name gives the reason beside it, as the original's: their room halved, the name 100 the wider. */
const REASON_LESS = 100;
const END = 48;
/** The gap the original keeps before the last column (the sort button, a row's menu). */
const GAP = 6;
const BUTTONS = 144;
/** What the rows' sides take of it (2 and 3 in each row), less than the list's own. */
const SIDES = -3;

/** The columns shown, whether they are wide, and whether the end keeps its buttons at every width (the Activity list's). */
export type Fit = { columns: Column[]; wide: boolean; ends?: boolean };

/**
 * The columns that fit: they go from the last on, the one the list is about last of all, or in the order `keep` gives from its end;
 * with every one shown and their spare room too, they widen — the original's measures (My Drive narrow to 1135 and wide from 1142,
 * the trash's place shown from 988 and wide from 1357, Recent's place from 1093, the shared list wide from 1140).
 */
export function fitting(columns: Column[], main: Column | undefined, width: number, keep?: Column[]): Fit {
  const shown = [...columns];
  const name = nameLeast(columns);
  const always = endsWide(columns) ? BUTTONS : 0;
  const least = () => SIDES + name + END + GAP + always + shown.reduce((sum, column) => sum + widths[column][0], 0);
  while (shown.length && least() > width) {
    const drop = keep ? [...keep].reverse().find((column) => shown.includes(column)) : undefined;
    let last = shown.length - 1;
    while (last > 0 && shown[last] === main) last--;
    shown.splice(drop ? shown.indexOf(drop) : last, 1);
  }
  const spare = columns.reduce((sum, column) => sum + widths[column][1], BUTTONS - always);
  return { columns: shown, wide: shown.length === columns.length && least() + spare <= width, ends: always > 0 };
}

/** The grid the rows are in. */
export function gridOf({ columns, wide, ends }: Fit, bare?: boolean) {
  const width = (column: Column) => widths[column][0] + (wide ? widths[column][1] : 0);
  const buttons = wide || ends ? BUTTONS : 0;
  const end = bare ? [] : [`${END + GAP + buttons}px`];
  const fixed = columns.filter((column) => column !== "reason").map(width);
  // Beside the reason, the name takes half the room the others leave and 50 more, the reason the rest.
  const name = columns.includes("reason")
    ? `calc((100% - ${fixed.reduce((sum, each) => sum + each, bare ? 0 : END + GAP + buttons)}px) / 2 + ${REASON_LESS / 2}px)`
    : "minmax(0, 1fr)";
  return [name, ...columns.map((column) => (column === "reason" ? "minmax(0, 1fr)" : `${width(column)}px`)), ...end].join(" ");
}

/** What fits in a list as wide as `box`, followed as it changes. */
export function useFit(box: RefObject<HTMLDivElement | null>, columns: Column[], main: Column | undefined, layout: string, keep?: Column[]): Fit {
  const [width, setWidth] = useState(0);
  const key = columns.join(" ");
  useLayoutEffect(() => {
    if (!box.current) return;
    // Only a width that fits otherwise draws the list again.
    const measure = () => {
      const now = box.current?.clientWidth ?? 0;
      setWidth((was) => (was && JSON.stringify(fitting(columns, main, was, keep)) === JSON.stringify(fitting(columns, main, now, keep)) ? was : now));
    };
    measure();
    const watch = new ResizeObserver(measure);
    watch.observe(box.current);
    return () => watch.disconnect();
    // The columns by their names.
  }, [box, key, main, layout]); // eslint-disable-line react-hooks/exhaustive-deps
  return width ? fitting(columns, main, width, keep) : { columns, wide: false, ends: endsWide(columns) };
}
