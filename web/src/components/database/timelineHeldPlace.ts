import { useMemo, useRef, useState } from "react";
import { inlineScrolled, inlineSign, readsRightToLeft } from "@/lib/readingDirection";

// Scrolls a timeline so this far along it stands at its start, within its days; how far that is.
export function scrollInlineTo(scroller: HTMLElement, distance: number) {
  const within = Math.min(Math.max(0, distance), Math.max(0, scroller.scrollWidth - scroller.clientWidth));
  scroller.scrollLeft = inlineSign(scroller) * within;
  return within;
}

type OpenedCenter = { offset: number; showTable: boolean };
// Where its box stood, how wide, the distance along its days at its middle, and whether its table was open.
type Box = { edge: number; width: number; middle: number; showTable: boolean };
// Where it last put its days itself: the distance meant at its middle, the scroll that came of it and its width then.
type Meant = { middle: number; scroll: number; width: number };
const edgeOf = (scroller: HTMLElement) => { const rect = scroller.getBoundingClientRect(); return readsRightToLeft(scroller) ? -rect.right : rect.left; };

/**
 * Where a timeline put its days, kept until its viewer moves them (a press,
 * wheel, key or touch on them, or its pinned bar).
 *
 * Opened where its viewer left it (the offset of that time), that time stays
 * in its middle as its box settles — marked boxed or wide by its page after
 * it opened, its page's scrollbar coming — until the viewer moves it or opens
 * or shuts its table: it opens where it was left, measured as it was left,
 * the same each time.
 *
 * Its box changing — settling after it opened (its page marking it wide or
 * boxed, its page's scrollbar), the window or the sidebar widening or
 * narrowing it — keeps the time at its middle there, as Notion's (seen
 * 2026-12-07 in a front Edge window at 1100–1280, its sidebar open and shut:
 * today put in the middle stayed there, moving half the width's change; it
 * opened with today where "오늘" puts it). Opening or shutting its table keeps
 * its days' places on the screen instead (TimelineCanvas).
 *
 * Until its viewer first moves it, its days found back at their start are put
 * back where it put them: a page opened anew (a new tab, a reload) has its
 * editor put a block's content in its place after the timeline in it placed
 * itself, and a box moved loses its scroll offset. Its days came back at their
 * start, half a year before now, which it took for its viewer's scrolling: it
 * was drawn again around that time and kept it as where its viewer left it,
 * opening there since (2026-11-15: 2026년 5월 17일–25일 on a phone, 5월 31일 in
 * the middle at 1440, opened on 11월 15일).
 *
 * The time at its middle (`middle`) is the one it put there, to the fraction
 * of a pixel, while its days stay where it put them: a scroll stands on whole
 * pixels on a 1x screen and half ones on a 2x, and read from the scroll, a
 * time put in the middle (now, by "오늘") came back up to half a pixel off, a
 * quarter hour under month and four minutes under week, which a closer zoom
 * kept in its middle widened: now's line 3–4.5px from the middle under day
 * after week or month (2026-12-07 in Chrome at 1440, dpr 1 and 2; 11px once
 * in Edge at 1264, dpr 1). Moved by its viewer, it is the scroll's.
 */
export function useTimelineHeldPlace() {
  const opened = useRef<OpenedCenter | null>(null);
  const held = useRef<number | null>(null);
  const moved = useRef(false);
  const box = useRef<Box | null>(null);
  // Where it was last scrolled to here: the scroll that follows is its own, no viewer's.
  const ownScroll = useRef<number | null>(null);
  const meant = useRef<Meant | null>(null);
  // When its table was last opened or shut, and whether it is open: a box changing soon after is the table's.
  const table = useRef<{ shown: boolean | null; at: number }>({ shown: null, at: -Infinity });
  return useMemo(() => {
    // The distance along its days at its middle: as it meant it while they stay where it put them, else the scroll's.
    const middle = (scroller: HTMLElement) => {
      const at = meant.current, scroll = inlineScrolled(scroller);
      return at && Math.abs(scroll - at.scroll) < 0.01 && Math.abs(scroller.clientWidth - at.width) < 0.5 ? at.middle : scroll + scroller.clientWidth / 2;
    };
    // Scrolls it, the place held and its middle following.
    const put = (scroller: HTMLElement, distance: number) => {
      const within = scrollInlineTo(scroller, distance);
      meant.current = { middle: within + scroller.clientWidth / 2, scroll: inlineScrolled(scroller), width: scroller.clientWidth };
      if (held.current !== null) held.current = inlineScrolled(scroller);
      if (box.current) box.current.middle = meant.current.middle;
      ownScroll.current = inlineScrolled(scroller);
    };
    const mark = (scroller: HTMLElement, showTable: boolean) => {
      box.current = { edge: edgeOf(scroller), width: scroller.clientWidth, middle: middle(scroller), showTable };
    };
    return {
      put,
      /** The distance along its days at its middle: where it put it, to the fraction of a pixel, until its days move. */
      middle,
      /** Where its box stands now, and its middle, as it was put there. */
      mark,
      /** Its middle followed as its viewer scrolls it, its box as it was. */
      follow(scroller: HTMLElement) {
        const before = box.current;
        if (ownScroll.current !== null && Math.abs(inlineScrolled(scroller) - ownScroll.current) < 1) return;
        if (before && Math.abs(edgeOf(scroller) - before.edge) < 0.5 && Math.abs(scroller.clientWidth - before.width) < 0.5) before.middle = middle(scroller);
      },
      /** Its box moved or resized since it was marked: the time at its middle kept there, or with its table opened or
       *  shut, its days kept in their places on the screen; whether it moved. */
      settle(scroller: HTMLElement, showTable: boolean) {
        const before = box.current, edge = edgeOf(scroller), width = scroller.clientWidth;
        if (!before) { mark(scroller, showTable); return false; }
        const toggled = before.showTable !== showTable && performance.now() - table.current.at < 1000;
        if (Math.abs(edge - before.edge) < 0.5 && Math.abs(width - before.width) < 0.5) {
          if (!toggled) before.showTable = showTable;
          return false;
        }
        put(scroller, toggled ? inlineScrolled(scroller) + edge - before.edge : before.middle - width / 2);
        mark(scroller, showTable);
        // Its middle kept as it was meant, not as the scroll rounded it: a sidebar's slide resizes it many times over.
        if (!toggled && box.current) box.current.middle = before.middle;
        return true;
      },
      /** Its table open or shut as drawn now; told each time it is drawn so. */
      table(showTable: boolean) {
        if (table.current.shown !== null && table.current.shown !== showTable) table.current.at = performance.now();
        table.current.shown = showTable;
      },
      /** Put where it opens, or where a press took it: the time it opened where its viewer left it, if so. */
      placed(scroller: HTMLElement, center: OpenedCenter | null) {
        opened.current = center;
        if (!moved.current) held.current = inlineScrolled(scroller);
      },
      /** The time it opened where its viewer left it, put back in its middle; whether it was. */
      keepOpened(scroller: HTMLElement, showTable: boolean) {
        if (opened.current && opened.current.showTable !== showTable) opened.current = null;
        if (!opened.current) return false;
        put(scroller, opened.current.offset - scroller.clientWidth / 2);
        mark(scroller, showTable);
        return true;
      },
      /** Its days found at their start, not by its viewer: put back where they were; whether they were. */
      restore(scroller: HTMLElement) {
        const at = held.current;
        if (at === null || at < 1 || inlineScrolled(scroller) >= 1) return false;
        scrollInlineTo(scroller, at);
        return true;
      },
      /** Its viewer moved it: it stays where they take it from now on. */
      release() {
        moved.current = true;
        opened.current = null;
        held.current = null;
      },
    };
  }, []);
}

/**
 * Its zoom changed, the time at its middle stays in its middle, as Notion's
 * (seen 2026-12-07 in Chrome at 1440: now in the middle stayed there to the
 * pixel through month, week and day; scrolled 300px on under day, now stood
 * 43.5px before the middle under week and 9.5px under month, the same 5.8
 * hours; scrolled 12.7 days on under month, that time stayed in the middle
 * under week). Not the time it last opened or was drawn again around: the
 * viewer's scrolling since moved its middle, and a quarter hour of the day
 * zoom put its column's middle there, not now. Told the time at its middle as
 * it is drawn (`shown`, TimelineCanvas onViewportCenter), it hands that time
 * to `keep` in the drawing that first sees the new zoom, so the view is drawn
 * again at once around it before anything under it is: handed over after that
 * drawing, its days were drawn twice in the press, first around the old zoom's
 * window, a week of quarter hours for the day zoom thrown away at once
 * (2026-12-07 at 1440, CPU ×2). Drawn nowhere yet, `fallback`'s.
 */
export function useZoomKeepsMiddle(zoom: string, fallback: () => number, keep: (center: number) => void) {
  const shown = useRef<number | null>(null);
  const [was, setWas] = useState(zoom);
  if (was !== zoom) {
    setWas(zoom);
    keep(shown.current ?? fallback());
  }
  return useMemo(() => ({ shown(center: number) { shown.current = center; } }), []);
}
