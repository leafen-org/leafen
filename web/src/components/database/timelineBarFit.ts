import { textWidth } from "@/lib/textWidth";

/** The most of a name shown past its bar's end, "…" after it; a bar with more room than that shows what it holds of it. */
export const TIMELINE_NAME_MOST = 400;
/** A sub-items' toggle, before its bar's name. */
const TOGGLE = 24;

/**
 * Whether a timeline bar is too short for its title and values, which then
 * start in it and run on past its end (.timelineBar[data-narrow]), the one
 * judgement every drawing of a bar makes: the live timeline's (TimelineBar)
 * and a version's preview of it (PageHistoryDatabaseTimeline). A bar whose
 * title and values fit shows them inside, 6px in, as a one-day bar
 * shows "A"; one too short for them starts them there and runs them on past
 * its end, the name to 400px of it (TIMELINE_NAME_MOST): a bar holding that
 * much holds the name, cut where the bar ends. A bar with its sub-items'
 * toggle starts with it and runs its title on past its end by its own rule,
 * so it is never narrow. `title` is empty where the bar shows its values
 * alone, `values` the width its values took as last drawn, with their gaps,
 * and `width` the bar's days' width.
 */
export function timelineBarNarrow(bar: { title: string; icon: boolean; values: number; width: number; toggle?: boolean }): boolean {
  if (bar.toggle) return false;
  const title = textWidth(bar.title, "500 14px");
  if (title === null) return bar.width < 76 + bar.values;
  return Math.min(title, TIMELINE_NAME_MOST) + (bar.icon ? 22 : 0) + bar.values + 12 > bar.width - 3;
}

/** How much of its name a bar with a sub-items' toggle shows, where that is more than TIMELINE_NAME_MOST: its days' width beside the toggle. */
export function timelineToggleNameRoom(bar: { icon: boolean; values: number; width: number }): number | undefined {
  const room = bar.width - 3 - TOGGLE - 6 - (bar.icon ? 22 : 0) - bar.values;
  return room > TIMELINE_NAME_MOST ? Math.floor(room) : undefined;
}
