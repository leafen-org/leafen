// The times offered to send a message later, and how it names a time: later
// today — at 9 in the morning, or once that is past at 1 in the afternoon —,
// tomorrow at 9, the coming Monday at 9, or one picked.
import type { Words } from "./words";
import { clockShape, reminderClock } from "./myPrefs";

export type Choice = { label: string; at: Date };

function at9(day: Date): Date {
  return new Date(day.getFullYear(), day.getMonth(), day.getDate(), 9, 0, 0, 0);
}

export function scheduleChoices(t: Words, language: string, now = new Date()): Choice[] {
  // At 9 today, else at 1: the first of them still to come.
  const today = [9, 13].map((clock) => new Date(now.getFullYear(), now.getMonth(), now.getDate(), clock)).find((one) => now < one);
  const tomorrow = at9(new Date(now.getFullYear(), now.getMonth(), now.getDate() + 1));
  const toMonday = ((8 - now.getDay()) % 7) || 7;
  const monday = at9(new Date(now.getFullYear(), now.getMonth(), now.getDate() + toMonday));
  const clock = new Intl.DateTimeFormat(language, clockShape());
  const hour = new Intl.DateTimeFormat(language, { hour: "numeric" });
  const day = new Intl.DateTimeFormat(language, { weekday: "long" });
  // Korean says a whole hour as the hour alone ("오전 9시") but for tomorrow's.
  const short = (at: Date) => (language.startsWith("ko") ? hour.format(at) : clock.format(at));
  const later = today ? [{ label: t("laterTodayAt", { time: short(today) }), at: today }] : [];
  const mondayChoice = { label: t("weekdayAt", { day: day.format(monday), time: short(monday) }), at: monday };
  // On a Sunday tomorrow is Monday: it is offered once, as Monday.
  if (toMonday === 1) return [...later, mondayChoice];
  return [...later, { label: t("tomorrowAt", { time: clock.format(tomorrow) }), at: tomorrow }, mondayChoice];
}

/** When a scheduled message goes, as the banner over the composer says it. */
export function whenLabel(t: Words, language: string, at: Date, now = new Date()): string {
  const clock = new Intl.DateTimeFormat(language, clockShape()).format(at);
  const tomorrow = new Date(now.getFullYear(), now.getMonth(), now.getDate() + 1);
  if (at.toDateString() === now.toDateString()) return t("todayAt", { time: clock });
  if (at.toDateString() === tomorrow.toDateString()) return t("sentTomorrowAt", { time: clock });
  const date = new Intl.DateTimeFormat(language, { month: "long", day: "numeric", weekday: "long" }).format(at);
  return t("weekdayAt", { day: date, time: clock });
}

// The reminder times offered on a message — said shorter in a to-do's snooze
// menu ("30 minutes" for "In 30 minutes").
export function reminderChoices(t: Words, language: string, now = new Date(), snooze = false): [string, Date][] {
  const clock = new Intl.DateTimeFormat(language, clockShape());
  // A day alone is at the reader's time for reminders.
  const at9 = (days: number) => new Date(now.getFullYear(), now.getMonth(), now.getDate() + days, ...reminderClock(), 0, 0);
  const toMonday = ((8 - now.getDay()) % 7) || 7;
  return [
    [t(snooze ? "min30" : "in30m"), new Date(now.getTime() + 30 * 60000)],
    [t(snooze ? "hour1" : "in1h"), new Date(now.getTime() + 3600000)],
    [t(snooze ? "hours3" : "in3h"), new Date(now.getTime() + 3 * 3600000)],
    [t("tomorrowAt", { time: clock.format(at9(1)) }), at9(1)],
    [t("mondayAt", { time: clock.format(at9(toMonday)) }), at9(toMonday)],
  ];
}
