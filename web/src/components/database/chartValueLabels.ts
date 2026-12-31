import { chartTextWidth } from "./ChartLegend";

/** A value written over a column or a line's point, or beside a sideways bar. */
export type ChartValueLabel = {
  /** Its own among the chart's labels, and its group's. */
  key: string; group: string;
  text: string;
  /** Where its middle stands across, or its start beside a bar (`beside`), and its baseline. */
  x: number; y: number;
  beside?: boolean;
  /** How far its bar or point reaches: of two labels in each other's way the farther one's stays. */
  reach: number;
};

/** Two baselines this far apart are two lines, 4 between their digits: their labels are not in each other's way. */
const LINE_APART = 13;
/** What two labels on one line keep between them; numbers of one digit still read apart at 2 where that leaves room for them all. */
const APART = 4, DIGITS_APART = 2;

type Box = { label: ChartValueLabel; index: number; start: number; end: number };

/**
 * The value labels that show: all of them where each is clear of the others,
 * else those that are, the rest left to their group's tip. The farthest
 * reaching go first, then from the start on, so a chart too narrow for them
 * all names its highest bars and every second or third of those as high.
 */
export function chartLabelsClear(labels: readonly ChartValueLabel[]): ChartValueLabel[] {
  const boxes = labels.flatMap((label, index) => {
    if (!label.text) return [];
    const width = chartTextWidth(label.text), start = label.beside ? label.x : label.x - width / 2;
    return [{ label, index, start, end: start + width }];
  }).sort((a, b) => b.label.reach - a.label.reach || a.index - b.index);
  const all = clear(boxes, (a, b) => a.label.text.length === 1 && b.label.text.length === 1 ? DIGITS_APART : APART);
  return (all.length === boxes.length ? all : clear(boxes, () => APART)).sort((a, b) => a.index - b.index).map(({ label }) => label);
}

function clear(boxes: readonly Box[], apart: (a: Box, b: Box) => number) {
  // The labels kept so far by the line of the chart their baselines fall in: only those of the lines around can be in the way.
  const lines = new Map<number, Box[]>();
  return boxes.filter((box) => {
    const line = Math.floor(box.label.y / LINE_APART);
    if ([line - 1, line, line + 1].some((near) => lines.get(near)?.some((other) => Math.abs(other.label.y - box.label.y) < LINE_APART
      && Math.max(other.start - box.end, box.start - other.end) < apart(box, other)))) return false;
    const kept = lines.get(line);
    if (kept) kept.push(box); else lines.set(line, [box]);
    return true;
  });
}
