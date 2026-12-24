// How a reminder's time is said: "today at 5:00 PM", "every weekday at
// 9:00 AM", in the screen's language — the days of the week and dates as the
// browser says them.
import { clockShape } from "./myPrefs";
import type { ReminderRepeat } from "./remindersWire.generated";
import { messengerLanguage, type Words } from "./words";

const WEEKDAYS = ["sunday", "monday", "tuesday", "wednesday", "thursday", "friday", "saturday"];
const WORKDAYS = WEEKDAYS.slice(1, 6).join();

/** A day of the week by its name in the screen's language, 0 for Sunday. */
export const weekdayName = (day: number, language = messengerLanguage()): string =>
  new Intl.DateTimeFormat(language, { weekday: "long", timeZone: "UTC" }).format(Date.UTC(2024, 0, 7 + day));

/** When a reminder comes, or how it comes again and again; from now (a
 * line's own time, for one written down), in the reader's zone or another. */
export function sayWhen(t: Words, at: Date, repeat?: ReminderRepeat, { now = new Date(), zone }: { now?: Date; zone?: string } = {}): string {
  const language = messengerLanguage();
  const said = (shape: Intl.DateTimeFormatOptions) => new Intl.DateTimeFormat(language, { ...shape, timeZone: zone }).format(at);
  const time = said(clockShape());
  const dayOf = (one: Date) => Date.parse(new Intl.DateTimeFormat("en-CA", { timeZone: zone, year: "numeric", month: "2-digit", day: "2-digit" }).format(one));
  const away = (dayOf(at) - dayOf(now)) / 86400000;
  const another = new Date(dayOf(at)).getUTCFullYear() !== new Date(dayOf(now)).getUTCFullYear();
  const date = said({ month: "long", day: "numeric", ...(another ? { year: "numeric" } : {}) });
  if (!repeat) {
    // A weekday beside the date, so a wrong day is seen for one.
    const day = away === 0 || away === 1 ? new Intl.RelativeTimeFormat(language, { numeric: "auto" }).format(away, "day")
      : said({ weekday: "long", month: "long", day: "numeric", ...(another ? { year: "numeric" } : {}) });
    return t("remindDayTime", { day, time });
  }
  if (repeat.frequency === "monthly") return t("remindMonthly", { day: repeat.day ?? at.getDate(), time });
  if (repeat.frequency === "yearly") return t("remindYearly", { date: said({ month: "long", day: "numeric" }), time });
  const on = repeat.weekdays ?? [];
  if (repeat.frequency === "daily" || on.length === 7 && repeat.interval !== 2) return t("remindDaily", { time });
  if (on.join() === WORKDAYS && repeat.interval !== 2) return t("remindWeekdays", { time });
  const names = [1, 2, 3, 4, 5, 6, 0].filter((day) => on.includes(WEEKDAYS[day]!)).map((day) => weekdayName(day, language));
  const days = new Intl.ListFormat(language, { type: "conjunction" }).format(names);
  return t(repeat.interval === 2 ? "remindBiweekly" : "remindWeekly", { days, date, time });
}
