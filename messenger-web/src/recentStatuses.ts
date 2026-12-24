// The statuses one set lately, as the status window offers them again under
// "Recent", newest first: kept with one's preferences (recent_statuses), so
// every device of theirs offers the same. The window shows the first five;
// one taken off there lets the next come back. A workspace's suggestion is
// offered below them already, and isn't kept again.
import { prefNow, setMyPref, useMyPref } from "./myPrefs";

export type Lasts = "never" | "half" | "hour" | "four" | "today" | "week" | "custom";
export type RecentStatus = { emoji: string; text: string; lasts: Exclude<Lasts, "custom"> };

const NAME = "recent_statuses";
const SHOWN = 5;
const KEPT = 10;

function read(value: string): RecentStatus[] {
  try {
    const list: unknown = JSON.parse(value || "[]");
    return Array.isArray(list) ? (list as RecentStatus[]).filter((one) => one && typeof one.text === "string" && typeof one.emoji === "string") : [];
  } catch {
    return [];
  }
}

const same = (a: RecentStatus, b: RecentStatus) => a.emoji === b.emoji && a.text === b.text;

/** Those the window shows. */
export function useRecentStatuses(): RecentStatus[] {
  return read(useMyPref(NAME)).slice(0, SHOWN);
}

/** One just set, put first. */
export function keepRecentStatus(one: RecentStatus) {
  const list = read(prefNow(NAME));
  void setMyPref(NAME, JSON.stringify([one, ...list.filter((other) => !same(other, one))].slice(0, KEPT)));
}

/** One taken off the list. */
export function dropRecentStatus(one: RecentStatus) {
  void setMyPref(NAME, JSON.stringify(read(prefNow(NAME)).filter((other) => !same(other, one))));
}
