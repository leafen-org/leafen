import { activeDateLocale, shortTimeFields } from "@/lib/i18n";
import { appReadsFromRight } from "@/lib/textDirection";

// The shapes the date views (timeline, calendar) write their dates in, each
// made once a language: a year of days asked the browser for a new format
// with each of their labels (some 460 as a 46-row timeline with its table
// opened, ~30 ms a drawing at CPU ×2), and a calendar's 27 weeks of days
// named each of theirs with every drawing (189 days, ~15 ms a drawing at CPU
// ×2, five drawings as a card is dropped on a day). The same text as
// `toLocaleDateString` with them.
const DATE_SHAPES = {
  month: { month: "short" },
  longMonth: { month: "long" },
  date: { month: "short", day: "numeric", year: "numeric" },
  dateTime: { month: "short", day: "numeric", year: "numeric", hour: "numeric", minute: "2-digit" },
  shortDay: { month: "short", day: "numeric" },
  shortDayTime: { month: "short", day: "numeric", hour: "numeric", minute: "2-digit" },
  weekday: { weekday: "short" },
  longWeekday: { weekday: "long" },
  year: { year: "numeric" },
  monthYear: { month: "short", year: "numeric" },
  longMonthYear: { month: "long", year: "numeric" },
  longDate: { month: "long", year: "numeric", day: "numeric" },
  hour: { hour: "numeric" },
  hourMinute: { hour: "numeric", minute: "2-digit" },
} satisfies Record<string, Intl.DateTimeFormatOptions>;
const dateFormats = new Map<string, Intl.DateTimeFormat>();

export type DateShape = keyof typeof DATE_SHAPES;

function formatOf(shape: DateShape, locale?: string) {
  const id = `${locale ?? ""}\0${shape}`;
  let format = dateFormats.get(id);
  if (!format) {
    // A time of day in the language's own short form: "05:21" in Norwegian, "5:21 AM" in English (shortTimeFields).
    const own: Intl.DateTimeFormatOptions = DATE_SHAPES[shape];
    format = new Intl.DateTimeFormat(locale, "minute" in own ? { ...own, ...shortTimeFields(locale ?? activeDateLocale()) } : own);
    dateFormats.set(id, format);
  }
  return format;
}

/** A date written in one of the date views' shapes for a language (the browser's when none). */
export function dateInShape(date: Date, shape: DateShape, locale?: string) {
  return formatOf(shape, locale).format(date);
}

/** The same, in its parts: its hour, its time of day, the words between them. */
export function dateInShapeParts(date: Date, shape: DateShape, locale?: string) {
  return formatOf(shape, locale).formatToParts(date);
}

/**
 * A day in a date property's short format: the month as the language
 * abbreviates it beside a day, a space, then the day — in that order in every
 * language ("11월 24", "Nov 24", "Nov. 24", "พ.ย. 24", "thg 11 24", "نوفمبر
 * 24"). Its format takes the month's own part out of the language's
 * month-and-day shape, so where that shape writes the month as a number with a
 * word or a dot beside it (Japanese and Chinese "11月", Finnish "11.") the
 * number stands alone: "11 24".
 */
export function shortMonthDay(date: Date, locale?: string) {
  const parts = dateInShapeParts(date, "shortDay", locale);
  const month = parts.find((part) => part.type === "month")?.value;
  const day = parts.find((part) => part.type === "day")?.value;
  return month && day ? `${month} ${day}` : dateInShape(date, "shortDay", locale);
}

/**
 * The arrow a range of dates shows between its two ends, pointing from its
 * start to its end the way the screen reads: → where it reads from the left,
 * ← where from the right, its start then standing on the right. What a
 * range writes as text — a copy, an export, a formula's text, a stored
 * value — keeps →, which every reader of it takes.
 */
export function rangeArrow(): "→" | "←" {
  return appReadsFromRight() ? "←" : "→";
}
