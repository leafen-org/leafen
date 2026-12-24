// How many of the security advisor's cards want a look, for the rail's gear
// (a dot) and its window's row (a count): read once the screen has settled,
// again as the window opens and as a card is put away.
import { useEffect, useState } from "react";

import { callMethod } from "./api";
import { useLive } from "./liveBus";

/** The count, 0 until it is known; again() reads it anew. */
export function useAdviceCount(): { count: number; again: () => void } {
  const [count, setCount] = useState(0);
  const again = () =>
    void callMethod("admin.advisor.list").then((answer) => {
      // quiet: a mark on the gear; the advisor itself says why it can't be read.
      if (answer.ok) setCount(Number(answer.attention) || 0);
    });
  useEffect(() => {
    const later = window.setTimeout(again, 5_000);
    return () => window.clearTimeout(later);
  }, []);
  useLive((event) => event.type === "advice_changed" && again());
  return { count, again };
}
