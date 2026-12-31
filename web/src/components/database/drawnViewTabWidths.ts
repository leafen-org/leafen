import { useRef, useState } from "react";
import { reckonedViewTabWidth, VIEW_TAB_ROOM, visibleDatabaseViewTabs, type DatabaseViewTab, type DatabaseViewTabShows, type ViewTabLine } from "./databaseViewModel";

const MORE = "\u0000more";

/**
 * The line `tabs` stands in with its `tools` after it, as its tabs fold by it (ViewTabLine): the
 * tabs' own room, and with it what of their share the tools leave empty before their first button.
 */
export function viewTabLine(tabs: HTMLElement, tools: HTMLElement | null | undefined, room: number): ViewTabLine {
  const grows = (element: HTMLElement) => parseFloat(getComputedStyle(element).flexGrow) || 0;
  const taken = tools ? grows(tools) : 0, kept = grows(tabs);
  const first = tools && taken > 0 && kept > 0
    ? [...tools.children].map((child) => child.getBoundingClientRect()).find(({ width }) => width > 0) : undefined;
  if (!tools || !first) return { cap: room, share: 0 };
  const box = tools.getBoundingClientRect();
  const empty = getComputedStyle(tools).direction === "rtl" ? box.right - first.right : first.left - box.left;
  return { cap: room + Math.max(0, empty), share: taken / (taken + kept) };
}

/** Whether two lines are one to half a pixel. */
export const sameViewTabLine = (one: ViewTabLine, other: ViewTabLine) => one.share === other.share && Math.abs(one.cap - other.cap) <= 0.5;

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
    tabs<View extends DatabaseViewTab>(views: readonly View[], activeId: string, room: ViewTabLine | number, nameOf: (view: View) => string, allShown: boolean, aloneFolds = false) {
      const digits = (count: number) => String(count).length;
      // As wide as it drew with as many digits, else as it last drew at all.
      const folded = (count: number) => Math.max(VIEW_TAB_ROOM.folded, widths.current.get(MORE + digits(count)) ?? widths.current.get(MORE) ?? 0);
      return visibleDatabaseViewTabs(views, activeId, room, { ...VIEW_TAB_ROOM, folded },
        showsNow.current, (view) => width(view.id, nameOf(view)), allShown, aloneFolds);
    },
    /**
     * Notes the tabs as drawn — each by its view's id and the name it shows — and "N개 더 보기"
     * (its `data-folded-tabs` how many) with the gap before it, drawing the row again where one stood wider than it was counted.
     */
    note(drawn: Iterable<readonly [string, Element]>, more: HTMLElement | null | undefined, gap: number) {
      let grew = false;
      const keep = (name: string, value: number) => {
        if (value > (widths.current.get(name) ?? 0) + 0.5) { widths.current.set(name, value); grew = true; }
      };
      for (const [id, tab] of drawn) if (tab.isConnected) keep(key(id, tab.textContent ?? ""), tab.getBoundingClientRect().width);
      if (more?.isConnected) {
        const width = more.getBoundingClientRect().width + gap;
        keep(MORE + (more.dataset.foldedTabs ?? "").length, width);
        widths.current.set(MORE, width);
      }
      if (grew) redraw((count) => count + 1);
    },
  };
}
