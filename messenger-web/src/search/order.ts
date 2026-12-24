// The order a search's results come in: the one the reader chose to start in
// (환경설정 › 고급) or used last, one of modifiers alone, with nothing to rank
// by, the newest first; and what else they chose of every search.
import { useState } from "react";

import { setMyPref, useMyPref } from "../myPrefs";
import { wordsOf } from "./query";

export type Sort = "score" | "newest" | "oldest";
export const ORDERS = [["score", "mostRelevant"], ["newest", "newestFirst"], ["oldest", "oldestFirst"]] as const;

/** The order of a line's results, another picked, what was picked forgotten, and the arguments search takes for it. */
export function useSearchOrder(line: string) {
  const noBots = useMyPref("search_no_bots") === "true";
  const mine = useMyPref("search_mine") === "true";
  const starts = useMyPref("search_sort"), last = useMyPref("search_sort_last");
  const first = starts === "last" ? last : starts;
  // What was picked since, until the results close.
  const [picked, setPicked] = useState<Sort | null>(null);
  const sort: Sort = picked ?? (first === "newest" || first === "oldest" ? first : line && !wordsOf(line) ? "newest" : "score");
  return {
    sort,
    setSort: (next: Sort) => {
      setPicked(next);
      if (starts === "last") void setMyPref("search_sort_last", next);
    },
    forget: () => setPicked(null),
    // Which are left out.
    kept: { ...(noBots ? { exclude_bots: "true" } : {}), ...(mine ? { only_my_channels: "true" } : {}) } as Record<string, string>,
    // The order as the methods take it.
    ordered: (sort === "score" ? {} : { sort: "timestamp", sort_dir: sort === "oldest" ? "asc" : "desc" }) as Record<string, string>,
  };
}
