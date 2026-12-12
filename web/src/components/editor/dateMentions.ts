import { clockName, formatDayAs, makeDate, ownClockOf, relativeDayLabel, shownDateParts } from "@/components/database/dateUtils";
import { clockOffset, formulaTimeZone, validZone, wallFromUtc } from "@/components/database/formulaDates";
import { chosenTwelveHourTime, shortTime } from "@/lib/dateWords";
import { activeDateLocale } from "@/lib/i18n";
import { dateReminderHtmlAttributes } from "@/lib/dateReminders";
import { escapeHtml } from "./richtextHtmlEscaping";

/**
 * The formats a date mention shows its date in: "@2026년 10월 9일",
 * "@10월 9", "@10/09/2026", "@09/10/2026",
 * "@2026/10/09" or relative to today — "@오늘", "@내일", "@어제", a weekday
 * of this week, "@다음주 금요일" or "@지난주 금요일" (weeks from Monday), and
 * the full date beyond. A mention without one reads as relative.
 */
export const DATE_MENTION_FORMATS = ["full", "short", "month_day_year", "day_month_year", "year_month_day", "relative"] as const;
export type DateMentionFormat = typeof DATE_MENTION_FORMATS[number];

export function safeDateMentionFormat(value: unknown): DateMentionFormat | undefined {
  return typeof value === "string" && (DATE_MENTION_FORMATS as readonly string[]).includes(value)
    ? value as DateMentionFormat
    : undefined;
}

/**
 * How a date mention with a time shows it ("시간 형식"): none kept, the
 * language's short time, its row naming that format (shownTimeFormat); 12
 * hours chosen, the 12-hour form in the language (chosenTwelveHourTime); 24
 * hours ("9:00"); or not at all.
 */
export const DATE_MENTION_TIME_FORMATS = ["hidden", "12", "24"] as const;
export type DateMentionTimeFormat = typeof DATE_MENTION_TIME_FORMATS[number];

export function safeDateMentionTimeFormat(value: unknown): DateMentionTimeFormat | undefined {
  return typeof value === "string" && (DATE_MENTION_TIME_FORMATS as readonly string[]).includes(value)
    ? value as DateMentionTimeFormat
    : undefined;
}

function startOfLocalDay(date: Date) {
  const next = new Date(date);
  next.setHours(0, 0, 0, 0);
  return next;
}

type ShownPart = { date: Date; time: string };

// A mention's time zone when this device knows it; "" otherwise, its times then on no clock unless written with one.
const knownZone = (timeZone?: string) => timeZone && validZone(timeZone) ? timeZone : "";

/**
 * One end of a date mention: its day and time on the reader's clock, a time kept on a clock of its own — its time
 * zone, or the offset or "Z" it was written with — read there, in each of its formats (in Seoul, New York's
 * 2026-11-20 10:00, kept by its zone or by "-05:00", reads "@지난주 토요일 오전
 * 12:00", "@2026년 11월 21일 오전 12:00", "@11/21/2026 오전 12:00", "@11월 21 0:00" in 24 hours and "@2026년 11월 21일"
 * with its time hidden, and names no clock); or on its own clock (`own`), as a copy gives it. A day, and a time on no
 * clock of its own, as written.
 */
function mentionPart(value: string, zone: string, own: boolean): ShownPart | null {
  return shownDateParts(value, zone, own);
}

function mentionTimeWords(time: string, timeFormat?: string) {
  const shown = safeDateMentionTimeFormat(timeFormat);
  const [hour, minute] = time.split(":").map(Number);
  if (!time || shown === "hidden" || Number.isNaN(hour) || Number.isNaN(minute)) return "";
  if (shown === "24") return `${hour}:${String(minute).padStart(2, "0")}`;
  return shown === "12" ? chosenTwelveHourTime(hour, minute) : shortTime(hour, minute);
}

function mentionDayWords(date: Date, today: Date, format: DateMentionFormat) {
  if (format === "relative") return relativeDayLabel(date, today) ?? formatDayAs(date, "full");
  return formatDayAs(date, format);
}

// Today on a date's own clock, as a copy judges its relative words (⌘C within a line in Seoul at 23:55 in New York:
// its 2026-11-28 10:00 "@오늘 오전 10:00 (GMT-5)"); the reader's today for a date on none.
function todayOnItsClock(value: string, zone: string, now: Date) {
  const clock = ownClockOf(value, zone);
  if (!clock) return startOfLocalDay(now);
  const wall = wallFromUtc(now.getTime() + (zone ? clockOffset({ zone }, now.getTime()) : clock.offset));
  return makeDate(wall.year, wall.month, wall.day) ?? startOfLocalDay(now);
}

/**
 * The clock a copy or a pointer's tip names after a date mention's time, " (GMT-5)", " (UTC)": `part`'s own clock,
 * when the mention's start keeps a clock whose offset is not the reader's; "" otherwise (a zone at the reader's
 * offset, as Tokyo's for Seoul, names none): "2026년 11월 20일 10:00 오전 (GMT-5)",
 * "수요일 오후8:00 (UTC)", Tokyo's with none.
 */
export function dateMentionClockName(part: string, timeZone?: string, start = part) {
  const zone = knownZone(timeZone);
  const startClock = ownClockOf(start, zone);
  if (!startClock || startClock.offset === clockOffset({ zone: formulaTimeZone(undefined) }, startClock.instant)) return "";
  const clock = ownClockOf(part, zone);
  return clock ? ` (${clockName(clock.offset, zone || (clock.offset === 0 ? "UTC" : ""))})` : "";
}

type MentionWordsOptions = { now?: Date; format?: string; timeFormat?: string; timeZone?: string; own?: boolean };

/**
 * A date mention's words, the one place they are made: on the reader's clock, as its chip shows them, or on its own
 * clock (`own`), as a copy gives them, naming that clock after a time when it is not the reader's ("(GMT-5)", "(UTC)";
 * a zone at the reader's offset names none), as ⌘C gives them ("2026년 11월 27일 오전 9:00 (GMT-5) →
 * 오전 11:00", Tokyo's "2026년 11월 25일 오전 10:00" for a reader in Seoul). A range's end on its start's day says its
 * time alone, in a mention and a copy ("@2026년 11월 21일 오전 12:00 → 오전 12:00").
 */
function dateMentionWords(value: string, end: string, options: MentionWordsOptions) {
  const { now = new Date(), timeFormat, own = false } = options;
  const format = safeDateMentionFormat(options.format) ?? "relative";
  const zone = knownZone(options.timeZone);
  const today = own ? todayOnItsClock(value, zone, now) : startOfLocalDay(now);
  const said = (shown: ShownPart) => {
    const day = mentionDayWords(shown.date, today, format);
    const time = mentionTimeWords(shown.time, timeFormat);
    return time ? `${day} ${time}` : day;
  };
  const clockWords = (part: string) => own ? dateMentionClockName(part, zone, value) : "";
  const start = mentionPart(value, zone, own);
  const startWords = `${start ? said(start) : value}${start ? clockWords(value) : ""}`;
  if (!end) return startWords;
  const last = mentionPart(end, zone, own);
  if (!last) return `${startWords} → ${end}`;
  const endTime = mentionTimeWords(last.time, timeFormat);
  if (start && endTime && start.date.getTime() === last.date.getTime()) return `${startWords} → ${endTime}`;
  return `${startWords} → ${said(last)}${clockWords(end)}`;
}

/** One end of a date mention as its reader's screen says it (dateMentionWords). */
export function dateMentionLabel(value: string, now = new Date(), format?: string, timeFormat?: string, timeZone?: string) {
  return dateMentionWords(value, "", { now, format, timeFormat, timeZone });
}

/** A date mention as its chip shows it, "@" first when its stored words have one (dateMentionWords). */
export function dateMentionDisplayText(
  value: string,
  storedText = "",
  now = new Date(),
  end = "",
  format?: string,
  timeFormat?: string,
  timeZone?: string,
) {
  const prefix = storedText.trimStart().startsWith("@") ? "@" : "";
  return `${prefix}${dateMentionWords(value, end, { now, format, timeFormat, timeZone })}`;
}

/**
 * A date mention's text in a copy for other apps: the date itself on its own clock, with no "@" and no "오늘" that
 * would be wrong another day — "@오늘" copies as "2026년 11월 6일" — and its clock named
 * when it is not the reader's (dateMentionWords).
 */
export function dateMentionCopyText(value: string, end = "", format?: string, timeFormat?: string, timeZone?: string) {
  const shown = safeDateMentionFormat(format);
  return dateMentionWords(value, end, { format: !shown || shown === "relative" ? "full" : shown, timeFormat, timeZone, own: true });
}

/**
 * A date mention's words copied from within one line: in its own format on its own clock, its clock named when it is
 * not the reader's ("@오늘 오전 10:00 (GMT-5)", "@어제 오전 9:00 (GMT-5) → 오전 11:00");
 * a mention on the reader's clock as its chip shows it.
 */
export function dateMentionShownCopyText(value: string, end = "", format?: string, timeFormat?: string, timeZone?: string, now = new Date()) {
  return dateMentionWords(value, end, { now, format, timeFormat, timeZone, own: true });
}

// A time as a pointer's tip says it, on the 12-hour clock whatever time format the mention shows (a 15:00 shown
// "15:00", or hidden, tips "오후3:00"): its clock first and its half of the day
// after it, "10:00 오전", or (`halfFirst`) the half of the day against the clock where the language puts it first,
// "오전10:00".
function tipClock(time: string, halfFirst: boolean) {
  const [hour, minute] = time.split(":").map(Number);
  const parts = new Intl.DateTimeFormat(activeDateLocale(), { hour: "numeric", minute: "2-digit", hour12: true })
    .formatToParts(new Date(2000, 0, 1, hour, minute));
  const half = parts.findIndex((part) => part.type === "dayPeriod");
  const clock = parts.filter((part) => part.type !== "dayPeriod").map((part) => part.value).join("").trim();
  if (half < 0) return clock;
  return halfFirst && half < parts.findIndex((part) => part.type === "hour") ? `${parts[half].value}${clock}` : `${clock} ${parts[half].value}`;
}

/**
 * A date mention's words in the tip a resting pointer brings, on its own clock and naming that clock when it is not
 * the reader's (dateMentionClockName), in the form its chip does not show (in
 * Seoul): a relative mention its full date, "2026년 11월 25일 10:00 오전"; any other format its words relative to
 * today there, "수요일 오전10:00", "오늘", "지난주 금요일 오전10:00 (GMT-5)", the full date beyond, "2027년 1월 15일
 * 오후3:00"; a time always (tipClock). An end on its start's day says its time alone, "→ 11:00 오전"; another day's
 * end its words, "→ 목요일 오전11:00". "" for a date it can't read.
 */
export function dateMentionTipText(value: string, end = "", format?: string, timeZone?: string, now = new Date()) {
  const zone = knownZone(timeZone);
  const relative = (safeDateMentionFormat(format) ?? "relative") === "relative";
  const today = todayOnItsClock(value, zone, now);
  const said = (shown: ShownPart) => {
    const day = relative ? formatDayAs(shown.date, "full") : relativeDayLabel(shown.date, today) ?? formatDayAs(shown.date, "full");
    return shown.time ? `${day} ${tipClock(shown.time, !relative)}` : day;
  };
  const start = mentionPart(value, zone, true);
  if (!start) return "";
  const startWords = `${said(start)}${dateMentionClockName(value, zone)}`;
  const last = end ? mentionPart(end, zone, true) : null;
  if (!last) return startWords;
  if (last.time && start.date.getTime() === last.date.getTime()) return `${startWords} → ${tipClock(last.time, false)}`;
  return `${startWords} → ${said(last)}${dateMentionClockName(end, zone, value)}`;
}

/**
 * A date mention element. Its label changes with the day, so it keeps the
 * text the collaborative document stores in `data-text` whenever they differ.
 */
export function dateMentionHtml({
  value,
  end,
  timeZone,
  reminder,
  format,
  timeFormat,
  displayText,
  storedText,
  html,
}: {
  value: string;
  end?: string;
  timeZone?: string;
  reminder?: string;
  format?: string;
  timeFormat?: string;
  displayText: string;
  storedText: string;
  html: string;
}) {
  const endAttribute = end ? ` data-date-end="${escapeHtml(end)}"` : "";
  const zone = timeZone ? ` data-date-time-zone="${escapeHtml(timeZone)}"` : "";
  const shownFormat = safeDateMentionFormat(format);
  const shownTime = safeDateMentionTimeFormat(timeFormat);
  const formatAttribute = (shownFormat ? ` data-date-format="${shownFormat}"` : "")
    + (shownTime ? ` data-date-time-format="${shownTime}"` : "");
  const stored = displayText !== storedText ? ` data-text="${escapeHtml(storedText)}"` : "";
  return `<span data-mention="date" data-date="${escapeHtml(value)}"${endAttribute}${zone}${formatAttribute}`
    + `${dateReminderHtmlAttributes(reminder, value, undefined, timeZone)}${stored} contenteditable="false">${html}</span>`;
}
