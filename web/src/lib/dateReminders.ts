import { dateKey, ownClockOf, shownDateParts } from "@/components/database/dateUtils";
import { formulaTimeZone, parseFormulaDate, validZone } from "@/components/database/formulaDates";
import { FormulaDate } from "@/components/database/formulaSyntax";

/**
 * A reminder on a date mention is the number of minutes before the date it
 * fires; a date alone is reminded from 9:00 that day. A timed date may also be
 * reminded "on its day" (ON_ITS_DAY_REMINDER). The server keeps the same
 * choices (reminder_values.go).
 */
const TIMED_REMINDER_MINUTES = [0, 5, 10, 15, 30, 60, 120, 1440, 2880] as const;
export const ALL_DAY_REMINDER_MINUTES = [0, 1440, 2880, 10080] as const;
const ALL_DAY_REMINDER_HOUR = 9;

/**
 * A timed date's reminder at 9:00 on its day, as the "@" menu's "리마인더 받기" sets one: its date window's
 * reminder reads "당일", a value none of the listed choices is, and rings that day whatever time the date is changed
 * to. On a date alone it is that date's "0", the same ring.
 */
export const ON_ITS_DAY_REMINDER = "day";

function dateValueHasTime(value: string) {
  return /[T ]\d{2}:\d{2}/.test(value);
}

export function reminderChoices(value: string): readonly number[] {
  return dateValueHasTime(value) ? TIMED_REMINDER_MINUTES : ALL_DAY_REMINDER_MINUTES;
}

/**
 * Whether a reminder rings at 9:00 on its day: a date alone's, and a timed
 * date's a day or more ahead ("(오전 9:00) 1일 전" of a 16:00 date too), so a
 * reminder days ahead comes at the day's start. The server keeps the same rule (reminder_values.go).
 */
function reminderRingsAtNine(withTime: boolean, minutes: number) {
  return !withTime || minutes >= 1440;
}

/** A reminder choice's words, by when it rings. */
export function reminderChoiceKey(withTime: boolean, minutes: number) {
  return `blockItem:dateMention.reminder.${reminderRingsAtNine(withTime, minutes) ? "allDay" : "timed"}.${minutes}`;
}

/**
 * A chosen reminder's words on the date window's "리마인더" row: without the
 * time it rings at: the row says "당일" and "1일 전" where its list says
 * "당일 (오전 9:00)" and "(오전 9:00) 1일 전", a date alone and a timed date alike.
 */
export function reminderValueKey(withTime: boolean, minutes: number) {
  return `blockItem:dateMention.reminder.${reminderRingsAtNine(withTime, minutes) ? "day" : "timed"}.${minutes}`;
}

export function safeDateReminderValue(value: string | undefined, date: string | undefined) {
  const trimmed = value?.trim();
  if (trimmed === ON_ITS_DAY_REMINDER && date) return dateValueHasTime(date) ? ON_ITS_DAY_REMINDER : "0";
  if (!trimmed || !date || !/^\d+$/.test(trimmed) || String(Number(trimmed)) !== trimmed) return undefined;
  return reminderChoices(date).includes(Number(trimmed)) ? trimmed : undefined;
}

/**
 * The moment a date's reminder counts from, as the server fires it (reminder_values.go): a timed date's own moment,
 * read on the clock it keeps — its time zone, the offset it was written with, else the device's; and 9:00 on a date
 * alone's day in its time zone (else the device's), and on a timed date's day on its own clock for a reminder a day
 * or more ahead. Null for a date it can't read.
 */
function remindedFrom(value: string, timeZone: string | undefined, atNine: boolean): number | null {
  const zone = timeZone && validZone(timeZone) ? timeZone : "";
  const text = value.trim().replace(" ", "T");
  const viewer = formulaTimeZone(undefined);
  if (dateValueHasTime(text) && !atNine) return parseFormulaDate(new FormulaDate(text, zone), viewer)?.instant ?? null;
  const own = dateValueHasTime(text) ? shownDateParts(text, zone, true) : null;
  const day = own ? dateKey(own.date) : text.slice(0, 10);
  const clock = own ? ownClockOf(text, zone) : null;
  // A time kept on an offset of its own rings at 9:00 on that offset; one in a zone or on none, at 9:00 there.
  if (clock && !zone) return Date.parse(`${day}T09:00:00Z`) - clock.offset;
  return parseFormulaDate(new FormulaDate(`${day}T${String(ALL_DAY_REMINDER_HOUR).padStart(2, "0")}:00`, zone), viewer)?.instant ?? null;
}

/**
 * Whether an inline reminder reads as due: the moment it reminds at has come (remindedFrom, `timeZone` the date's).
 * It turns at that moment rather than with the day (today's date blue until 9:00 and red after, 9:40 with "1시간
 * 전" red from 8:40, 11:00 PM blue, yesterday red).
 */
export function reminderDateDue(value: string, reminder: string | undefined, now = new Date(), timeZone?: string) {
  if (!/^\d{4}-\d{2}-\d{2}/u.test(value.trim())) return false;
  const minutes = reminder === ON_ITS_DAY_REMINDER ? 0 : Number(reminder ?? 0);
  const atNine = !dateValueHasTime(value) || reminder === ON_ITS_DAY_REMINDER || reminderRingsAtNine(true, minutes);
  const from = remindedFrom(value, timeZone, atNine);
  return from !== null && from - minutes * 60_000 <= now.getTime();
}

/** The device's time zone. */
export function deviceTimeZone() {
  try {
    return Intl.DateTimeFormat().resolvedOptions().timeZone || "";
  } catch {
    return "";
  }
}

let accountTimeZone = "";

/**
 * The time zone "기본 설정 → 시간대" chose while "위치를 사용하여 자동으로
 * 시간대 설정" is off; empty while it follows
 * the device. The account's display preferences set it.
 */
export function setAccountTimeZone(zone: string) {
  accountTimeZone = zone;
}

/**
 * The person's time zone: the one chosen in 기본 설정, or the device's. A date
 * without a time reminds at 9:00 in it (chosen Adelaide, the reminder comes
 * at 9:00 there).
 */
export function chosenTimeZone() {
  return accountTimeZone || deviceTimeZone();
}

/**
 * The time zone a date with a time is written in: the device's, whichever one
 * 기본 설정 chose.
 */
export function localTimeZone() {
  return deviceTimeZone();
}

/** The next whole hour on the device's clock, "06:00" at 5:22. */
export function nextWholeHour(now = new Date()) {
  return `${String((now.getHours() + 1) % 24).padStart(2, "0")}:00`;
}

/**
 * The clock a date takes when its time is turned on, its start and end alike,
 * in the date window, a mention and a property alike: the next whole hour on
 * today, 9:00 on any other day. `day` is "YYYY-MM-DD"; an empty
 * date turned to today takes today's.
 */
export function clockForDay(day: string, now = new Date()) {
  return day === localDateTimeValue(now, false) ? nextWholeHour(now) : "09:00";
}

/** "2026-09-27T09:00" style value for a local date and time. */
export function localDateTimeValue(date: Date, withTime: boolean) {
  const pad = (value: number) => String(value).padStart(2, "0");
  const day = `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())}`;
  return withTime ? `${day}T${pad(date.getHours())}:${pad(date.getMinutes())}` : day;
}

/** Data attributes marking a date mention's reminder; the value is digits only. */
export function dateReminderHtmlAttributes(reminder: string | undefined, date: string, now = new Date(), timeZone?: string) {
  const value = safeDateReminderValue(reminder, date);
  if (!value) return "";
  return ` data-date-reminder="${value}"${reminderDateDue(date, value, now, timeZone) ? ' data-reminder-due="true"' : ""}`;
}
