// The date groups a list by time is cut into, in Recent, Shared with me, the
// trash and a search's results: today, yesterday, earlier this week, last week,
// earlier this month, last month, earlier this year, older — and none for an
// item with no such time. The days are the reader's own, where they are, and
// their weeks begin as their language's do.
import type { DriveFile } from "../api";
import { language, t } from "../i18n";

type Week = { firstDay: number };
/** The day a language's weeks begin on, Sunday 0; Sunday where the browser doesn't say. */
function weekBegins(): number {
  const locale = new Intl.Locale(language()) as Intl.Locale & { getWeekInfo?: () => Week; weekInfo?: Week };
  return ((locale.getWeekInfo?.() ?? locale.weekInfo)?.firstDay ?? 7) % 7;
}

/** `none`: what an item with no such time is under. */
export function dateGroup(iso: string | undefined, none = t("group.none"), now = new Date()): string {
  if (!iso) return none;
  const day = new Date(iso).getTime();
  // By the calendar, not by the hour: a day the clocks change on isn't 24 hours long.
  const before = (days: number) => new Date(now.getFullYear(), now.getMonth(), now.getDate() - days).getTime();
  if (day >= before(0)) return t("group.today");
  if (day >= before(1)) return t("group.yesterday");
  const week = (now.getDay() - weekBegins() + 7) % 7;
  if (day >= before(week)) return t("group.thisWeek");
  if (day >= before(week + 7)) return t("group.lastWeek");
  const month = new Date(now.getFullYear(), now.getMonth(), 1).getTime();
  if (day >= month) return t("group.thisMonth");
  if (day >= new Date(now.getFullYear(), now.getMonth() - 1, 1).getTime()) return t("group.lastMonth");
  if (day >= new Date(now.getFullYear(), 0, 1).getTime()) return t("group.thisYear");
  return t("group.older");
}

/** When the person last opened or changed an item: what Recent orders and groups by. */
export function recency(file: DriveFile): string | undefined {
  const times = [file.viewedByMeTime, file.modifiedByMeTime].filter((time): time is string => !!time);
  return times.sort().pop();
}
