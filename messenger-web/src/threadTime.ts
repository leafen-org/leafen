// When something came, as said beside it and read anew while it shows: in a
// thread — just now, by the nearest minute, an hour from three quarters of one
// until one, then today at its time, yesterday or a day of the past week at its time,
// before that its day and time — and, shorter, on the activity's list.
import { useEffect, useState } from "react";

import { startOfDay } from "./Calendar";
import { clockShape } from "./myPrefs";
import type { Words } from "./words";

const DAY = 86_400_000;
const minutesSince = (at: Date, now: Date) => Math.round((now.getTime() - at.getTime()) / 60_000);
const clockOf = (language: string, at: Date) => new Intl.DateTimeFormat(language, clockShape()).format(at);

// The day before now's, or one of the past week by its weekday; "" for any other.
function nearDay(t: Words, language: string, at: Date, now: Date): string {
  const days = Math.round((startOfDay(now).getTime() - startOfDay(at).getTime()) / DAY);
  if (days === 1) return t("yesterday");
  return days > 1 && days < 7 ? new Intl.DateTimeFormat(language, { weekday: "long" }).format(at) : "";
}

/** The words for a time in a thread, from now. */
export function threadTime(t: Words, language: string, at: Date, now: Date): string {
  const minutes = minutesSince(at, now);
  if (minutes < 1) return t("justNow");
  if (now.getTime() - at.getTime() < 60 * 60_000) return new Intl.RelativeTimeFormat(language, { numeric: "always" }).format(minutes < 45 ? -minutes : -1, minutes < 45 ? "minute" : "hour");
  const clock = clockOf(language, at);
  if (at >= startOfDay(now)) return t("todayAtStart", { time: clock });
  const near = nearDay(t, language, at, now);
  if (near) return t("dayAt", { day: near, time: clock });
  const day = new Intl.DateTimeFormat(language, { ...(at.getFullYear() === now.getFullYear() ? {} : { year: "numeric" }), month: "long", day: "numeric" });
  return `${day.format(at)} ${clock}`;
}

/** When an item of the activity came: just now, how many minutes since, its time today, else its day. */
export function itemTime(t: Words, language: string, at: Date, now: Date): string {
  const minutes = minutesSince(at, now);
  if (minutes < 1) return t("justNow");
  if (minutes < 60) return new Intl.NumberFormat(language, { style: "unit", unit: "minute", unitDisplay: "short" }).format(minutes);
  if (at >= startOfDay(now)) return clockOf(language, at);
  return nearDay(t, language, at, now) || new Intl.DateTimeFormat(language, { month: "long", day: "numeric" }).format(at);
}

/** A day in words, beside a when: "12월 12일", "December 12th", its year too when not this one. */
export function longDay(language: string, at: Date): string {
  const year = at.getFullYear() === new Date().getFullYear() ? {} : { year: "numeric" as const };
  const day = new Intl.DateTimeFormat(language, { ...year, month: "long", day: "numeric" }).format(at);
  if (!language.startsWith("en")) return day;
  const n = at.getDate();
  const th = n % 10 === 1 && n !== 11 ? "st" : n % 10 === 2 && n !== 12 ? "nd" : n % 10 === 3 && n !== 13 ? "rd" : "th";
  return day.replace(String(n), `${n}${th}`);
}

/** Now, a minute at a time. */
export function useMinute(): Date {
  const [now, setNow] = useState(() => new Date());
  useEffect(() => {
    const tick = window.setInterval(() => setNow(new Date()), 30_000);
    return () => window.clearInterval(tick);
  }, []);
  return now;
}
