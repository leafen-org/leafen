import { type RefObject, useEffect, useState } from "react";

/**
 * The first day of the week a month calendar on its database's own page has
 * scrolled to, or null at its first week (or inline, or by weeks): its head
 * and its month's own days then follow the month that week ends in. A week
 * is scrolled to once the page has scrolled further than its top lies below
 * the calendar's own top, wherever the calendar stands on the page: a
 * title wrapped onto a second line, a week grown to 306px by its cards or a
 * window 200px lower moves where the head turns by nothing. Inline, its head stays as the page scrolls. The head's
 * month alone is kept, so scrolling past a week of the same month draws
 * nothing again.
 */
export function useCalendarScrolledWeek(gridRef: RefObject<HTMLElement | null>, running: boolean, cells: readonly Date[]): Date | null {
  const [scrolled, setScrolled] = useState<{ from: number; month: string; day: Date } | null>(null);
  const from = cells[0]?.getTime() ?? 0;
  useEffect(() => {
    const grid = gridRef.current, calendar = grid?.parentElement, scroller = grid?.closest("[data-page-scroll]");
    if (!running || !grid || !calendar || !scroller) { setScrolled(null); return undefined; }
    let frame = 0;
    const measure = () => {
      frame = 0;
      // The first day of each week, in order (the weekdays' row has none).
      const weeks = grid.querySelectorAll<HTMLElement>(':scope > [role="row"] > [role="gridcell"]:first-child');
      const top = calendar.getBoundingClientRect().top, scrolledBy = scroller.scrollTop;
      let low = 0, high = weeks.length - 1, week = 0;
      while (low <= high) {
        const middle = (low + high) >> 1;
        if (weeks[middle].getBoundingClientRect().top - top < scrolledBy) { week = middle; low = middle + 1; } else high = middle - 1;
      }
      const day = cells[week * 7], end = cells[week * 7 + 6];
      const month = week && day && end ? `${end.getFullYear()}-${end.getMonth()}` : "";
      setScrolled((current) => !month ? null : current?.from === from && current.month === month ? current : { from, month, day });
    };
    const onScroll = () => { if (!frame) frame = requestAnimationFrame(measure); };
    measure();
    scroller.addEventListener("scroll", onScroll, { passive: true });
    return () => { scroller.removeEventListener("scroll", onScroll); if (frame) cancelAnimationFrame(frame); };
  }, [cells, from, gridRef, running]);
  // One kept from the month shown before is not this one's.
  return scrolled?.from === from ? scrolled.day : null;
}
