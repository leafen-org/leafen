// The rail's tabs, and those the reader shows in their order (환경설정 › 탐색).
import { setMyPref } from "./myPrefs";

export type RailTab = "home" | "todos" | "dms" | "activity" | "files" | "tools";
export const RAIL_TABS: RailTab[] = ["home", "dms", "activity", "files", "todos", "tools"];
/** What each is called. */
export const TAB_WORDS = { home: "home", dms: "dms", activity: "activity", files: "files", todos: "todos", tools: "agentsAndTools" } as const;
/** Those always shown, as Slack's. */
export const FIXED_TABS: RailTab[] = ["home", "activity"];

/** The rail's tabs shown, in the reader's order ("" every one as it comes). */
export const railOrder = (kept: string): RailTab[] => {
  const picked = kept.split(",").filter((one): one is RailTab => (RAIL_TABS as string[]).includes(one));
  return picked.length ? picked : RAIL_TABS;
};

/** Keeps the tabs shown, in their order. */
export const keepTabs = (next: RailTab[]) => void setMyPref("nav_tabs", next.join(",") === RAIL_TABS.join(",") ? "" : next.join(","));
/** Keeps whether they show as icons alone. */
export const keepIconsOnly = (on: boolean) => void setMyPref("nav_icons_only", on ? "true" : "");
