// How the panel under the top bar shares its width: the sidebar 24% of it (180
// to 450px) until its edge is dragged; a thread, a profile or another pane
// beside the conversation 40% of what the sidebar leaves, never under 300px,
// until its edge is dragged too (kept in this browser, the conversation keeping
// 400px). Where that would leave the conversation less than 400px the pane
// takes its place whole, a way back to it at the pane's head, so no width has a
// pane past the window's edge or a conversation squeezed to nothing — but the
// keyboard shortcuts pane, which stays beside it, never under 344px (staying).
// A phone's one column is phone.css's. A thread, a profile or a file's pane
// stands under the view's head — a conversation's header and tabs —, which runs
// over the pane's column too (paneBelow.css).
import { createContext, useContext, useLayoutEffect, useSyncExternalStore, type CSSProperties, type RefObject } from "react";

import { sidesOf } from "@leafen/shared-web/readingSides";

import { keep, useKept } from "./kept";
import { useNarrow } from "./phone";

// The rail at the panel's left and the panel's own margins.
const AROUND = 76;
// A pane's share of what the sidebar leaves.
const PANE = { share: 0.4, least: 300 };
const CONVERSATION = 400;
// What a tab's list leaves the view beside it.
const VIEW = 300;

/** How wide the panel is, as the window is made wider or narrower. */
export const usePanelWidth = () =>
  useSyncExternalStore((tell) => {
    window.addEventListener("resize", tell);
    return () => window.removeEventListener("resize", tell);
  }, () => window.innerWidth - AROUND);

export const within = (value: number, least: number, most: number) => Math.min(most, Math.max(least, Math.round(value)));

const SIDEBAR_WIDTH = "sidebar-width";
/** How narrow and wide the home sidebar goes. */
export const SIDEBAR = { share: 0.24, least: 180, most: 450 };

/** The home sidebar's width — its share of the window until its edge is dragged —, and keeping a new one. */
export function useSidebarWidth(): [number, (width: number) => void] {
  const share = usePanelWidth() * SIDEBAR.share;
  const width = Number(useKept(SIDEBAR_WIDTH)) || share;
  return [within(width, SIDEBAR.least, SIDEBAR.most), (next) => keep(SIDEBAR_WIDTH, String(within(next, SIDEBAR.least, SIDEBAR.most)))];
}

const PANE_WIDTH = "pane-width";
/** How narrow a pane beside the conversation goes. */
export const PANE_LEAST = PANE.least;

/** A pane's width once its edge was dragged (0 for its share), and keeping a new one. */
export function usePaneWidth(): [number, (width: number) => void] {
  const kept = Number(useKept(PANE_WIDTH)) || 0;
  return [kept, (next) => keep(PANE_WIDTH, String(Math.max(PANE.least, Math.round(next))))];
}

/** The panel's columns: the sidebar's width, or a tab's list in its place,
 * and whether a pane stands beside the conversation. over says the pane has
 * taken the conversation's place. */
export function usePaneRoom(o: { list?: number; pane: boolean; staying?: number }): { over: boolean; style: CSSProperties } {
  const panel = usePanelWidth();
  const [sidebar] = useSidebarWidth();
  const [kept] = usePaneWidth();
  const phone = useNarrow();
  const list = o.list === undefined ? undefined : Math.min(o.list, Math.max(320, panel - VIEW));
  const left = panel - (list ?? sidebar);
  const over = o.pane && !phone && o.staying === undefined && left < CONVERSATION + PANE.least;
  const least = o.staying ?? PANE.least;
  // The sidebar's is a variable its edge moves as it is dragged (Resizer.tsx).
  const first = list === undefined ? "var(--sidebar-width)" : `${list}px`;
  // Its edge dragged, the pane's width is a variable the edge moves as it goes (Resizer.tsx).
  const share = `calc((100% - ${first}) * ${PANE.share})`;
  const width = `min(calc(100% - ${first} - ${CONVERSATION}px), var(--pane-width, ${share}))`;
  const last = o.pane && !over ? ` max(${least}px, ${width})` : "";
  return {
    over,
    style: {
      "--sidebar-width": `${sidebar}px`, ...(kept ? { "--pane-width": `${kept}px` } : {}),
      gridTemplateColumns: `${first} minmax(0, 1fr)${last}`,
    } as CSSProperties,
  };
}

// Whether the pane beside the conversation (a profile, a group's) stands in its place instead —
// the window too narrow, or the split view's box beside it —: its head goes back to it, as a thread's does, in place of closing.
const PaneOver = createContext(false);
export const PaneOverHere = PaneOver.Provider;
export const usePaneOver = () => useContext(PaneOver);

/** How far down the view its head reaches (its children marked
 * data-view-head: a conversation's header and tabs; or a page's, marked
 * data-view-page, of its own: the directory's, a canvas's, a list's), kept on the panel as
 * --view-head while a pane stands under it, and how much of the view the
 * pane takes as --pane-beside; measured as the head, the pane or the view
 * changes, never guessed, and 0 with no head (a page's). */
export function useViewHead(panel: RefObject<HTMLDivElement | null>, on: boolean) {
  useLayoutEffect(() => {
    const box = panel.current;
    if (!box || !on) return;
    let view: HTMLElement | null = null;
    // Of its own, of a page in it, or of the canvas or list that page is.
    const page = ":scope > [data-view-page]";
    const heads = () => (view ? [...view.querySelectorAll<HTMLElement>(`:scope > [data-view-head], ${page} > [data-view-head], ${page} > [data-view-page] > [data-view-head]`)] : []);
    const measure = () => {
      const last = heads().at(-1);
      const reach = last && view ? last.getBoundingClientRect().bottom - view.getBoundingClientRect().top : 0;
      box.style.setProperty("--view-head", `${Math.max(0, reach)}px`);
      const pane = box.querySelector(":scope > .m-thread");
      box.style.setProperty("--pane-beside", `${pane && view ? Math.max(0, sidesOf(view.getBoundingClientRect()).end - sidesOf(pane.getBoundingClientRect()).start) : 0}px`);
    };
    const sized = new ResizeObserver(measure);
    const inside = new MutationObserver(() => watch());
    // The view comes anew (a page in its place and back) and its head with what it shows.
    const watch = () => {
      sized.disconnect();
      inside.disconnect();
      view = box.querySelector<HTMLElement>(":scope > .m-view");
      const pane = box.querySelector(":scope > .m-thread");
      if (pane) sized.observe(pane);
      if (view) {
        sized.observe(view);
        heads().forEach((one) => sized.observe(one));
        for (const one of [view, ...view.querySelectorAll(page)]) inside.observe(one, { childList: true });
      }
      measure();
    };
    const around = new MutationObserver(watch);
    around.observe(box, { childList: true });
    watch();
    return () => {
      around.disconnect();
      inside.disconnect();
      sized.disconnect();
      box.style.removeProperty("--view-head");
      box.style.removeProperty("--pane-beside");
    };
  }, [on]);
}
