// The columns a list has room for: the name keeps its least width, the columns
// go from the last on as the list narrows — the one the list is about last of
// all —, and with room to spare they widen and the row's quick buttons come.
import { useLayoutEffect, useState, type RefObject } from "react";

export type Column =
  | "owner" | "modified" | "changed" | "size" | "sharedBy" | "sharedDate" | "reason" | "location" | "origin" | "opened" | "trashed" | "recency" | "used"
  | "activity";

/** Each column's width, and how much wider it gets with room to spare; the reason why a file is suggested shares the name's room, this its least and the name's. */
const widths: Record<Column, [number, number]> = {
  owner: [156, 75], sharedBy: [156, 75], modified: [140, 75], changed: [140, 75], opened: [140, 75], sharedDate: [144, 56], recency: [144, 62],
  trashed: [140, 75], size: [88, 0], used: [140, 0], location: [140, 75], origin: [140, 75], reason: [399, 0], activity: [256, 64],
};
/** How much wider the name is where a file listed carries a label, whose chips stand after its name. */
const LABELS = 100;
/** The name's least width: 414, 514 in the Activity list, and 399 beside the reason a file is suggested, as wide as the reason. */
const nameLeast = (columns: Column[], labelled: boolean) => (columns.includes("activity") ? 514 : (columns.includes("reason") ? 399 : 414) + (labelled ? LABELS : 0));
/** The Activity list's end holds the button that deals with an item and its menu at every width (192). */
const endsWide = (columns: Column[]) => columns.includes("activity");
const END = 48;
/** The gap kept before the last column (the sort button, a row's menu). */
const GAP = 6;
const BUTTONS = 144;
/** What the rows' sides take of it (2 and 3 in each row), less than the list's own. */
const SIDES = -3;

/** The columns shown, whether they are wide, whether the end keeps its buttons at every width (the Activity list's), and whether a file listed carries a label. */
export type Fit = { columns: Column[]; wide: boolean; ends?: boolean; labelled?: boolean };

/**
 * The columns that fit: they go from the last on, the one the list is about last of all, or in the order `keep` gives from its end;
 * with every one shown and their spare room too, they widen (My Drive has its owner from 761, its sizes from 849 and widens from
 * 1143; the trash has the owner from 621, when each went in from 761 and its place from 989; each 100 later with a label listed).
 */
export function fitting(columns: Column[], main: Column | undefined, width: number, keep?: Column[], labelled = false): Fit {
  const shown = [...columns];
  const name = nameLeast(columns, labelled);
  const always = endsWide(columns) ? BUTTONS : 0;
  const least = () => SIDES + name + END + GAP + always + shown.reduce((sum, column) => sum + widths[column][0], 0);
  while (shown.length && least() > width) {
    const drop = keep ? [...keep].reverse().find((column) => shown.includes(column)) : undefined;
    let last = shown.length - 1;
    while (last > 0 && shown[last] === main) last--;
    shown.splice(drop ? shown.indexOf(drop) : last, 1);
  }
  const spare = columns.reduce((sum, column) => sum + widths[column][1], BUTTONS - always);
  return { columns: shown, wide: shown.length === columns.length && least() + spare <= width, ends: always > 0, labelled };
}

/** The grid the rows are in. */
export function gridOf({ columns, wide, ends, labelled }: Fit, bare?: boolean) {
  const width = (column: Column) => widths[column][0] + (wide ? widths[column][1] : 0);
  const buttons = wide || ends ? BUTTONS : 0;
  const end = bare ? [] : [`${END + GAP + buttons}px`];
  const fixed = columns.filter((column) => column !== "reason").map(width);
  // Beside the reason, the name takes half the room the others leave, and what the labels need over it, the reason the rest.
  const name = columns.includes("reason")
    ? `calc((100% - ${fixed.reduce((sum, each) => sum + each, bare ? 0 : END + GAP + buttons)}px) / 2 + ${labelled ? LABELS / 2 : 0}px)`
    : "minmax(0, 1fr)";
  return [name, ...columns.map((column) => (column === "reason" ? "minmax(0, 1fr)" : `${width(column)}px`)), ...end].join(" ");
}

/** What fits in a list as wide as `box`, followed as it changes; `labelled` where one of its files shows a label. */
export function useFit(box: RefObject<HTMLDivElement | null>, columns: Column[], main: Column | undefined, layout: string, keep?: Column[], labelled = false): Fit {
  const [width, setWidth] = useState(0);
  const key = columns.join(" ");
  useLayoutEffect(() => {
    if (!box.current) return;
    // Only a width that fits otherwise draws the list again.
    const measure = () => {
      const now = box.current?.clientWidth ?? 0;
      const fit = (at: number) => JSON.stringify(fitting(columns, main, at, keep, labelled));
      setWidth((was) => (was && fit(was) === fit(now) ? was : now));
    };
    measure();
    const watch = new ResizeObserver(measure);
    watch.observe(box.current);
    return () => watch.disconnect();
    // The columns by their names.
  }, [box, key, main, layout, labelled]); // eslint-disable-line react-hooks/exhaustive-deps
  return width ? fitting(columns, main, width, keep, labelled) : { columns, wide: false, ends: endsWide(columns), labelled };
}
