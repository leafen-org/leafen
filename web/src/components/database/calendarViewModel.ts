import { startOfWeek, startOfMonth, getWeeksInMonth } from "@internationalized/date";
import { civilDate, civilDays, civilMonth, civilMonths, localDate } from "@/lib/nativeDate";
import { dateInShape } from "./dateShapes";

export type CalendarLayout = "month" | "week";

export type CalendarRowAdapters<Row> = {
  dateKey(row: Row): string;
  time(row: Row): string;
  title(row: Row): string;
};

/** Native event projection owns rows and month/week policy; the library owns days. A month runs to `weeks` weeks when given (useCalendarCells). */
export function calendarCells(anchor: Date, layout: CalendarLayout, weekStart: 0 | 1 = 0, weeks?: number): Date[] {
  const firstDay = weekStart ? "mon" : "sun";
  const day = civilDate(anchor), month = layout === "week" ? startOfMonth(day) : civilDate(calendarShownMonth(anchor, weekStart));
  const start = startOfWeek(layout === "week" ? day : month, "en-US", firstDay);
  const count = layout === "week" ? 7 : Math.max(weeks ?? 0, getWeeksInMonth(month, "en-US", firstDay)) * 7;
  return Array.from({ length: count }, (_, index) => localDate(start.add({ days: index })));
}

/** The last of the 7 days of the week the anchor falls in, shown or not. */
function weekEnd(anchor: Date, weekStart: 0 | 1): Date {
  return calendarCells(anchor, "week", weekStart)[6];
}

/**
 * The month a calendar shows from its anchor: the month the anchor's week
 * ends in, from the week holding its 1st (on Sunday 11/29, weeks from Sunday
 * open on today with 11/29–12/5 first under "2026년 12월", 11/29 and 11/30 in
 * the outside colour; ‹ › and 오늘 then go to the 1st of a month, whose week
 * ends in it). With weeks from Monday that Sunday's week ends on it, so it
 * opens on November, from 10/26.
 */
export function calendarShownMonth(anchor: Date, weekStart: 0 | 1): Date {
  const end = weekEnd(anchor, weekStart);
  return new Date(end.getFullYear(), end.getMonth(), 1);
}

/**
 * The month a week's days are told is shown: the shown month where the week
 * holds one of its days, else a mark no day matches (all its days outside),
 * so a week far from it is not drawn again as the head's month changes.
 */
export function weekShownMonth(days: readonly Date[], shownMonth: string | null) {
  return shownMonth === null || days.some((day) => `${day.getFullYear()}-${day.getMonth()}` === shownMonth) ? shownMonth : "";
}

/** Where ‹ and › take a calendar: a week on, or the 1st of the month before or after the one it shows. */
export function calendarAnchorMoved(anchor: Date, layout: CalendarLayout, weekStart: 0 | 1, delta: number) {
  return layout === "week" ? civilDays(anchor, delta * 7) : civilMonths(calendarShownMonth(anchor, weekStart), delta);
}

/** Where 오늘 takes it: today's week, or the 1st of today's month. */
export function calendarTodayAnchor(layout: CalendarLayout, today = new Date()) {
  return layout === "week" ? today : civilMonth(today);
}

/**
 * Whether the days a calendar shows from its anchor hold today, reckoned to
 * keep where it was: a week its 7 days, a month its weeks, on its database's
 * own page the weeks to the one a month after its first week's end. A place
 * that shows today is not kept: November shown on 11/29, it reopens on
 * December; January shown, on January.
 */
export function calendarShowsToday(anchor: Date, layout: CalendarLayout, weekStart: 0 | 1, running: boolean, today = new Date()) {
  const days = calendarCells(anchor, layout, weekStart), day = localDate(civilDate(today)).getTime();
  const last = layout === "month" && running ? weekEnd(civilMonths(weekEnd(days[0], weekStart), 1), weekStart) : days[days.length - 1];
  return days[0].getTime() <= day && day <= last.getTime();
}

/**
 * Where a calendar goes when its unit changes: to weeks, the week today
 * falls in, whatever month was shown; to months, the month of the shown
 * week's last day (11/29–12/5 → 12월, 12/27–1/2 → 2027년 1월, 4/25–5/1 with
 * weekends hidden → 5월).
 */
export function calendarAnchorForLayout(anchor: Date, layout: CalendarLayout, weekStart: 0 | 1, today = new Date()) {
  return layout === "week" ? today : calendarShownMonth(anchor, weekStart);
}

const WEEKDAY_ORDER = ["sun", "mon", "tue", "wed", "thu", "fri", "sat"];

/**
 * A weekday's name in a calendar's head: the language's own abbreviation of
 * it, in the date words the calendar's title and every other date the views
 * write are in (dateInShape), so its letters, case and dots are the
 * language's ("dim." in French, "dom" in Spanish, "So" in German, "일" in
 * Korean).
 */
export function calendarWeekdayName(day: string, locale: string) {
  // 1 January 2023 was a Sunday.
  return dateInShape(new Date(2023, 0, 1 + WEEKDAY_ORDER.indexOf(day)), "weekday", locale);
}

/**
 * The calendar's head: a month by its name and year; a week whose shown
 * days run over two months by both, the year on the last ("11월 - 2026년
 * 12월") or on each where they differ ("2026년 12월 - 2027년 1월"); any other
 * week by the month of its last day, shown or not (2/1–2/5 with weekends
 * hidden "2027년 2월", 4/26–4/30 "2027년 5월").
 */
export function calendarTitle(anchor: Date, layout: CalendarLayout, weekStart: 0 | 1, shownDays: readonly Date[], locale: string) {
  const monthYear = (date: Date) => dateInShape(date, "longMonthYear", locale);
  if (layout !== "week") return monthYear(calendarShownMonth(anchor, weekStart));
  const first = shownDays[0], last = shownDays[shownDays.length - 1];
  if (first && last && (first.getMonth() !== last.getMonth() || first.getFullYear() !== last.getFullYear())) {
    const start = first.getFullYear() !== last.getFullYear() ? monthYear(first) : dateInShape(first, "longMonth", locale);
    return `${start} - ${monthYear(last)}`;
  }
  return monthYear(weekEnd(anchor, weekStart));
}

export function projectCalendarRows<Row>(
  rows: readonly Row[],
  adapters: CalendarRowAdapters<Row>,
) {
  const rowsByDay = new Map<string, Row[]>();
  const undated: Row[] = [];
  for (const row of rows) {
    const key = adapters.dateKey(row);
    if (!key) {
      undated.push(row);
      continue;
    }
    const bucket = rowsByDay.get(key);
    if (bucket) bucket.push(row);
    else rowsByDay.set(key, [row]);
  }
  for (const dayRows of rowsByDay.values()) {
    dayRows.sort((left, right) => (
      adapters.time(left).localeCompare(adapters.time(right))
      || adapters.title(left).localeCompare(adapters.title(right))
    ));
  }
  return { rowsByDay, undated };
}

export type CalendarWeekCard<Row> = {
  row: Row;
  /** The first of the week's shown days the card covers, and how many. */
  start: number;
  span: number;
  /** Its line in the week, from the top. */
  lane: number;
  /** Whether its range began before the week's first shown day or ends after its last. */
  continuesBefore: boolean;
  continuesAfter: boolean;
};

/**
 * A week's cards: a date range is one bar across the days it covers, from
 * the week's first shown day where it began earlier, to its last where it
 * ends later. Cards go by the day and time they really start — a range
 * carried over from an earlier week before the week's own — and, starting
 * together, in the view's order whatever their length, each in the top line
 * free across its days; so a day's cards keep the order of the view (its
 * sort, else newest first) under what began before them.
 */
export function layoutCalendarWeek<Row>(
  dayKeys: readonly string[],
  rows: readonly Row[],
  adapters: CalendarRowAdapters<Row> & { endKey(row: Row): string },
): CalendarWeekCard<Row>[] {
  const cards: (Omit<CalendarWeekCard<Row>, "lane"> & { startKey: string })[] = [];
  for (const row of rows) {
    const startKey = adapters.dateKey(row);
    if (!startKey) continue;
    const endKey = adapters.endKey(row) > startKey ? adapters.endKey(row) : startKey;
    const start = dayKeys.findIndex((key) => key >= startKey);
    let end = dayKeys.length - 1;
    while (end >= 0 && dayKeys[end] > endKey) end -= 1;
    if (start < 0 || end < start) continue;
    cards.push({
      row, start, span: end - start + 1, startKey,
      continuesBefore: dayKeys[start] > startKey, continuesAfter: dayKeys[end] < endKey,
    });
  }
  // Cards starting at the same moment keep the view's order (a stable sort).
  cards.sort((left, right) => left.startKey.localeCompare(right.startKey)
    || adapters.time(left.row).localeCompare(adapters.time(right.row)));
  const taken: boolean[][] = [];
  return cards.map(({ startKey: _startKey, ...card }) => {
    let lane = 0;
    while (taken[lane]?.slice(card.start, card.start + card.span).some(Boolean)) lane += 1;
    const line = (taken[lane] ??= []);
    for (let day = card.start; day < card.start + card.span; day += 1) line[day] = true;
    return { ...card, lane };
  });
}
