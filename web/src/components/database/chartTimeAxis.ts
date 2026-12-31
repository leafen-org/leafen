import { chartLabelWidth } from "./ChartLegend";

/** How a date property's X axis groups its days, as its buckets' times say. */
export type ChartTimeUnit = "day" | "week" | "month" | "year";

const DAY = 86_400_000;
// The tick units and the multiples each may step by, the lengths a month and a year count as
// when picking one (their shortest, 28 and 364 days).
const UNITS: readonly (readonly [ChartTimeUnit, number, readonly number[] | null])[] = [
  ["day", DAY, [1, 2]], ["week", 7 * DAY, [1, 2]], ["month", 28 * DAY, [1, 2, 3, 4, 6]], ["year", 364 * DAY, null],
];
/** The room a tick asks for along the axis. */
const TICK_ROOM = 100;
/** The room a tick's name keeps clear of the next one's, five on each side. */
const LABEL_PADDING = 10;
/** The least two names keep between them, and how far off its tick one may stand for it. */
const LABELS_APART = 6, LABEL_ASIDE = 4;

const magnitude = (value: number) => 10 ** Math.floor(Math.log10(value));

// The multiple nearest the rough count, going up at each halfway point.
function multipleFor(rough: number, multiples: readonly number[], scale: number) {
  const normalized = rough / scale;
  let picked = multiples[0];
  for (let index = 0; index < multiples.length; index++) {
    picked = multiples[index];
    if (normalized <= (multiples[index] + (multiples[index + 1] ?? multiples[index])) / 2) break;
  }
  return picked * scale;
}

// The unit and count ticks step by: the smallest unit whose largest multiple, halfway to the
// next unit, covers the interval; years by 1, 2 or 5 under five years, by 1, 2, 2.5, 5 or 10
// of their decade past it.
function tickStep(interval: number) {
  let index = 0;
  for (; index < UNITS.length - 1; index++) {
    const [, size, multiples] = UNITS[index];
    if (interval <= (size * multiples![multiples!.length - 1] + UNITS[index + 1][1]) / 2) break;
  }
  const [unit, size, given] = UNITS[index];
  const multiples = given ?? (interval < 5 * size ? [1, 2, 5] : [1, 2, 2.5, 5, 10]);
  const count = multipleFor(interval / size, multiples, unit === "year" ? Math.max(magnitude(interval / size), 1) : 1);
  return { unit, count: Math.max(1, Math.round(count)) };
}

// The ticks from the first at or before the lowest time, on the unit's calendar: a day of the
// month a multiple of the count, the week's Monday, the month a multiple of the count, the year
// one; then every count units, past the highest time by one.
function calendarTicks(unit: ChartTimeUnit, count: number, min: number, max: number) {
  const first = new Date(min);
  let year = first.getFullYear(), month = first.getMonth(), date = first.getDate();
  if (unit === "day" || unit === "week") date = Math.max(1, count * Math.floor(date / count));
  else date = 1;
  if (unit === "month") month = count * Math.floor(month / count);
  if (unit === "year") { month = 0; year -= year % count; }
  // A Sunday's Monday is the one before it.
  if (unit === "week") date -= (new Date(year, month, date).getDay() + 6) % 7;
  const ticks: number[] = [];
  for (let index = 0; ticks.length < 500; index++) {
    const at = unit === "year" ? new Date(year + index * count, 0, 1)
      : unit === "month" ? new Date(year, month + index * count, 1)
        : new Date(year, month, date + index * count * (unit === "week" ? 7 : 1));
    ticks.push(at.getTime());
    if (at.getTime() >= max) break;
  }
  return ticks;
}

/**
 * A date property's X axis by day, week, month or year, continuous in
 * time: each group at its day (a week's first, a month's or year's first),
 * a day, week or month with no row an empty stretch; bars each take the
 * room of the nearest two groups' distance, half of it past the first and
 * last, a line runs from edge to edge. Ticks ask for 100 along it, step by
 * days (1, 2), weeks (1, 2, on Mondays whatever day the chart's weeks
 * start on), months (1, 2, 3, 4, 6)
 * or years, never closer than the nearest two groups, and are named as the
 * groups are, a week by its seven days from the tick on ("2026년 8월 31일 ~ 9월
 * 6일"), however far apart they are. Sorted newest first it runs the other way,
 * the latest at its start, an empty stretch where it was.
 */
export function chartTimeAxis(values: readonly number[], { line, length, descending = false }: { line: boolean; length: number; descending?: boolean }) {
  const times = [...new Set(values.filter(Number.isFinite))].sort((left, right) => left - right);
  if (!times.length) return null;
  const min = times[0], max = times[times.length - 1];
  let closest = Infinity;
  for (let index = 1; index < times.length; index++) closest = Math.min(closest, times[index] - times[index - 1]);
  if (times.length === 1) {
    return { ticks: [min], position: () => 0.5, interval: 1 };
  }
  const padding = line ? 0 : closest / 2;
  const low = min - padding, span = max - min + 2 * padding;
  const position = (value: number) => descending ? 1 - (value - low) / span : (value - low) / span;
  const { unit, count } = tickStep(Math.max(closest, ((max - min) * TICK_ROOM) / Math.max(length, TICK_ROOM)));
  const ticks = calendarTicks(unit, count, min, max).filter((tick) => tick >= low && tick <= low + span);
  return { ticks, position, interval: closest / span };
}

type TickName = { x: number; text: string };

/**
 * Where each date's name goes under the plot along time: centered under its
 * tick; one wider than its share of the axis cut short with "…" to that share
 * less 10 ("2026년 8월 31일 ~ 9월 6일" by weeks), one that fits whole kept whole
 * ("2026년 10월 13일" in 103); and kept 10 inside the chart's ends — moved in,
 * and cut shorter, where it would run past one. The shares are of the whole
 * axis, whose ticks may stand closer than that — days that start and end
 * between two of them: names that would come under 6 from each other stand a
 * little aside for it, or, cut short already, are cut a little shorter; where
 * that does not do every second tick is named, or every third, with the room
 * the others leave — the last two are cut short rather, so an axis says where
 * it goes. A tick unnamed has no text. Running from the latest it is named the
 * same way, from the chart's start on.
 */
export function chartTickNames(ticks: readonly { at: number; text: string }[], { length, start, end }: {
  /** The axis's length, which the ticks share. */
  length: number; start: number; end: number;
}): TickName[] {
  if (ticks.length > 1 && ticks[1].at < ticks[0].at) return chartTickNames([...ticks].reverse(), { length, start, end }).reverse();
  const slot = length / Math.max(ticks.length - 1, 1);
  for (let step = 1; ; step += 1) {
    const shown = ticks.filter((_, index) => index % step === 0);
    const placed = shown.map((tick) => tickName(tick, slot * step, start, end));
    const names = namesApart(placed, start, end) ?? namesCutApart(placed, shown, slot * step)
      ?? (step * 2 >= ticks.length ? shown.map((tick) => tickName(tick, Math.abs(shown[1].at - shown[0].at) - LABELS_APART, start, end)) : null);
    if (names) return ticks.map(({ at }, index) => index % step === 0 ? names[index / step] : { x: at, text: "" });
  }
}

/**
 * Where each number's name goes under the plot, whole wherever it stands: cut
 * short, "₩480,0…" reads as another number. Each is centered under its tick,
 * moved in where it would run past the chart's ends ("7000" ending at 952),
 * and 6 or more from the next. Where that does not do for every `step`th,
 * fewer are named, then the first and the last, then the last alone.
 */
export function chartNumberNames(ticks: readonly { at: number; text: string }[], { step = 1, start, end }: {
  step?: number; start: number; end: number;
}): TickName[] {
  if (ticks.length > 1 && ticks[1].at < ticks[0].at) return chartNumberNames([...ticks].reverse(), { step, start, end }).reverse();
  const inside = ({ at, text }: { at: number; text: string }): TickName => {
    const half = chartLabelWidth(text) / 2;
    return { x: Math.max(start + half, Math.min(end - half, at)), text };
  };
  const last = ticks.length - 1;
  if (last < 1) return ticks.map(inside);
  const naming = (indexes: readonly number[]) => {
    const names = namesApart(indexes.map((index) => inside(ticks[index])), start, end);
    return names && ticks.map(({ at }, index) => names[indexes.indexOf(index)] ?? { x: at, text: "" });
  };
  for (let every = step; every * 2 <= last; every += 1) {
    const names = naming(ticks.flatMap((_, index) => index % every === 0 ? [index] : []));
    if (names) return names;
  }
  return naming([0, last]) ?? ticks.map((tick, index) => index === last ? inside(tick) : { x: tick.at, text: "" });
}

function tickName({ at, text }: { at: number; text: string }, slot: number, start: number, end: number): TickName {
  let shown = chartLabelWidth(text) > slot ? cut(text, Math.round(slot - LABEL_PADDING)) : text;
  const width = chartLabelWidth(shown);
  let x = at, fit = slot;
  if (at - width / 2 < start) fit = Math.min(slot, at + slot / 2 - start);
  else if (at + width / 2 > end) fit = Math.min(slot, end - at + slot / 2);
  const toward = at - width / 2 < start ? 1 : -1;
  if (fit < slot) x += toward * (slot - fit - (slot - Math.min(width, fit)) / 2);
  if (width > fit) shown = cut(text, fit);
  return { x, text: shown };
}

// The names as they stand where each is clear of the next, or each moved aside by no more than it may; none where
// that does not make room for them all.
function namesApart(names: readonly TickName[], start: number, end: number): readonly TickName[] | null {
  const widths = names.map(({ text }) => chartLabelWidth(text));
  const between = (index: number) => (widths[index - 1] + widths[index]) / 2 + LABELS_APART;
  if (names.every(({ x }, index) => index === 0 || x - names[index - 1].x >= between(index))) return names;
  // Pushed on from the first and back from the last; halfway between the two they are as far apart as in either.
  const on = names.map(({ x }) => x), back = [...on];
  for (let index = 1; index < names.length; index += 1) on[index] = Math.max(on[index], on[index - 1] + between(index));
  for (let index = names.length - 1; index > 0; index -= 1) back[index - 1] = Math.min(back[index - 1], back[index] - between(index));
  const moved = names.map(({ text }, index) => ({ x: (on[index] + back[index]) / 2, text }));
  return moved.every(({ x }, index) => Math.abs(x - names[index].x) <= LABEL_ASIDE
    && x - widths[index] / 2 >= Math.min(start, names[index].x - widths[index] / 2) && x + widths[index] / 2 <= Math.max(end, names[index].x + widths[index] / 2))
    ? moved : null;
}

// Names cut short to `slot` already, each cut on to where it is clear of the ones beside it; none where that takes more
// than twice the room a name keeps clear.
function namesCutApart(names: readonly TickName[], ticks: readonly { text: string }[], slot: number): readonly TickName[] | null {
  if (!names.some(({ text }, index) => text !== ticks[index].text)) return null;
  const away = (index: number, other: number) => names[other] ? Math.abs(names[other].x - names[index].x) : Infinity;
  const rooms = names.map((_, index) => Math.min(away(index, index - 1), away(index, index + 1)) - LABELS_APART);
  return rooms.some((room) => room < slot - 2 * LABEL_PADDING) ? null
    : names.map(({ x, text }, index) => ({ x, text: chartLabelWidth(text) <= rooms[index] ? text : cut(ticks[index].text, rooms[index]) }));
}

function cut(text: string, room: number) {
  if (chartLabelWidth(text) <= room) return text;
  let kept = text;
  while (kept.length > 1 && chartLabelWidth(`${kept}…`) > room) kept = kept.slice(0, -1);
  return `${kept}…`;
}
