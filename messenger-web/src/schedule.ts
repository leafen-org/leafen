// The times Slack offers to send a message later, and how it names a time:
// tomorrow at 9 in the morning, the coming Monday at 9, or one picked.
import type { Words } from "./words";
import { clockShape, reminderClock } from "./myPrefs";

export type Choice = { label: string; at: Date };

function at9(day: Date): Date {
  return new Date(day.getFullYear(), day.getMonth(), day.getDate(), 9, 0, 0, 0);
}

export function scheduleChoices(t: Words, language: string, now = new Date()): Choice[] {
  const tomorrow = at9(new Date(now.getFullYear(), now.getMonth(), now.getDate() + 1));
  const toMonday = ((8 - now.getDay()) % 7) || 7;
  const monday = at9(new Date(now.getFullYear(), now.getMonth(), now.getDate() + toMonday));
  const clock = new Intl.DateTimeFormat(language, clockShape());
  const hour = new Intl.DateTimeFormat(language, { hour: "numeric" });
  const day = new Intl.DateTimeFormat(language, { weekday: "long" });
  const mondayChoice = { label: t("weekdayAt", { day: day.format(monday), time: language.startsWith("ko") ? hour.format(monday) : clock.format(monday) }), at: monday };
  // On a Sunday tomorrow is Monday: Slack offers it once, as Monday.
  if (toMonday === 1) return [mondayChoice];
  return [{ label: t("tomorrowAt", { time: clock.format(tomorrow) }), at: tomorrow }, mondayChoice];
}

/** When a scheduled message goes, as the banner over the composer says it. */
export function whenLabel(t: Words, language: string, at: Date, now = new Date()): string {
  const clock = new Intl.DateTimeFormat(language, clockShape()).format(at);
  const tomorrow = new Date(now.getFullYear(), now.getMonth(), now.getDate() + 1);
  if (at.toDateString() === now.toDateString()) return clock;
  if (at.toDateString() === tomorrow.toDateString()) return t("tomorrowAt", { time: clock });
  const date = new Intl.DateTimeFormat(language, { month: "long", day: "numeric", weekday: "long" }).format(at);
  return t("weekdayAt", { day: date, time: clock });
}

// The reminder times Slack offers on a message — said shorter in a to-do's
// snooze menu ("30 minutes" for "In 30 minutes").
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
