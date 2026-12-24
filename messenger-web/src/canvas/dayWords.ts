// A day in a canvas in words: on its chip today, tomorrow and yesterday by
// those words, the next days of the week by their names, any other by its date
// — with its weekday this year, with its year in another —; on its card always
// the whole of it.
import { startOfDay } from "../Calendar";
import { longDay } from "../threadTime";
import type { Words } from "../words";

const DAY = 86_400_000;

/** The day a chip holds (2026-12-22), at its start here; null for none. */
export function dayOf(kept: string): Date | null {
  const at = new Date(`${kept}T00:00`);
  return Number.isNaN(at.getTime()) ? null : at;
}

/** A day as a chip holds it. */
export function keptDay(at: Date): string {
  return `${at.getFullYear()}-${String(at.getMonth() + 1).padStart(2, "0")}-${String(at.getDate()).padStart(2, "0")}`;
}

/** How many days from today it is; before it, less than none. */
export const daysFrom = (at: Date, now = new Date()) => Math.round((startOfDay(at).getTime() - startOfDay(now).getTime()) / DAY);

/** The whole of a day: "12월 22일 화요일", "Tuesday, December 22nd", its year too when not this one. */
export function wholeDay(language: string, at: Date): string {
  if (language.startsWith("en")) return `${new Intl.DateTimeFormat(language, { weekday: "long" }).format(at)}, ${longDay(language, at)}`;
  const year = at.getFullYear() === new Date().getFullYear() ? {} : { year: "numeric" as const };
  return new Intl.DateTimeFormat(language, { ...year, month: "long", day: "numeric", weekday: "long" }).format(at);
}

/** What a chip says of its day. */
export function chipDay(t: Words, language: string, at: Date): string {
  const days = daysFrom(at);
  if (days === 0) return t("today");
  if (days === 1) return t("tomorrow");
  if (days === -1) return t("yesterday");
  if (days > 1 && days < 7) return new Intl.DateTimeFormat(language, { weekday: "long" }).format(at);
  return at.getFullYear() === new Date().getFullYear() ? wholeDay(language, at) : longDay(language, at);
}
