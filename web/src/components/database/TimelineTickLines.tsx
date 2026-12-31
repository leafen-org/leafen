import { memo } from "react";
import type { TimelineLineColumns } from "./timelineViewModel";
import styles from "./TimelineTicks.module.css";

/**
 * Lines down a timeline's days, one at the start of every `every`th column or
 * of each month's first (timelineLineColumns), laid out on the days' own
 * columns so each stands on the tick its time's label is centred on
 * (TimelineDayHeads). Drawn under the dates, which hide their tops, and under
 * the bars and now's line, down to the area's foot.
 */
export const TimelineTickLines = memo(function TimelineTickLines({ days, every, gridTemplate }: { days: readonly Date[]; every: TimelineLineColumns; gridTemplate: string }) {
  const columns = every === "months" ? days.flatMap((day, index) => day.getDate() === 1 ? [index] : [])
    : Array.from({ length: Math.ceil(days.length / every) }, (_, index) => index * every);
  return (
    <div className={styles.lines} style={{ gridTemplateColumns: gridTemplate }} aria-hidden="true">
      {columns.map((column) => <span key={column} style={{ gridColumnStart: column + 1 }} />)}
    </div>
  );
});
