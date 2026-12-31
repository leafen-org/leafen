import type { CSSProperties } from "react";
import type { TimelineLineColumns } from "./timelineViewModel";

/**
 * What a timeline's days stand on, live (TimelineCanvas) and in a version's
 * preview (PageHistoryDatabaseTimeline): its weekends a shade darker, two days
 * in seven; not across hours, nor where lines tell the months apart instead,
 * on the page's own ground. `wholeDays`: its columns are days.
 */
export function timelineGround(days: readonly Date[], dayWidth: number, lineColumns: TimelineLineColumns | undefined) {
  const wholeDays = days.length > 1 && days[1].getTime() - days[0].getTime() >= 86_400_000 - 3_600_000;
  const firstSaturday = wholeDays ? days.slice(0, 7).findIndex((day) => day.getDay() === 6) : -1;
  const byMonth = lineColumns === "months", shaded = firstSaturday >= 0 && !byMonth;
  return {
    wholeDays: firstSaturday >= 0,
    marks: { "data-weekends": shaded ? "true" : undefined, "data-by-month": byMonth ? "" : undefined },
    style: shaded ? {
      "--timeline-week": `${7 * dayWidth}px`, "--timeline-weekend": `${2 * dayWidth}px`,
      "--timeline-weekend-at": `${firstSaturday * dayWidth}px`,
    } as CSSProperties : undefined,
  };
}
