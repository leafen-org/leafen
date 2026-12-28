import { activeDateLocale } from "@/lib/i18n";

// A day or a moment as the screen writes it, in words a person reads at once
// ("2026년 10월 16일", "2026년 10월 16일 오전 9:05"; "October 16, 2026" in English).
// 2026-10-19: lines read "2026. 10. 16." and "2026. 10. 19. 오전 3:12:45"
// beside "10월 23일까지".

function dateOf(value: Date | string | number): Date | null {
  const date = value instanceof Date ? value : new Date(value);
  return Number.isNaN(date.getTime()) ? null : date;
}

/** A day, or empty for what isn't one. */
export function displayDate(value: Date | string | number, locale = activeDateLocale()): string {
  const date = dateOf(value);
  return date ? new Intl.DateTimeFormat(locale, { dateStyle: "long" }).format(date) : "";
}

/** A day and its time to the minute, or empty for what isn't one. */
export function displayDateTime(value: Date | string | number, locale = activeDateLocale()): string {
  const date = dateOf(value);
  return date ? new Intl.DateTimeFormat(locale, { dateStyle: "long", timeStyle: "short" }).format(date) : "";
}

/** From one moment to another, to the minute, what both share said once; the one moment where they are in the same minute. */
export function displayDateTimeRange(from: Date | string | number, to: Date | string | number, locale = activeDateLocale()): string {
  const [first, last] = [dateOf(from), dateOf(to)];
  if (!first || !last || last < first) return displayDateTime(from, locale);
  return new Intl.DateTimeFormat(locale, { dateStyle: "long", timeStyle: "short" }).formatRange(first, last);
}

/**
 * How far a replica goes, a matter of seconds: today's moment to the second, an
 * earlier day's as any moment. A value that isn't one is shown as it is.
 */
export function displayReplicaMoment(value: string, locale = activeDateLocale()): string {
  const date = dateOf(value);
  if (!date) return value;
  return date.toDateString() === new Date().toDateString() ? date.toLocaleTimeString(locale) : displayDateTime(date, locale);
}
