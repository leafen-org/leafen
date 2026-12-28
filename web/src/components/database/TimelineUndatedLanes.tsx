"use client";

import type { Page } from "@/lib/types";
import { TimelineCreateLane } from "./TimelineCreateLane";

/** An undated row's lane, beside the table or in its group: `line` names which of its groups' lines it is (viewGroupLines.ts). */
export type TimelineUndatedLane = { row: Page; lane: number; line?: string };

/**
 * An undated row's line across the days, beside the table or in its group: pointed at, it shows
 * the bar the row would take from the column under the pointer — as long as a
 * new row's, its title in it, a crosshair over it, its days marked over the
 * bars — and pressed, the row takes those dates there.
 */
export function TimelineUndatedLanes({ lanes, newBar, rowTitle, onDate, onPoint }: {
  lanes: readonly TimelineUndatedLane[];
  newBar: { dayWidth: number; rangeDays: number; columns: number; cover: number; label: string };
  rowTitle(row: Page): string;
  onDate(row: Page, first: number, columns: number): void;
  onPoint(first: number | null, last: number): void;
}) {
  return <>{lanes.map((lane) => <TimelineCreateLane key={`undated:${lane.line ?? lane.row.id}`} {...newBar} lane={lane.lane} labelled={false} atPress
    title={rowTitle(lane.row)} onCreate={(first, columns) => onDate(lane.row, first, columns)} onPoint={onPoint} />)}</>;
}
