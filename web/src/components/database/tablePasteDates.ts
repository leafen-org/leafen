import { readCSVExportEndTime } from "@/lib/csvExportDates";
import { csvColumnDayOrder, readCSVImportDate, type CSVColumnDayOrder } from "@/lib/csvImportModel";
import { dayOrderOf } from "@/lib/dayOrder";
import { activeDateLocale } from "@/lib/i18n";
import { dateKey, parseDateDraftIn, withDateRange } from "./dateUtils";

/**
 * The order a date column a paste writes reads its days of two numbers
 * ("05/11/2026") in, decided once for the column from every cell
 * pasted into it by the rule a CSV import reads a date column by
 * (csvColumnDayOrder): a cell only one order makes a day of settles the
 * column; when every such cell fits both, the property's format
 * (day/month/year, month/day/year), else the order the screen writes a day
 * in; a year/month/day property's two-digit year first ("21/11/02"). Read each on its own, month first and day first only where month
 * first can't be, a column written day first would land half its days in
 * the wrong month without a word; here a column of one order reads as that
 * order.
 */
export function pastedDateColumnOrder(cells: readonly string[], dateFormat?: string): CSVColumnDayOrder {
  return csvColumnDayOrder(cells, dateFormat, dayOrderOf(activeDateLocale()) === "dmy");
}

/**
 * A day written as a moment at midnight UTC ("2026-12-10T00:00:00.000Z", what
 * a script's or a service's date-only value becomes as an ISO time), read as
 * the day alone: as a moment it shows that day's 9 AM east of UTC and the day
 * before west of it.
 */
const UTC_MIDNIGHT_DAY = /^(\d{4}-\d{2}-\d{2})T00:00(?::00(?:\.0+)?)?(?:Z|[+-]00:?00)$/iu;

/**
 * A pasted date cell's value, a range's two ends ("→") read one by one: a
 * day written at midnight UTC as the day alone (UTC_MIDNIGHT_DAY), a day,
 * or a day and time, as an import reads one, else a day as the property's
 * date field reads one (parseDateDraftIn: its format's shape, the
 * language's words, "내일", but no beginning of one: a pasted "Yes" is no
 * yesterday). An end written as its time alone is on its
 * start's day, as a cell's copy and an export write such a range ("… 오후
 * 2:00 → 오후 4:30"). Null when its start reads as neither. A time written
 * with a "T" ("2026-12-10T14:00", with seconds or a zone or not) or with
 * seconds after a space is kept, as an import keeps it.
 */
export function pastedDateValue(text: string, dateFormat: string | undefined, order: CSVColumnDayOrder): unknown {
  const end = (part: string) => readCSVImportDate(UTC_MIDNIGHT_DAY.exec(part.trim())?.[1] ?? part, order)
    ?? dateKey(parseDateDraftIn(part, dateFormat, null, true));
  const [first = "", last = ""] = text.split(/\s*[→←]\s*/u); // ← as a screen read from the right shows a range
  const start = end(first);
  return start ? withDateRange(null, start, last ? readCSVExportEndTime(last, start) ?? end(last) : "") : null;
}
