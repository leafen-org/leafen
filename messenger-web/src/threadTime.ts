// When a message in a thread was sent, as Slack's thread says it: just now,
// minutes ago within the hour, today at its time, and before today its day
// and time — read anew every minute while the thread is open.
import { useEffect, useState } from "react";

import { startOfDay } from "./Calendar";
import { clockShape } from "./myPrefs";
import type { Words } from "./words";

/** The words for a time in a thread, from now. */
export function threadTime(t: Words, language: string, at: Date, now: Date): string {
  const minutes = Math.floor((now.getTime() - at.getTime()) / 60_000);
  if (minutes < 1) return t("justNow");
  if (minutes < 60) return t("minutesAgo", { count: minutes });
  const clock = new Intl.DateTimeFormat(language, clockShape()).format(at);
  if (at >= startOfDay(now)) return t("todayAt", { time: clock });
  const day = new Intl.DateTimeFormat(language, { ...(at.getFullYear() === now.getFullYear() ? {} : { year: "numeric" }), month: "long", day: "numeric" });
  return `${day.format(at)} ${clock}`;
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
