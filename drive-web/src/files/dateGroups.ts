// The date groups a list by time is cut into, as the original's Recent,
// Shared with me and Trash: today, yesterday, earlier this week, last week,
// earlier this month, last month, earlier this year, older — and none for an
// item with no such time.
import type { DriveFile } from "../api";
import { t } from "../i18n";

const DAY = 86400000;

/** `none`: what an item with no such time is under. */
export function dateGroup(iso: string | undefined, none = t("group.none"), now = new Date()): string {
  if (!iso) return none;
  const then = new Date(iso);
  const start = (date: Date) => new Date(date.getFullYear(), date.getMonth(), date.getDate()).getTime();
  const today = start(now);
  const day = start(then);
  if (day >= today) return t("group.today");
  if (day >= today - DAY) return t("group.yesterday");
  // Weeks start on Sunday, as the calendars of the drive's dates do.
  const week = today - now.getDay() * DAY;
  if (day >= week) return t("group.thisWeek");
  if (day >= week - 7 * DAY) return t("group.lastWeek");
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
