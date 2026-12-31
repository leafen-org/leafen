import { differenceInCalendarDays } from "@/lib/calendarDay";
import type { DbProperty, Page } from "@/lib/types";
import { dateKey, shownDate, shownDateKey, shownEndDate } from "./dateUtils";
import { timelineStretchValues } from "./timelineStretchAlong";

/** An end of a calendar's card: the day its date begins on, or the one it ends on. */
export type CalendarCardSide = "start" | "end";

/**
 * A row's date with the end of its card taken to a day, by the rules a
 * timeline's bar is stretched by (timelineStretchAlong.ts): that end's day
 * alone changes, its time kept; one that would pass the other end stops on it
 * as a range of the two alike; a single date becomes a range. The day that
 * end stands on already leaves the date as it is.
 */
export function calendarStretchedDate(row: Page, property: DbProperty, value: unknown, side: CalendarCardSide, day: Date): unknown {
  const start = shownDate(value)?.date;
  if (!start) return value;
  const end = shownEndDate(value)?.date ?? start;
  if (dateKey(side === "end" ? end : start) === dateKey(day)) return value;
  return timelineStretchValues({ anchor: start, columnStep: false, startProperty: property, dateOf: () => value },
    { row, start, end }, side === "end" ? "resize-end" : "resize-start", differenceInCalendarDays(day, start))[property.id];
}

/** Whether a date's card covers a day already: dropped there, it stays as it was. */
export function calendarCardCovers(value: unknown, day: Date) {
  const start = shownDateKey(value), end = shownEndDate(value), key = dateKey(day);
  return Boolean(start) && start <= key && key <= (end ? dateKey(end.date) : start);
}
