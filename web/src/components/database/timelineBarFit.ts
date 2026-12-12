import { textWidth } from "@/lib/textWidth";

/**
 * Whether a timeline bar is too short for its title and values, which then
 * start in it and run on past its end (.timelineBar[data-narrow]), the one
 * judgement every drawing of a bar makes: the live timeline's (TimelineBar)
 * and a version's preview of it (PageHistoryDatabaseTimeline). A bar whose
 * title and values fit shows them inside, 6px in, as a one-day bar
 * shows "A"; one too short for them starts them there and runs them on past
 * its end. A bar with its sub-items' toggle starts with it and runs its
 * title on past its end by its own rule, so it is never narrow. `title` is
 * empty where the bar shows its values alone, `values` the width its values
 * took as last drawn, with their gaps, and `width` the bar's days' width.
 */
export function timelineBarNarrow(bar: { title: string; icon: boolean; values: number; width: number; toggle?: boolean }): boolean {
  if (bar.toggle) return false;
  const title = textWidth(bar.title, "500 14px");
  if (title === null) return bar.width < 76 + bar.values;
  return title + (bar.icon ? 22 : 0) + bar.values + 12 > bar.width - 3;
}
