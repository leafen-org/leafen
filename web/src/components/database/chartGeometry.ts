import type { ChartCategory } from "./chartViewSeries";
import type { ChartGroupStyle, ChartSettings } from "./chartViewSettings";
import { chartTickStep } from "./chartCategoryAxis";

export function truncatedLabel(label: string, length = 14) {
  return label.length > length ? `${label.slice(0, length - 1)}…` : label;
}

/**
 * A size a chart part takes at each of its heights (300, 400, 600,
 * 800 for 작게 to 아주 크게), read at any other height along the lines
 * between them: in proportion under the first, on the last line's slope
 * past the last.
 */
export function sizeAtChartHeight(height: number, sizes: readonly (readonly [number, number])[]) {
  const [firstHeight, firstSize] = sizes[0];
  if (height <= firstHeight) return (firstSize * height) / firstHeight;
  const after = sizes.findIndex(([at]) => at >= height);
  const [fromHeight, fromSize] = sizes[after === -1 ? sizes.length - 2 : after - 1];
  const [toHeight, toSize] = sizes[after === -1 ? sizes.length - 1 : after];
  return fromSize + ((toSize - fromSize) * (height - fromHeight)) / (toHeight - fromHeight);
}

function niceStep(rough: number) {
  if (!Number.isFinite(rough) || rough <= 0) return 1;
  const magnitude = 10 ** Math.floor(Math.log10(rough));
  const normalized = rough / magnitude;
  const step = normalized <= 1 ? 1 : normalized <= 2 ? 2 : normalized <= 5 ? 5 : 10;
  return step * magnitude;
}

const exact = (value: number) => Number(value.toPrecision(12));
/**
 * A tick rid of what adding steps leaves over: zero where only that keeps it off zero, else kept to six digits past
 * its step's first, however small or large — ticks 1e-7 apart stay apart, as their bars do, and a date's
 * milliseconds stay whole.
 */
const clean = (tick: number, step: number) => {
  if (Math.abs(tick) < step / 1e6) return 0;
  const digits = Math.floor(Math.log10(Math.abs(tick))) - Math.floor(Math.log10(step)) + 7;
  return Number(tick.toPrecision(Math.min(100, Math.max(1, digits))));
};
/** The most ticks an axis draws: a step that cannot move along its values ends the ticks sooner. */
const MAX_TICKS = 1000;

/** The multiples of its power of ten an axis's step may take, from the least. */
const STEP_MULTIPLES = [1, 1.2, 1.5, 2, 2.5, 3, 4, 5, 6, 8, 10];

/**
 * The steps an axis may take from `rough` on, the least first: the multiples of
 * its power of ten, then of each next power — only whole ones when `whole`,
 * where any step under 1 is 1. Only finite steps: the powers end where they
 * leave the numbers a value can hold (past about 1e308, or a rough step too
 * small to have a power of ten), so values that wide or that near zero get the
 * steps there are, maybe none, and the search always ends.
 */
function stepsFrom(rough: number, whole: boolean): number[] {
  const steps: number[] = [];
  if (!Number.isFinite(rough) || rough <= 0) return steps;
  let magnitude = exact(10 ** Math.floor(Math.log10(rough)));
  if (magnitude > rough) magnitude = exact(magnitude / 10);
  for (let power = magnitude; steps.length < 40 && power > 0 && Number.isFinite(power); power = exact(power * 10)) {
    const multiples = !whole ? STEP_MULTIPLES : power <= 0.1 ? [1 / power] : power === 1 ? STEP_MULTIPLES.filter(Number.isInteger) : STEP_MULTIPLES;
    for (const multiple of multiples) {
      const step = exact(multiple * power);
      if (Number.isFinite(step) && step >= rough && step > (steps[steps.length - 1] ?? 0)) steps.push(step);
    }
  }
  return steps;
}

/**
 * The chart's own axis when nothing sets its range: five ticks from zero, the
 * step a quarter of the span rounded up to 1, 1.2, 1.5, 2, 2.5, 3, 4, 5, 6, 8 or
 * 10 times its power of ten — 5 → 2, 10 → 3, 23 → 6, 27 → 8, 44 → 12, 48 →
 * 15, 130 → 40, 0.45 → 0.12 — whole unless a quarter of the span is under 0.3
 * (0.5 → 0.15, 1.1 → 0.3) or `fractions` lets it be one (values read as
 * percents step by their hundredths as by whole ones: 1.23 → 0.4, 123% by 40%),
 * or the values are counts, a whole step under 10 being
 * 1, 2, 3, 4, 5, 6, 8 or 10; an end landing on a value other than zero goes a
 * step past it (4 → 0–8, 1 → 0–1.2, −3 and 5 → −6–6); five ticks are kept,
 * the step growing to the next of those while they are too many (40 → 0–48),
 * those missing added past the highest value (past the lowest when none is
 * above zero). A step whose ticks would run past the numbers a value can hold
 * is passed over; with none left the axis runs from the lowest value to the
 * highest.
 */
function defaultTicks(min: number, max: number, counts: boolean, fractions = false): number[] {
  const span = max - min;
  const decimals = !counts && (fractions || span / 4 < 0.3);
  for (const step of stepsFrom(exact(span / 4), !decimals)) {
    let below = Math.ceil(exact(-min / step)), above = Math.ceil(exact(max / step));
    if (min < 0 && exact(below * step) === exact(-min)) below += 1;
    if (max > 0 && exact(above * step) === exact(max)) above += 1;
    const count = below + above + 1;
    if (count > 5) continue;
    if (max > 0) above += 5 - count; else below += 5 - count;
    const ticks = Array.from({ length: below + above + 1 }, (_, index) => clean(exact((index - below) * step), step));
    if (ticks.every(Number.isFinite)) return ticks;
  }
  return [min, max];
}

/**
 * A value axis's ticks with no range set: the chart's own around the values and
 * zero (above), or round steps around the values alone on a chart of dates.
 * `integers`: the values are counts; `fractions`: they read as percents, whose
 * steps may be fractions at any span. With nothing to span — every value 0, or
 * none — 0 to 4 by ones, whatever the values are.
 */
export function valueTicks(values: readonly number[], includeZero = true, integers = false, fractions = false): number[] {
  const finite = values.filter(Number.isFinite);
  if (includeZero) {
    const low = Math.min(0, ...finite), high = Math.max(0, ...finite);
    return high > low ? defaultTicks(low, high, integers, fractions) : defaultTicks(low, low + 1, true);
  }
  let min = finite.length ? Math.min(...finite) : 0;
  let max = finite.length ? Math.max(...finite) : 1;
  if (max <= min) max = min + 1;
  // Counts step by whole numbers, small ones over four steps (0–4 for a highest count of 2).
  const step = integers ? Math.max(1, niceStep((max - min) / 4)) : niceStep((max - min) / 4);
  if (integers && step === 1 && max - min < 4) max = min + 4;
  min = Math.floor(min / step) * step;
  max = Math.ceil(max / step) * step;
  if (finite.length && min >= Math.min(...finite)) min -= step;
  const ticks: number[] = [];
  // A step too small to move values this large (or this far apart) ends the ticks where it stops moving.
  for (let tick = min, count = 0; tick <= max + step / 2 && count < MAX_TICKS; count += 1) {
    ticks.push(clean(Math.min(tick, max), step));
    const next = tick + step;
    if (!(next > tick)) break;
    tick = next;
  }
  if (ticks[ticks.length - 1] !== max) ticks.push(clean(max, step));
  return [...new Set(ticks)];
}

/** The scale a chart with no group to draw keeps. */
const EMPTY_TICKS = [0, 15, 30, 45, 60];
/** Shares of a whole with no range set. */
const SHARE_TICKS = [0, 25, 50, 75, 100];
/** The room a tick asks for up or along a value axis (Highcharts' own for it). */
const VALUE_TICK_ROOM = 72;

/** How a column, bar or line chart stacks its groups: lines "누적됨" each run at their own values, as "누적되지 않음". */
export function chartDrawnGroupStyle(kind: "bar" | "horizontal_bar" | "line", style: ChartGroupStyle): ChartGroupStyle {
  return kind === "line" && style === "normal" ? "side_by_side" : style;
}

/**
 * What a chart's values are, for its value axis: `counts` the values count rows (stepping by whole
 * numbers); `wholeSteps` they are a count of rows or of unique values, whose set range never steps by a
 * fraction; `percentFormat` they show as percents, whose set range may; `length` the axis's pixels,
 * which step a set range's ticks (its ends never depend on it); `noValues` its groups have no value to draw
 * (chartData). A percent's steps may be fractions with a range set or not: 123% at most steps by 40%.
 */
export type ChartValueAxisBasis = {
  includeZero: boolean;
  counts: boolean;
  wholeSteps?: boolean;
  percentFormat?: boolean;
  length?: number;
  noValues?: boolean;
};

/**
 * A column, bar or line chart's value axis as it draws it: its ends and its ticks — around its values and
 * zero, never its reference lines (a line at 50 by counts up to 3 keeps 0–4),
 * or its shares' 0–100% by 25, or the empty chart's scale, or 0–4 where no group has a value; or across a range it sets, an axis without a
 * count of ticks: the range's ends where they are set
 * — where one is not, the values' lowest (5% past it below zero) or their highest and 1% — and a tick at each
 * multiple of a step near 72 pixels of the axis inside them, neither end its own tick unless it falls on
 * one: 4–10 on 342 → 4, 5, … 10; 0–15 → 0, 2, … 14; 0–7 by a line's 300 → 0, 2, 4, 6. The step is
 * never a fraction for counts of rows or of unique values; for others it may be when they show as
 * percents, the range is under 2 wide, an end it sets has a fraction or the values all lie within ±1.2
 * (0–1.5 summed → 0, 0.25, … 1.5). `holdsNone`: the range set leaves out every value — the values' highest
 * (and zero) under its least or their lowest (and zero) over its greatest; an axis whose set end leaves the
 * other none of its own keeps that end alone, in its middle (a least of 5 over counts up to 3 → 5).
 */
export function chartValueAxis(categories: readonly ChartCategory[], stacked: boolean, kind: "bar" | "horizontal_bar" | "line",
  settings: Pick<ChartSettings, "groupStyle" | "yMin" | "yMax">, basis: ChartValueAxisBasis): { min: number; max: number; ticks: number[]; holdsNone: boolean } {
  const ends = (ticks: number[]) => ({ min: ticks[0], max: ticks[ticks.length - 1], ticks, holdsNone: false });
  if (categories.length === 0) return ends(basis.noValues ? valueTicks([]) : EMPTY_TICKS);
  const style = chartDrawnGroupStyle(kind, settings.groupStyle);
  const percent = stacked && style === "percent";
  const values = chartExtent(categories, stacked, style).filter(Number.isFinite);
  const { yMin, yMax } = settings;
  if (yMin === undefined && yMax === undefined) {
    return ends(percent ? SHARE_TICKS : valueTicks(values, basis.includeZero, basis.counts || (!basis.includeZero && values.every(Number.isInteger)),
      Boolean(basis.percentFormat)));
  }
  const low = values.length ? (basis.includeZero ? Math.min(0, ...values) : Math.min(...values)) : 0;
  const high = values.length ? (basis.includeZero ? Math.max(0, ...values) : Math.max(...values)) : 1;
  const holdsNone = yMin === undefined ? low > yMax! : yMax === undefined ? high < yMin : high < yMin || low > yMax;
  // An end past the values stays at them where going past would leave the numbers a value can hold.
  const past = (value: number, by: number) => Number.isFinite(exact(value * by)) ? exact(value * by) : value;
  const min = yMin ?? (low < 0 ? past(low, 1.05) : low);
  const max = yMax ?? (high > 0 ? past(high, 1.01) : high);
  if (!(max > min)) {
    const kept = yMin ?? max;
    return { min: kept - 1, max: kept + 1, ticks: [kept], holdsNone };
  }
  const fraction = (end: number | undefined) => end !== undefined && !Number.isInteger(end);
  const decimals = !basis.wholeSteps && Boolean(basis.percentFormat
    || (yMin !== undefined && yMax !== undefined && Math.abs(yMax - yMin) < 2) || fraction(yMin) || fraction(yMax)
    || (Math.abs(high) < 1.2 && Math.abs(low) < 1.2));
  const length = basis.length ?? VALUE_TICK_ROOM;
  const step = chartTickStep(((max - min) * VALUE_TICK_ROOM) / Math.max(length, VALUE_TICK_ROOM), decimals);
  const ticks: number[] = [];
  // Counted by the multiples tried, not the ticks kept, ending where the multiple stops moving (past 2^53).
  for (let index = Math.floor(exact(min / step)), count = 0; index <= Math.ceil(exact(max / step)) && count < MAX_TICKS; count += 1) {
    const tick = clean(exact(index * step), step);
    if (tick >= min && tick <= max) ticks.push(tick);
    if (!(index + 1 > index)) break;
    index += 1;
  }
  return { min, max, ticks: ticks.length ? ticks : [exact(min / 2 + max / 2)], holdsNone };
}

/**
 * The values a category draws at for a group style: each stacked part on
 * the one after it, the last group at the bottom and the first on top (as a
 * share of the whole for "percent"), or side by side from zero. The parts
 * keep the groups' order.
 */
export function stackedParts(category: ChartCategory, style: ChartGroupStyle) {
  const total = category.segments.reduce((sum, segment) => sum + Math.abs(segment.value), 0);
  let below = 0;
  return category.segments.map((segment) => {
    const value = style === "percent" ? (total ? (segment.value / total) * 100 : 0) : segment.value;
    return { segment, value };
  }).reverse().map(({ segment, value }) => {
    if (style === "side_by_side") return { segment, from: 0, to: value };
    const part = { segment, from: below, to: below + value };
    below += value;
    return part;
  }).reverse();
}

/**
 * How a group's room holds its bars: 22% of the room at each side, the rest
 * shared equally by the bars side by side, and each bar 56% of its share, 16
 * at the most and 2 at the least, rounded up to the pixel — 48.86 a row gives
 * 16, 42.86 gives 14, 34.3 gives 11, 26.4 gives 9; three side by side in
 * 132.29 are 14 each, 24.69 apart. `offset` is how far a bar's middle sits
 * from its group's, `exact` the width before the rounding up, which places it.
 */
export function chartBarShares(slot: number, count: number) {
  const group = slot * 0.56;
  const pitch = group / Math.max(1, count);
  const exact = Math.min(16, pitch * 0.56);
  return { exact, size: Math.ceil(Math.max(2, exact)), offset: (index: number) => -group / 2 + pitch * (index + 0.5) };
}

/** The values a value axis spans for a chart's categories and their parts. */
export function chartExtent(categories: readonly ChartCategory[], stacked: boolean, style: ChartGroupStyle) {
  if (!stacked) return categories.map((category) => category.value);
  if (style === "percent") return [0, 100];
  return categories.flatMap((category) => stackedParts(category, style).map((part) => part.to));
}

/** A line through points, straight or as a smooth curve through each. */
export function linePath(points: readonly { x: number; y: number }[], smooth: boolean) {
  if (!points.length) return "";
  if (!smooth || points.length < 3) return points.map((point, index) => `${index ? "L" : "M"} ${point.x} ${point.y}`).join(" ");
  let path = `M ${points[0].x} ${points[0].y}`;
  for (let index = 0; index < points.length - 1; index += 1) {
    const before = points[index - 1] ?? points[index], from = points[index], to = points[index + 1], after = points[index + 2] ?? to;
    const c1 = { x: from.x + (to.x - before.x) / 6, y: from.y + (to.y - before.y) / 6 };
    const c2 = { x: to.x - (after.x - from.x) / 6, y: to.y - (after.y - from.y) / 6 };
    path += ` C ${c1.x} ${c1.y}, ${c2.x} ${c2.y}, ${to.x} ${to.y}`;
  }
  return path;
}
