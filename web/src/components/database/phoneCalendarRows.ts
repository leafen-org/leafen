import type { DbProperty, Page } from "@/lib/types";
import { dateKey, formatDateForProperty, formatTimeDraft, shownDate, shownDateKey, shownEndDate } from "./dateUtils";

/**
 * What a phone's calendar (PhoneCalendarMonth) shows of its rows. A day's
 * items go in the order they start, one without a time at its day's start,
 * in the view's order where they start together; only a timed one shows its
 * date: its time alone, "start-end" within the day, the whole range over days.
 */
export function phoneCalendarRows(rows: readonly Page[], dateOf: (row: Page) => unknown, property: Pick<DbProperty, "config"> | undefined) {
  const startOf = (row: Page) => {
    const start = shownDate(dateOf(row));
    return start ? `${dateKey(start.date)} ${start.time || "00:00"}` : "";
  };
  const rowsOn = (day: Date) => {
    const key = dateKey(day);
    return rows.filter((row) => {
      const start = shownDateKey(dateOf(row)), end = shownEndDate(dateOf(row));
      return Boolean(start) && start <= key && key <= (end ? dateKey(end.date) : start);
    }).sort((a, b) => startOf(a).localeCompare(startOf(b)));
  };
  const rowDate = (row: Page) => {
    const value = dateOf(row), start = shownDate(value), end = shownEndDate(value), format = property?.config?.timeFormat;
    if (!start?.time) return null;
    if (end && dateKey(end.date) !== dateKey(start.date)) return formatDateForProperty(value, property ?? {});
    if (format === "hidden") return null;
    const clock = (time: string) => formatTimeDraft(time, format);
    return end?.time ? `${clock(start.time)}-${clock(end.time)}` : clock(start.time);
  };
  return { rowsOn, rowDate };
}
