import { useLayoutEffect, useRef, useState, type RefObject } from "react";
import { readsRightToLeft } from "@/lib/readingDirection";
import { holdPageScroll } from "@/lib/pageScrollHold";
import { handDownAgain } from "./handDownAgain";

// The panels hanging now; the last to close takes the gap away.
let hanging = 0;
// The page they hang on, held still with its scrollbar's room while they do.
let held: HTMLElement | null = null;
const DRAWN_ROW_LOOKS = 120;
// What each hanging panel hangs under.
const docks = new WeakMap<HTMLElement, RefObject<HTMLElement | null>>();

/** What a hanging panel hangs under, for a window that stands in its place
 * to hang there itself, its column and top following the same row. */
export function panelDock(panel: HTMLElement) {
  return docks.get(panel);
}

/**
 * While a panel hangs, the page under it stands still and keeps its
 * scrollbar's room whether it scrolls or not. Where scrollbars overlay the
 * page, it takes no room. The panel hangs outside the page and adds nothing
 * to it.
 *
 * The view settings (their every screen) and a new relation's target panel
 * keep that room on a page that shows its scrollbar, every time, so nothing
 * under them moves. On a page too short to scroll a view that runs wider
 * than the page — its table or board rolling sideways — keeps it only the
 * first time one of them hangs after the app loads: every later one holds
 * the page still all the same with no room. A view as narrow as
 * the page keeps it every time. The automations' list takes no room on a page
 * too short to scroll, the toolbar and the table staying where they are. The
 * room is settled as the page is held: rolling the table while a panel hangs
 * leaves it as it was. The other panels keep the room every time (the start
 * panel).
 */
export type DockedRoom = "always" | "once" | "scrolling";
// Whether one of the panels keeping the room once has hung since the app loaded.
let roomGiven = false;
// The docked panels' one hold on their page (pageScrollHold.ts).
const DOCKED = {};
function holdPage(page: HTMLElement | null, keeps: DockedRoom = "always", scrolls = false, wide = false) {
  if (page === held) return false;
  held?.style.removeProperty("--dock-gap");
  held = page;
  const room = Boolean(page) && (scrolls || keeps === "always" || keeps === "once" && (!roomGiven || !wide));
  if (page && keeps === "once") roomGiven = true;
  holdPageScroll(DOCKED, page, room);
  return true;
}

/**
 * Where a database's own page hangs its settings panel: under the database's
 * toolbar row, following the row up to the top bar should the page move
 * under it (the reader's scrolling held, holdPage). Null while there's no
 * row to hang under. It starts right where the row ends, a part of a pixel
 * and all: under a full-page database whose 32px title stands a 38.4 line
 * high the row ends at 166.39 and its panel starts there, every row and
 * menu in it with it, where a panel set at the whole pixel stood 0.39
 * higher.
 *
 * Across, the panel's 290px column ends 96px before the end of the page's
 * frame, inside its scrollbar, whatever row it hangs under, its white ground
 * running on to the window's edge. That gap is `--dock-gap`, written on the
 * panel and the page it hangs on, which read it, and not inherited
 * (dockedPanelColumn.module.css): written on the page's root, every element
 * of the page worked out its styles again as a panel opened (3,828 for a
 * database of 60 rows, 46 ms in the press that opened its view settings, NAS
 * condition, CPU ×2).
 *
 * Its first place is read as the panel is first drawn, before the draw
 * changes anything, so the press that opens it lays nothing out ahead of its
 * frame: what it reads, the toolbar's row and the page, is laid out already.
 * It is read again at the next frame, with the page held.
 */
const FRAME_END = 96;
// The column with its line (dockedPanelColumn.module.css), and how far it
// keeps from the window's edges where the frame's end leaves it no room: a
// window narrowed toward a phone's width hangs it 8px from its end, as the
// toolbar's row did before the frame was followed, never off the screen.
const COLUMN = 291, EDGE = 8;

// `scrolls`: the page is taller than its frame, its scrollbar shown, as it was read before being held;
// `wide`: the view's table or board runs wider than its frame, rolling sideways.
type DockPlace = { top: number | null; gap: number; page: HTMLElement | null; scrolls: boolean; wide: boolean };

function dockPlace(dock: HTMLElement | null): DockPlace {
  const row = dock?.closest<HTMLElement>("[data-database-chrome]") ?? dock;
  const box = row?.isConnected ? row.getBoundingClientRect() : null;
  // The panel hangs at the window's reading-direction end (inset-inline-end):
  // its left where the screen reads from the right.
  const page = row?.isConnected ? row.closest<HTMLElement>("[data-page-scroll]") : null;
  const inside = page?.getBoundingClientRect();
  const left = page && inside ? inside.left + page.clientLeft : null;
  const start = left === null ? box?.left ?? 0 : left + FRAME_END;
  const end = left === null ? box?.right ?? 0 : left + page!.clientWidth - FRAME_END;
  const rtl = readsRightToLeft();
  const room = rtl ? window.innerWidth - start - COLUMN : end - COLUMN;
  const gap = !box ? 0 : room < EDGE ? EDGE : rtl ? start : window.innerWidth - end;
  const across = row?.closest("[data-database-view]")?.querySelector<HTMLElement>("[data-table-scroll], [data-board-scroll]");
  return { top: box ? box.bottom : null, gap: Math.max(0, Math.round(gap)), page,
    scrolls: Boolean(page && page.scrollHeight > page.clientHeight), wide: Boolean(across && across.scrollWidth > across.clientWidth) };
}

export function useDockedPanelTop(dockRef: RefObject<HTMLElement | null> | undefined, enabled: boolean,
  panelRef?: RefObject<HTMLElement | null>, keeps: DockedRoom = "always") {
  // Read in its first draw alone; null once its effect has taken it.
  const drawn = useRef<DockPlace | null | undefined>(undefined);
  if (drawn.current === undefined) drawn.current = enabled && dockRef?.current ? dockPlace(dockRef.current) : null;
  const [top, setTop] = useState<number | null>(() => drawn.current?.top ?? null);
  useLayoutEffect(() => {
    if (!enabled || !dockRef) return;
    let frame = 0, looks = 0;
    hanging += 1;
    const panel = panelRef?.current ?? null;
    if (panel) docks.set(panel, dockRef);
    let gap: number | null = null, watched: HTMLElement | null = null;
    // The page's frame changing width moves the column with its end — the frame
    // a side peek had narrowed widening as the page made there opens whole.
    const resized = typeof ResizeObserver === "function" ? new ResizeObserver(() => schedule()) : null;
    // Its place across is read from the page held, with its scrollbar's room:
    // a page it was read from before it was held — the row drawn a moment
    // after the panel opened, or the first draw's — is read again at the next
    // frame.
    const write = (place: DockPlace) => {
      setTop(place.top);
      if (holdPage(place.page, keeps, place.scrolls, place.wide) && place.page) schedule();
      if (place.page !== watched) {
        if (watched) resized?.unobserve(watched);
        watched = place.page;
        if (watched) resized?.observe(watched);
      }
      for (const element of [place.page, panel]) element?.style.setProperty("--dock-gap", `${place.gap}px`);
      // Its ground beside it (dockedPanelColumn ::after) takes the gap with `inherit`.
      if (place.gap !== gap) handDownAgain(panel);
      gap = place.gap;
    };
    const measure = () => {
      frame = 0;
      const place = dockPlace(dockRef.current);
      write(place);
      // A row the page is still putting in place (a block the editor draws a
      // moment after the panel opens) is looked for again, a frame at a time, for about two seconds.
      if (place.top === null && looks++ < DRAWN_ROW_LOOKS) frame = window.requestAnimationFrame(measure);
    };
    const schedule = () => { if (!frame) frame = window.requestAnimationFrame(measure); };
    const first = drawn.current;
    drawn.current = null;
    if (first?.top != null) { write(first); schedule(); } else measure();
    window.addEventListener("scroll", schedule, { capture: true, passive: true });
    window.addEventListener("resize", schedule);
    return () => {
      if (frame) window.cancelAnimationFrame(frame);
      window.removeEventListener("scroll", schedule, { capture: true });
      window.removeEventListener("resize", schedule);
      resized?.disconnect();
      panel?.style.removeProperty("--dock-gap");
      if (panel) docks.delete(panel);
      hanging -= 1;
      if (hanging === 0) holdPage(null);
    };
  }, [dockRef, enabled, panelRef, keeps]);
  return enabled ? top : null;
}
