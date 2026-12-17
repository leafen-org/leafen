// The rail's tabs, and those the reader shows in their order (환경설정 › 탐색).
export type RailTab = "home" | "todos" | "dms" | "activity" | "files" | "tools";
export const RAIL_TABS: RailTab[] = ["home", "dms", "activity", "files", "todos", "tools"];

/** The rail's tabs shown, in the reader's order ("" every one as it comes). */
export const railOrder = (kept: string): RailTab[] => {
  const picked = kept.split(",").filter((one): one is RailTab => (RAIL_TABS as string[]).includes(one));
  return picked.length ? picked : RAIL_TABS;
};
