import { type Dispatch, type RefObject, type SetStateAction, startTransition, useEffect, useMemo, useRef, useState } from "react";
import { personValue, storePersonValue } from "@/lib/browserStorage";
import { loadSession } from "@/lib/authSessionStore";
import { useWeekStartDay } from "@/lib/displayPreferences";
import { calendarCells, calendarShowsToday, type CalendarLayout } from "./calendarViewModel";
import { useSidebarLayout } from "@/components/shell/AppShell";
import { useDatabaseOwnPage } from "./databaseFullPageLink";
import { useCalendarScrolledWeek } from "./useCalendarScrolledWeek";

/**
 * On its database's own page a month runs on below its last week into the
 * weeks after it; its head names the month of the week scrolled to
 * (useCalendarScrolledWeek). Inline, a month is its own weeks, and so is a
 * phone's small month of dots, its ‹ › going from month to month: four,
 * five or six rows.
 */
const FIRST_WEEKS = 27;
const MORE_WEEKS = 26;

/** Whether a month runs on into the weeks after it (above). */
function useMonthRunsOn(layout: CalendarLayout) {
  const ownPage = useDatabaseOwnPage(), { phone } = useSidebarLayout(true);
  return { ownPage, running: ownPage && layout === "month" && !phone };
}

/** The days a calendar shows, whether it is on its database's own page, and the week it has scrolled to there. */
export function useCalendarCells(anchor: Date, layout: CalendarLayout, weekStart: 0 | 1, gridRef: RefObject<HTMLElement | null>) {
  const { ownPage, running } = useMonthRunsOn(layout);
  const [shown, setShown] = useState({ at: anchor.getTime(), weeks: FIRST_WEEKS });
  // A month newly shown starts again from its first weeks.
  const weeks = shown.at === anchor.getTime() ? shown.weeks : FIRST_WEEKS;
  // A month shown draws its own weeks on the press's frame and the weeks
  // after them in the frames after, a newer press taking their place (all 27
  // at once took a month's ‹ › from 64 to 152 ms at CPU ×2).
  const [grownAt, setGrownAt] = useState<number | null>(null);
  const grown = running && grownAt === anchor.getTime();
  useEffect(() => {
    if (!running || grown) return undefined;
    const at = anchor.getTime();
    const frame = requestAnimationFrame(() => startTransition(() => setGrownAt(at)));
    return () => cancelAnimationFrame(frame);
  }, [anchor, grown, running]);
  const cells = useMemo(() => calendarCells(anchor, layout, weekStart, grown ? weeks : undefined),
    [anchor, layout, grown, weekStart, weeks]);
  // The page scrolled to within a screen of its end takes the next weeks;
  // its scroller is looked for after every drawing, as the grid may come after the view.
  const watched = useRef<{ scroller: Element; run: string; stop: () => void } | null>(null);
  useEffect(() => {
    const scroller = grown ? gridRef.current?.closest("[data-page-scroll]") ?? null : null;
    const run = `${anchor.getTime()}/${weeks}`;
    if (watched.current?.scroller === scroller && watched.current?.run === run) return;
    watched.current?.stop();
    watched.current = null;
    if (!scroller) return;
    const at = anchor.getTime();
    const near = () => {
      if (scroller.scrollTop + scroller.clientHeight * 2 < scroller.scrollHeight) return;
      scroller.removeEventListener("scroll", near);
      setShown({ at, weeks: weeks + MORE_WEEKS });
    };
    scroller.addEventListener("scroll", near, { passive: true });
    watched.current = { scroller, run, stop: () => scroller.removeEventListener("scroll", near) };
  });
  useEffect(() => () => watched.current?.stop(), []);
  const scrolled = useCalendarScrolledWeek(gridRef, running, cells);
  return { cells, ownPage, scrolled };
}

const KEPT_KEY = "leafen:calendar-shown";

/**
 * The day a calendar shows from, kept in this browser for the person and the
 * view as it moves (‹, ›, 오늘, a changed unit), in the browser's local
 * storage — and lets go of it when the days shown hold
 * today (calendarShowsToday). Nothing kept, it opens on today.
 */
export function useKeptCalendarAnchor(viewer: string | undefined, viewId: string, layout: CalendarLayout): [Date, Dispatch<SetStateAction<Date>>] {
  // The person signed in here where the view names none.
  const [userId] = useState(() => viewer ?? loadSession()?.user.id);
  const weekStart = useWeekStartDay(), { running } = useMonthRunsOn(layout);
  const [anchor, setAnchor] = useState(() => {
    const kept = userId ? Number(personValue(KEPT_KEY, { userId, part: viewId })) : Number.NaN;
    return Number.isFinite(kept) && kept > 0 ? new Date(kept) : new Date();
  });
  const opened = useRef(anchor);
  useEffect(() => {
    // The day it opened on is not kept until it moves.
    if (!userId || anchor === opened.current) return;
    const kept = calendarShowsToday(anchor, layout, weekStart, running) ? null : String(anchor.getTime());
    storePersonValue(KEPT_KEY, kept, { userId, part: viewId });
  }, [anchor, layout, running, userId, viewId, weekStart]);
  return [anchor, setAnchor];
}
