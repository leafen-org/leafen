// How dates read in the reader's language, in one place: a date picker's
// weekday heads, a day in a date editor's field, a date's time and the words
// a typed time may carry.
import { BuddhistCalendar, CalendarDate, GregorianCalendar, toCalendar } from "@internationalized/date";
import { i18next } from "@/i18n";
import { activeDateLocale, shortTimeFields } from "@/lib/i18n";
import { dayOrderOf, type DayOrder } from "@/lib/dayOrder";
export type { DayOrder };
import { fullYear } from "@/lib/fullYear";
import { asciiDigitsText } from "@/lib/typedDigits";

// A picker heads its weeks with date-fns's "short" day names ('cccccc': "Su
// Mo …", "So Mo …", "أحد اثنين …", "א׳ ב׳ …"), a width Intl does not give;
// Sunday first. A language without such a locale here takes its catalog's
// (propertyCell:calendarWeekdays).
const NOTION_WEEKDAY_HEADS: Readonly<Record<string, readonly string[]>> = {
  en: ["Su", "Mo", "Tu", "We", "Th", "Fr", "Sa"],
  ko: ["일", "월", "화", "수", "목", "금", "토"],
  ja: ["日", "月", "火", "水", "木", "金", "土"],
  "zh-Hans": ["日", "一", "二", "三", "四", "五", "六"],
  "zh-Hant": ["日", "一", "二", "三", "四", "五", "六"],
  fr: ["di", "lu", "ma", "me", "je", "ve", "sa"],
  de: ["So", "Mo", "Di", "Mi", "Do", "Fr", "Sa"],
  es: ["do", "lu", "ma", "mi", "ju", "vi", "sá"],
  "pt-BR": ["dom", "seg", "ter", "qua", "qui", "sex", "sab"],
  it: ["dom", "lun", "mar", "mer", "gio", "ven", "sab"],
  nl: ["zo", "ma", "di", "wo", "do", "vr", "za"],
  sv: ["sö", "må", "ti", "on", "to", "fr", "lö"],
  nb: ["sø", "ma", "ti", "on", "to", "fr", "lø"],
  da: ["sø", "ma", "ti", "on", "to", "fr", "lø"],
  fi: ["su", "ma", "ti", "ke", "to", "pe", "la"],
  th: ["อา.", "จ.", "อ.", "พ.", "พฤ.", "ศ.", "ส."],
  vi: ["CN", "Th 2", "Th 3", "Th 4", "Th 5", "Th 6", "Th 7"],
  id: ["Min", "Sen", "Sel", "Rab", "Kam", "Jum", "Sab"],
  he: ["א׳", "ב׳", "ג׳", "ד׳", "ה׳", "ו׳", "ש׳"],
  ar: ["أحد", "اثنين", "ثلاثاء", "أربعاء", "خميس", "جمعة", "سبت"],
};

const WEEKDAY_KEYS = ["sun", "mon", "tue", "wed", "thu", "fri", "sat"] as const;

/** A date picker's weekday heads, Sunday first, in the screen's language or `language`. */
export function weekdayHeads(language = i18next.resolvedLanguage ?? i18next.language): string[] {
  const own = NOTION_WEEKDAY_HEADS[language];
  return own ? [...own] : WEEKDAY_KEYS.map((day) => i18next.t(`propertyCell:calendarWeekdays.${day}`, { lng: language }));
}

const formats = new Map<string, Intl.DateTimeFormat>();
function format(name: string, options: Intl.DateTimeFormatOptions) {
  const locale = activeDateLocale(), key = `${name} ${locale}`;
  let found = formats.get(key);
  if (!found) formats.set(key, found = new Intl.DateTimeFormat(locale, options));
  return found;
}
const clock = (hour: number, minute: number) => new Date(2000, 0, 1, hour, minute);

/**
 * A date's time on the default clock: the language's own short time
 * (its 'LT', lib/i18n.ts shortTimeFields), "10:17 AM", "오전 10:17", "10:17 ص",
 * and "10:17" or "18:00" where the language counts 24 hours, as German, Hebrew
 * and Japanese do — "05:21" where it writes the hour in two digits, as
 * German, Norwegian and Turkish do, "5:21" in Hebrew and Japanese.
 */
export function shortTime(hour: number, minute: number): string {
  return format("time", shortTimeFields()).format(clock(hour, minute));
}

/** A time on the 12-hour clock in the language's order and day period words: "2:05 PM", "오후 2:05", "2:05 م". */
export function twelveHourTime(hour: number, minute: number): string {
  return format("time12", { hour: "numeric", minute: "2-digit", hourCycle: "h12" }).format(clock(hour, minute));
}

// Where the "12시간" time format puts a time, by language: the day period
// first in Korean, Japanese and Chinese ("A h:mm"), after the time in the
// other languages ("h:mm A"). Another language takes its own 12-hour order
// (twelveHourTime), and so do German, French and Hebrew: their row stays,
// its 12 hours on the 12-hour clock as it says.
const TWELVE_HOUR_PERIOD_FIRST = new Set(["ko", "ja", "zh-Hans", "zh-Hant"]);
const TWELVE_HOUR_PERIOD_AFTER = new Set(["en", "da", "fi", "nb", "nl", "sv", "es", "pt-BR", "vi", "th", "id", "ar", "it", "pl"]);

/** Whether the language's short time (shortTime) counts 24 hours: "17:00" in Japanese, German or Portuguese. */
export function shortTimeCounts24Hours(): boolean {
  const cycle = format("time", shortTimeFields()).resolvedOptions().hourCycle;
  return cycle === "h23" || cycle === "h24";
}

/**
 * A time in a date's chosen "12시간" time format, as the language writes it:
 * "오후 5:00", "午後 5:00", "5:00 PM", "5:00 PM" in Portuguese; in
 * German "5:00 PM" too, the language's own 12-hour clock.
 */
export function chosenTwelveHourTime(hour: number, minute: number): string {
  const language = i18next.resolvedLanguage ?? i18next.language;
  const first = TWELVE_HOUR_PERIOD_FIRST.has(language);
  if (!first && !TWELVE_HOUR_PERIOD_AFTER.has(language)) return twelveHourTime(hour, minute);
  const parts = format("time12", { hour: "numeric", minute: "2-digit", hourCycle: "h12" }).formatToParts(clock(hour, minute));
  const part = (type: Intl.DateTimeFormatPartTypes) => parts.find((each) => each.type === type)?.value ?? "";
  const time = `${part("hour")}:${part("minute")}`, period = part("dayPeriod");
  if (!period) return time;
  return first ? `${period} ${time}` : `${time} ${period}`;
}

/**
 * A day as the date editor writes it in its field: "Nov 1, 2026" in
 * English and the language's numeric date elsewhere, "2026. 11. 1.",
 * "1.11.2026", "2026/11/1", "1‏/11‏/2026".
 */
export function dayFieldText(date: Date): string {
  return isEnglish()
    ? format("dayMedium", { year: "numeric", month: "short", day: "numeric" }).format(date)
    : format("dayNumeric", { year: "numeric", month: "numeric", day: "numeric" }).format(date);
}

// The calendar other than the Gregorian that a language's day field writes
// in (dayFieldText): Thai counts the Buddhist era on the Gregorian months
// ("24/11/2569" is 2026-11-24). A calendar
// of other months is never written (activeDateLocale).
const LANGUAGE_CALENDARS: Readonly<Record<string, () => BuddhistCalendar>> = {
  buddhist: () => new BuddhistCalendar(),
};

/**
 * A day typed as the language's day field writes one (dayFieldText) as its
 * Gregorian year, month and day: in Thai "24/11/2569" is 2026-11-24, as the
 * field shows it — read as a Gregorian year, Enter in an unchanged field
 * moved the day 543 years on, so a day reads as the field writes it. Null
 * for a day that calendar hasn't,
 * or a calendar this doesn't know.
 */
export function languageCalendarDay(year: number, month: number, day: number): [number, number, number] | null {
  const calendar = format("dayNumeric", { year: "numeric", month: "numeric", day: "numeric" }).resolvedOptions().calendar;
  if (isEnglish() || calendar === "gregory" || calendar === "iso8601") return [year, month, day];
  const own = LANGUAGE_CALENDARS[calendar];
  if (!own || ![year, month, day].every(Number.isInteger) || year < 1) return null;
  const written = new CalendarDate(own(), year, month, day);
  if (written.year !== year || written.month !== month || written.day !== day) return null;
  const gregorian = toCalendar(written, new GregorianCalendar());
  return [gregorian.year, gregorian.month, gregorian.day];
}


type LanguageDayWords = { months: Array<[string, number]>; literals: Set<string>; monthMark: string; dayEnd: string };
const dayWordsByLocale = new Map<string, LanguageDayWords>();
const plainWord = (text: string) => withoutDirectionMarks(text).toLowerCase().replace(/[\s\p{P}]+/gu, "");

// The language's month names as its dates write them, long and short, alone
// and beside a day ("декабря"), and English's, which a date field reads in
// any language ("Mar 5" in Korean), the longest first; the
// words its long date writes between them ("年", "de", "г"); the word a month
// written as its number carries ("11월"), and the one its long date ends on
// after the day ("일", "日").
function languageDayWords(): LanguageDayWords {
  const locale = activeDateLocale();
  let words = dayWordsByLocale.get(locale);
  if (words) return words;
  const months = new Map<string, number>();
  // Each Gregorian month by its mid-month day, numbered as the language's
  // dates count it.
  for (let gregorian = 1; gregorian <= 12; gregorian += 1) {
    const day = new Date(2000, gregorian - 1, 15);
    const month = Number(asciiDigitsText(new Intl.DateTimeFormat(locale, { month: "numeric" }).format(day)).replace(/\D/gu, ""));
    for (const [names, options] of [locale, "en"].flatMap((each) => ([{ month: "long" }, { month: "short" }, { month: "long", day: "numeric" },
      { month: "short", day: "numeric" }] as const).map((option) => [each, option] as const))) {
      const name = new Intl.DateTimeFormat(names, options).formatToParts(day).find((part) => part.type === "month")?.value ?? "";
      const plain = plainWord(name);
      if (plain && !/\p{Nd}/u.test(plain) && !months.has(plain)) months.set(plain, names === locale ? month : gregorian);
    }
  }
  const long = format("dayLong", { year: "numeric", month: "long", day: "numeric" }).formatToParts(new Date(2000, 10, 22));
  const literals = new Set(long.filter((part) => part.type === "literal").map((part) => plainWord(part.value)).filter(Boolean));
  const monthPart = asciiDigitsText(long.find((part) => part.type === "month")?.value ?? ""), dayAt = long.findIndex((part) => part.type === "day");
  const monthMark = /\d/u.test(monthPart) ? monthPart.replace(/\P{L}/gu, "").toLowerCase() : "";
  const dayEnd = long.slice(dayAt + 1).every((part) => part.type === "literal") ? plainWord(long.slice(dayAt + 1).map((part) => part.value).join("")) : "";
  words = { months: [...months].sort((a, b) => b[0].length - a[0].length), literals, monthMark, dayEnd };
  dayWordsByLocale.set(locale, words);
  return words;
}

/**
 * A day typed in a date field as the language writes one, read by one rule
 * wherever a person types a day (a date cell, a form, a date mention's
 * editor): its numbers in the language's order ("3/12/2026" and "3/12" are
 * December 3 in Arabic, German or French, March 12 in English), or in
 * `order`, a property's numeric format; a four-digit first number its year,
 * a two-digit year fullYear's ("12/31/99" is 1999); three numbers that make
 * no day in that order the one they make month, day or year first
 * ("21/11/02" is November 21, 2002 and "99.12.31" 1999-12-31 in Korean; in a
 * year/month/day format "21/11/02" is 2021-11-02); a year and month alone
 * ("2019-02") the month's first day;
 * its month by name in the language ("4 ديسمبر 2026", "4. Dezember 2026",
 * "4 de diciembre de 2026") or with the words its dates write ("2026年12月4日",
 * "12月4日", "2026년 7월 9일", "3월 5일" — a month by its number and word ends
 * on the day's word: "3월 5일", not "3월 5"). A day
 * without its year is in `fallbackYear`, or the year it gives for the month
 * and day. Undefined for text that isn't a day so written (the caller reads it
 * otherwise); null for one the calendar hasn't. Its year, month and day are
 * the language's calendar's (languageCalendarDay) unless `order` is given.
 */
export function readTypedDay(text: string, order?: DayOrder,
  fallbackYear: number | ((month: number, day: number) => number) = new Date().getFullYear()): [number, number, number] | null | undefined {
  const { months, literals, monthMark, dayEnd } = languageDayWords();
  let rest = withoutDirectionMarks(text).toLowerCase(), month: number | undefined;
  for (const [name, number] of months) {
    if (!rest.includes(name)) continue;
    month = number;
    rest = rest.replace(name, " ");
    break;
  }
  const marked = month === undefined && monthMark ? new RegExp(`(\\d{1,2})\\s*${monthMark}`, "u").exec(rest) : null;
  if (marked) {
    if (dayEnd && !plainWord(rest).endsWith(dayEnd)) return undefined;
    month = Number(marked[1]);
    rest = rest.replace(marked[0], " ");
  }
  const numbers = Array.from(rest.matchAll(/\d+/gu), (match) => match[0]);
  const leftover = rest.replace(/\d+/gu, " ").split(/[\s\p{P}]+/u).filter((word) => word && !literals.has(plainWord(word)));
  if (leftover.length || !numbers.length || numbers.length > 3 || (month === undefined && numbers.length < 2)) return undefined;
  const values = numbers.map(Number), dayOrder = order ?? dayOrderOf(activeDateLocale());
  const on = (year: number, month: number, day: number) => order ? [year, month, day] as [number, number, number] : languageCalendarDay(year, month, day);
  // The day those numbers make, the year the one at `yearAt`.
  const at = (yearAt: number, month: number, day: number) => on(fullYear(numbers[yearAt], order ? 0 : languageCalendarYear(2000) - 2000), month, day);
  if (month !== undefined && numbers.length > 2) return undefined;
  if (numbers.length < (month === undefined ? 3 : 2)) {
    if (month === undefined && /^\d{4}-\d{2}$/u.test(rest.trim())) return at(0, values[1], 1);
    const [monthOf, day] = month !== undefined ? [month, values[0]] : dayOrder === "dmy" ? [values[1], values[0]] : [values[0], values[1]];
    const yearless = typeof fallbackYear === "number" ? fallbackYear : fallbackYear(monthOf, day);
    return on(order ? yearless : languageCalendarYear(yearless), monthOf, day);
  }
  let days: Array<[number, number, number] | null>;
  if (month !== undefined) {
    // Of two short numbers beside a month's name the year is the language's ("99년 12월 31일"), else the other ("Dec 31, 99" in Korean).
    const yearAt = numbers[0].length > 2 ? 0 : numbers[1].length > 2 || dayOrder !== "ymd" ? 1 : 0;
    days = [at(yearAt, month, values[1 - yearAt]), numbers[0].length > 2 || numbers[1].length > 2 ? null : at(1 - yearAt, month, values[yearAt])];
  } else {
    // A four-digit first number is a year ("2026/12/4"), and a four-digit
    // last one after a year-first language's month and day ("12/4/2026").
    const written = (shape: DayOrder) => shape === "dmy" ? at(2, values[1], values[0]) : shape === "mdy" ? at(2, values[0], values[1])
      : numbers[0].length > 1 ? at(0, values[1], values[2]) : null;
    const first = dayOrder === "ymd" ? "mdy" : dayOrder, others: DayOrder[] = order ? order === "ymd" ? ["ymd"] : [] : ["mdy", "dmy", "ymd"];
    days = (numbers[0].length > 2 ? ["ymd" as const] : [first, ...others]).map(written);
  }
  return days.find((day) => day && isRealDay(day)) ?? days[0];
}

function isRealDay([year, month, day]: [number, number, number]) {
  return month >= 1 && month <= 12 && new Date(year, month - 1, day).getDate() === day;
}

/**
 * The year a day typed without one is in for a date field: the one that puts
 * it nearest today, so "3월 5일" and "3/5" late in November 2026 read as
 * March 2027 and "11/20" as this November.
 */
export function nearestYear(month: number, day: number, today = new Date()): number {
  const now = new Date(today.getFullYear(), today.getMonth(), today.getDate()).getTime();
  const away = (year: number) => Math.abs(new Date(year, month - 1, day).getTime() - now);
  return [today.getFullYear(), today.getFullYear() - 1, today.getFullYear() + 1].reduce((best, year) => away(year) < away(best) ? year : best);
}

/**
 * A day typed in a date field, read past its format's own shape, so a
 * person need not type it as the format writes it: a day named by a word or its
 * beginning ("내일", "y", "mon"; typedDayName); else as readTypedDay reads it
 * in the format's `order`, or as the language writes one where that order
 * makes no day ("11/20" in a day/month/year field), a day without its year in
 * the year nearest today (nearestYear). Undefined for text that isn't a day so
 * written; null for one the calendar hasn't. Text that came from elsewhere
 * (`whole`: a paste, a fill) names a day by a whole word alone.
 */
export function readFieldDay(text: string, order?: DayOrder, today = new Date(), whole = false): [number, number, number] | null | undefined {
  const named = typedDayName(text, today, whole);
  if (named) return named;
  const near = (month: number, day: number) => nearestYear(month, day, today), day = readTypedDay(text, order, near);
  return day && order && !isRealDay(day) ? readTypedDay(text, undefined, near) ?? null : day;
}

/**
 * A day typed as a word naming it, or the word's beginning, in the language or
 * in English, in every date field (a date filter's day and range fields, a
 * date property's day): today's, tomorrow's or yesterday's name, today's
 * first ("y", "t", "tom", "어", "내" — "t" and "to" today); else a weekday's,
 * Sunday first, the nearest such day within three either way and a week on
 * for today's own (on Thursday, December 3: "mon" and "월" November 30, "w"
 * December 2, "th" December 10, "sun" and "일" December 6); else a month's,
 * the first of it this month or after ("dec" December 1, "nov" and "jan" the
 * next year's, "ma" March). Words alone: text with a digit is not
 * one. Undefined for other text.
 * With `whole` the word names it whole, or as a date shortens it ("Nov",
 * "Mon", "Sept", "월"): a beginning is a person's shorthand in a field that
 * shows them the day it makes, while a word pasted into a date column — a
 * box's "Yes", "No" — became yesterday and November 1 unseen.
 */
function typedDayName(text: string, today: Date, whole: boolean): [number, number, number] | undefined {
  const typed = plainWord(text);
  if (!typed || /\p{N}/u.test(typed)) return undefined;
  const at = (year: number, month: number, day: number): [number, number, number] => {
    const date = new Date(year, month, day);
    return [date.getFullYear(), date.getMonth() + 1, date.getDate()];
  };
  for (const locale of new Set([activeDateLocale(), "en", ...(whole ? ["en-GB"] : [])])) {
    const names = dayNamesIn(locale), found = (list: DayNames) => whole
      ? list.findIndex(({ name, short }) => name === typed || short === typed) : list.findIndex(({ name }) => name.startsWith(typed));
    const fromToday = found(names.fromToday);
    if (fromToday >= 0) return at(today.getFullYear(), today.getMonth(), today.getDate() + DAYS_FROM_TODAY[fromToday]);
    const weekday = found(names.weekdays);
    if (weekday >= 0) {
      const ahead = (weekday - today.getDay() + 7) % 7;
      return at(today.getFullYear(), today.getMonth(), today.getDate() + (ahead === 0 ? 7 : ahead > 3 ? ahead - 7 : ahead));
    }
    const month = found(names.months);
    if (month >= 0) return at(today.getFullYear() + (month < today.getMonth() ? 1 : 0), month, 1);
  }
  return undefined;
}

// Today's, tomorrow's and yesterday's names, in that order.
const DAYS_FROM_TODAY = [0, 1, -1];
type DayNames = Array<{ name: string; short?: string }>;
const dayNamesByLocale = new Map<string, { fromToday: DayNames; weekdays: DayNames; months: DayNames }>();
function dayNamesIn(locale: string) {
  let names = dayNamesByLocale.get(locale);
  if (!names) {
    const relative = new Intl.RelativeTimeFormat(locale, { numeric: "auto" });
    const namesOf = (part: "weekday" | "month", days: readonly Date[]) => {
      const [long, short] = (["long", "short"] as const).map((style) => new Intl.DateTimeFormat(locale, { [part]: style }));
      return days.map((day) => ({ name: plainWord(long.format(day)), short: plainWord(short.format(day)) }));
    };
    names = {
      fromToday: DAYS_FROM_TODAY.map((days) => ({ name: plainWord(relative.format(days, "day")) })),
      // 2000-01-02 was a Sunday.
      weekdays: namesOf("weekday", Array.from({ length: 7 }, (_, index) => new Date(2000, 0, 2 + index))),
      months: namesOf("month", Array.from({ length: 12 }, (_, index) => new Date(2000, index, 15))),
    };
    dayNamesByLocale.set(locale, names);
  }
  return names;
}

/**
 * A day typed as a property's short format writes one ("3월 5", "Mar 5",
 * "thg 3 5", Japanese "3 5"; shortMonthDay): the month's own part as the
 * language writes it beside a day, then the day — read by that shape, the
 * field's format 'MMM d'. Its month and day, or null for other text.
 */
export function readShortMonthDay(text: string): [number, number] | null {
  const typed = plainDateDraft(text).trim().toLowerCase();
  let found: [number, number] | null = null;
  for (let month = 1, longest = 0; month <= 12; month += 1) {
    const part = format("shortDay", { month: "short", day: "numeric" }).formatToParts(new Date(2000, month - 1, 15)).find((each) => each.type === "month");
    const name = plainDateDraft(part?.value ?? "").toLowerCase();
    const day = name.length > longest && typed.startsWith(name) ? /^\s+(\d{1,2})$/u.exec(typed.slice(name.length)) : null;
    if (day) [found, longest] = [[month, Number(day[1])], name.length];
  }
  return found;
}

// A Gregorian year as the language's calendar counts it (2026 is 2569 in
// Thai).
function languageCalendarYear(year: number) {
  const calendar = format("dayNumeric", { year: "numeric", month: "numeric", day: "numeric" }).resolvedOptions().calendar;
  const own = isEnglish() ? undefined : LANGUAGE_CALENDARS[calendar];
  return own ? toCalendar(new CalendarDate(year, 7, 1), own()).year : year;
}

const DIRECTION_MARKS = /[‎‏؜]/gu;

/** Typed date text without the direction marks a right-to-left date carries. */
export function withoutDirectionMarks(value: string): string {
  return value.replace(DIRECTION_MARKS, "");
}

/**
 * A typed day as its readers take it: without direction marks, its digits in
 * any script or full-width as ASCII ("٢٤/١١/٢٠٢٦", "２０２６／１２／４";
 * asciiDigitsText), as a number cell reads them.
 */
export function plainDateDraft(value: string): string {
  return asciiDigitsText(withoutDirectionMarks(value));
}

/**
 * A typed time with the language's day period words ("ص", "午前", "ap.") read
 * as "am" or "pm" after it, its digits in any script or full-width as ASCII
 * ("١٠:٣٠", "１０：３０"; asciiDigitsText).
 */
export function plainTimeDraft(value: string): string {
  let text = asciiDigitsText(withoutDirectionMarks(value)).trim().toLowerCase();
  for (const [hour, mark] of [[9, "am"], [21, "pm"]] as const) {
    const word = format("time12", { hour: "numeric", minute: "2-digit", hourCycle: "h12" }).formatToParts(clock(hour, 0))
      .find((part) => part.type === "dayPeriod")?.value.toLowerCase();
    if (!word || word === mark || !text.includes(word)) continue;
    text = `${text.replace(word, "").trim()} ${mark}`;
  }
  return text;
}

function isEnglish() {
  return activeDateLocale().toLowerCase().startsWith("en");
}
