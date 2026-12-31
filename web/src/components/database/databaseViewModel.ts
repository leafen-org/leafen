import { peekModeOf } from "@/lib/pagePeek";
import { textWidth } from "@/lib/textWidth";
export type DatabaseViewTab = { id: string; name: string; type: string };

export type DatabaseViewRowMode = "side" | "center" | "full";

/** What a tab shows: its icon and name, the name alone or the icon alone. */
export type DatabaseViewTabShows = "both" | "text" | "icon";

// A tab's width as drawn: icon and padding, then its name at 14px, where a
// Hangul or other wide letter takes about twice a Latin one; without the
// icon 24 less, and the icon alone 45.
function estimatedWidth(view: DatabaseViewTab, shows: DatabaseViewTabShows = "both") {
  if (shows === "icon") return 45;
  const letters = Array.from(view.name || view.type);
  const text = letters.reduce((sum, letter) => sum + (/[\u1100-\u11ff\u2e80-\ua4cf\uac00-\ud7af\uf900-\ufaff\uff00-\uffef]/u.test(letter) ? 14 : 7.5), 0);
  return (shows === "text" ? 24 : 48) + Math.min(140, Math.ceil(text));
}

const TAB_GAP = 1;
const ADD_VIEW = 28;

/**
 * The room the views' row keeps past its tabs: 80 while every tab shows, 90
 * before they all show again once some are folded, and 85 for "N개 더 보기"
 * until it is drawn, then its own width by how many it counts (useDrawnViewTabWidths).
 */
export type ViewTabRoom = { all: number; again: number; folded: number | ((count: number) => number) };
export const VIEW_TAB_ROOM = { all: 80, again: 90, folded: 85 };

/**
 * A tab as reckoned when the tabs fold: its name at 14px/500 in
 * the browser's own sans-serif, not in the type it draws the name in, and 51
 * more, the 1px to the next with them; 45 as an icon alone; 220 at most.
 * A database's tabs and a version's tabs of it fold by it alike
 * (visibleDatabaseViewTabs).
 */
export function reckonedViewTabWidth(name: string, shows: DatabaseViewTabShows) {
  if (shows === "icon") return 45;
  const text = textWidth(name, "500 14px", "sans-serif");
  return text === null ? undefined : Math.min(220, (shows === "text" ? 25 : 51) + text);
}

/**
 * An inline database with one view keeps that view's tools in its title row,
 * without a row of tabs; a second view, a hidden title or the database's own
 * page brings the tabs back.
 */
export function viewToolsInTitleRow({ placement, viewCount, titleShown }: {
  placement: string; viewCount: number; titleShown: boolean;
}) {
  return titleShown && placement === "inline" && viewCount === 1;
}

/**
 * The room a tab line has: `cap` up to where its tools' buttons stand, of which the tools take `share` of what the tabs
 * leave free (a views' row gives its tabs ten parts of it and its tools one, DatabaseHeadToolsZone.module.css). Told
 * apart so, a line's tabs are the same whatever it drew before: by the room its tabs had as drawn, four tabs that fit
 * stayed three once a window beside the page had folded them, their fewer tabs leaving the tools more.
 */
export type ViewTabLine = { cap: number; share: number };

/** The tabs' room in the line with `content` drawn in it. */
const lineRoom = (line: ViewTabLine | number, content: number) =>
  typeof line === "number" ? line : line.cap - Math.max(0, line.cap - content) * line.share;

/**
 * Which tabs a tab line shows: every tab when they fit with the room kept
 * past them (`room.all` while they all show, `room.again` once some are
 * folded); else the first that fit with the current one before
 * `room.folded`, and "N more" there; and where not two of them fit, or the
 * one there is doesn't with the room past it, none — the current view alone
 * shows as a picker of them all.
 */
export function visibleDatabaseViewTabs<View extends DatabaseViewTab>(
  views: readonly View[],
  activeId: string,
  line: ViewTabLine | number,
  /** The rooms kept past the tabs; a number, 80 kept every way and that much more for "N more". */
  reserve: ViewTabRoom | number = 0,
  shows: DatabaseViewTabShows = "both",
  /** A tab's width as reckoned, where it can be. */
  widthOf?: (view: View) => number | undefined,
  /** Whether the line showed every tab when last drawn. */
  allShown = true,
  /** Whether one view alone folds into the picker too, whose list has "새 보기" its narrow line has no room for. */
  aloneFolds = false,
) {
  if (views.length === 0) return { visible: [], overflow: [], collapsed: false };
  // A tab that stands alone where none is added — a page layout's, a past
  // version's, a reader's one view — is that tab however narrow.
  if (views.length === 1 && !aloneFolds) return { visible: [views[0].id], overflow: [], collapsed: false };
  const room = typeof reserve === "number" ? { all: 80, again: 80, folded: 80 + reserve } : reserve;
  const estimatedTabWidth = (view: View) => (widthOf?.(view) ?? estimatedWidth(view, shows)) + TAB_GAP;
  // The first `count` of them, `width` wide, before "N more" of the others.
  const fitsFolded = (width: number, count: number) => {
    const more = typeof room.folded === "number" ? room.folded : room.folded(views.length - count);
    return width <= Math.max(0, lineRoom(line, width + more) - more);
  };
  const total = views.reduce((sum, view) => sum + estimatedTabWidth(view), 0);
  // After them all stands the round "+", seen or not.
  if (total <= lineRoom(line, total + ADD_VIEW) - (allShown ? room.all : room.again)) return { visible: views.map(({ id }) => id), overflow: [], collapsed: false };

  const active = views.find(({ id }) => id === activeId) ?? views[0];
  const collapsed = { visible: [], overflow: views.map(({ id }) => id), collapsed: true };
  if (!fitsFolded(estimatedTabWidth(active), 1)) return collapsed;
  const admitted: View[] = [active];
  let consumed = estimatedTabWidth(active);
  // The others in their order up to the first that doesn't fit, a shorter one
  // after it folded too: a widened chosen tab keeps "Default view" beside it,
  // not a later "줄"; and one at least under "N more" — all fitting by
  // `room.folded` but not by `room.again`, the last kept under it.
  for (const view of views) {
    if (admitted.length === views.length - 1) break;
    if (view.id === active.id) continue;
    const next = estimatedTabWidth(view);
    if (!fitsFolded(consumed + next, admitted.length + 1)) break;
    admitted.push(view);
    consumed += next;
  }
  if (admitted.length < 2) return collapsed;
  const visible = new Set(admitted.map(({ id }) => id));
  return {
    visible: views.filter(({ id }) => visible.has(id)).map(({ id }) => id),
    overflow: views.filter(({ id }) => !visible.has(id)).map(({ id }) => id),
    collapsed: false,
  };
}

/**
 * A row opened from inside another opened row keeps the rows above it in the
 * address (`pp`, outermost first), as a preview goes back to the row
 * it was opened from: each as its id, how it was open and the view that
 * opened it.
 */
export type DatabaseViewOpenRow = { rowId: string; rowMode: DatabaseViewRowMode; viewId: string };

const ROW_MODE_PARAM: Record<DatabaseViewRowMode, string> = { side: "s", center: "c", full: "f" };

const rowModeOf: (param: string | null) => DatabaseViewRowMode = peekModeOf;

function openRowsOf(param: string | null): DatabaseViewOpenRow[] {
  return (param ?? "").split(",").flatMap((entry) => {
    const [rowId, mode, viewId] = entry.split("~");
    return rowId ? [{ rowId, rowMode: rowModeOf(mode ?? null), viewId: viewId ?? "" }] : [];
  });
}

export function databaseViewUrlState(url: URL) {
  return {
    rowId: url.searchParams.get("p"),
    rowMode: rowModeOf(url.searchParams.get("pm")),
    viewId: url.searchParams.get("v"),
    openAbove: openRowsOf(url.searchParams.get("pp")),
  };
}

export function databaseViewUrlWithSelection(
  current: URL,
  selection: {
    rowId?: string | null;
    rowMode?: DatabaseViewRowMode | null;
    viewId?: string | null;
    /** The opened rows above the selected one; [] or a closed row clears them. */
    openAbove?: readonly DatabaseViewOpenRow[];
  },
) {
  const next = new URL(current.toString());
  if (selection.viewId) next.searchParams.set("v", selection.viewId);
  else if (selection.viewId === null) next.searchParams.delete("v");
  if (selection.rowId) {
    next.searchParams.set("p", selection.rowId);
    next.searchParams.set("pm", ROW_MODE_PARAM[selection.rowMode ?? "side"]);
  } else if (selection.rowId === null) {
    next.searchParams.delete("p");
    next.searchParams.delete("pm");
    next.searchParams.delete("pp");
  }
  if (selection.openAbove && selection.openAbove.length > 0) {
    next.searchParams.set("pp", selection.openAbove
      .map(({ rowId, rowMode, viewId }) => [rowId, ROW_MODE_PARAM[rowMode], viewId].join("~")).join(","));
  } else if (selection.openAbove) {
    next.searchParams.delete("pp");
  }
  return next;
}
