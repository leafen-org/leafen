// How the office's lists say a file's times, and the periods they group a
// list sorted by time under, as the original does.
import type { MessageKey } from "./i18n";

export function shownTime(iso: string | undefined, language: string): string {
  if (!iso) return "—";
  const at = new Date(iso);
  return new Date().toDateString() === at.toDateString()
    ? at.toLocaleTimeString(language, { hour: "numeric", minute: "2-digit" })
    : at.toLocaleDateString(language, { year: "numeric", month: "short", day: "numeric" });
}

/** The period a time falls in. */
export function periodOf(iso: string | undefined): MessageKey {
  if (!iso) return "home.period.earlier";
  const at = new Date(iso);
  const now = new Date();
  if (at.toDateString() === now.toDateString()) return "home.period.today";
  if (at.toDateString() === new Date(now.getFullYear(), now.getMonth(), now.getDate() - 1).toDateString()) return "versions.yesterday";
  const days = (now.getTime() - at.getTime()) / 86_400_000;
  if (days < 7) return "home.period.week";
  if (days < 30) return "home.period.month";
  return "home.period.earlier";
}
