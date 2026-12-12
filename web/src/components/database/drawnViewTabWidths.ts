import { useRef, useState } from "react";
import { reckonedViewTabWidth, VIEW_TAB_ROOM, visibleDatabaseViewTabs, type DatabaseViewTab, type DatabaseViewTabShows } from "./databaseViewModel";

const MORE = "\u0000more";

/**
 * A row of tabs folding as drawn: a tab is reckoned by its name in the
 * browser's sans-serif (reckonedViewTabWidth), but the app's type draws it
 * wider, and "N개 더 보기" wider than the room kept for it, so a row folded by
 * the reckoning alone ran under its tools and cut "N개 더 보기". Once drawn, a
 * tab counts as wide as it stood, and "N개 더 보기" as its own width with the
 * gap before it; a row that drew wider than it reckoned draws again with one
 * tab more folded. A tab not drawn yet counts as reckoned. A views' row, a
 * page layout's and a version's tabs fold by it alike.
 */
export function useDrawnViewTabWidths(shows: DatabaseViewTabShows) {
  const widths = useRef(new Map<string, number>());
  const [, redraw] = useState(0);
  const showsNow = useRef(shows);
  showsNow.current = shows;
  const key = (id: string, name: string) => `${showsNow.current}|${id}|${name.trim()}`;
  const width = (id: string, name: string) => {
    const reckoned = reckonedViewTabWidth(name, showsNow.current), drawn = widths.current.get(key(id, name));
    return drawn === undefined ? reckoned : Math.max(reckoned ?? 0, drawn);
  };
  return {
    /** A tab's width as the row folds by it. */
    width,
    /** The tabs the row shows (visibleDatabaseViewTabs), each as wide as `nameOf` draws it, "N개 더 보기" kept its own room. */
    tabs<View extends DatabaseViewTab>(views: readonly View[], activeId: string, room: number, nameOf: (view: View) => string, allShown: boolean) {
      const more = widths.current.get(MORE) ?? 0;
      return visibleDatabaseViewTabs(views, activeId, room, more > VIEW_TAB_ROOM.folded ? { ...VIEW_TAB_ROOM, folded: more } : VIEW_TAB_ROOM,
        showsNow.current, (view) => width(view.id, nameOf(view)), allShown);
    },
    /**
     * Notes the tabs as drawn — each by its view's id and the name it shows — and "N개 더 보기"
     * with the gap before it, drawing the row again where one stood wider than it was counted.
     */
    note(drawn: Iterable<readonly [string, Element]>, more: Element | null | undefined, gap: number) {
      let grew = false;
      const keep = (name: string, value: number) => {
        if (value > (widths.current.get(name) ?? 0) + 0.5) { widths.current.set(name, value); grew = true; }
      };
      for (const [id, tab] of drawn) if (tab.isConnected) keep(key(id, tab.textContent ?? ""), tab.getBoundingClientRect().width);
      if (more?.isConnected) keep(MORE, more.getBoundingClientRect().width + gap);
      if (grew) redraw((count) => count + 1);
    },
  };
}
