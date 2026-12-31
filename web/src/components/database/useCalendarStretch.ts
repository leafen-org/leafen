import { useMemo, useRef, useState } from "react";
import { draggableByPointer } from "@/lib/pointerDrag";
import type { DbProperty, Page } from "@/lib/types";
import { useKeyedRefs } from "@/lib/useKeyedRefs";
import { calendarStretchedDate, type CalendarCardSide } from "./calendarStretch";

type Stretched = { rowId: string; from: string; value: unknown };

const written = (value: unknown) => JSON.stringify(value ?? null);

/**
 * A calendar's cards stretched by their ends: an end is dragged from its edge
 * (CalendarWeek's data-calendar-edge) over the days, the end's day the one
 * under the pointer. The card is drawn over its new days as it is dragged,
 * the other cards laid out around it; let go it is written once, chosen or
 * not as it was, and Escape puts it back. Past the days it keeps the last one
 * it was over.
 */
export function useCalendarStretch({ kind, rows, property, movable, write }: {
  /** The kind its drags carry, which the calendar's days take. */
  kind: string;
  rows: readonly Page[];
  /** The date property the cards stand by. */
  property: DbProperty | undefined;
  movable(rowId: string): boolean;
  write(row: Page, value: unknown): Promise<void>;
}) {
  const [stretching, setStretching] = useState(false), [stretched, setStretched] = useState<Stretched | null>(null);
  const held = useRef<Stretched | null>(null), latest = useRef({ rows, property, movable, write });
  latest.current = { rows, property, movable, write };
  const show = (next: Stretched | null) => { held.current = next; setStretched(next); };
  const rowOf = (rowId: string) => latest.current.rows.find((row) => row.id === rowId);

  const edgeRef = useKeyedRefs<string>((key, element) => {
    const side = key.slice(0, key.indexOf(":")) as CalendarCardSide, rowId = key.slice(key.indexOf(":") + 1);
    return draggableByPointer({
      element,
      canDrag: () => latest.current.movable(rowId),
      getInitialData: () => ({ kind, id: rowId, side }),
      onDragStart: () => { show(null); setStretching(true); },
      onDrop: () => {
        const done = held.current, row = done && rowOf(done.rowId);
        held.current = null;
        setStretching(false);
        if (!row || done.from === written(done.value)) return setStretched(null);
        // Drawn as it was let go until its row holds the date written.
        void latest.current.write(row, done.value).finally(() => setStretched((now) => now === done ? null : now));
      },
    }, { carry: () => null, putBack: () => show(null) });
  });

  /** The end dragged is over a day. */
  function over(data: Record<string | symbol, unknown>, day: Date) {
    const row = rowOf(String(data.id)), by = latest.current.property;
    if (!row || !by) return;
    const value = row.properties?.[by.id];
    show({ rowId: row.id, from: written(value), value: calendarStretchedDate(row, by, value, data.side as CalendarCardSide, day) });
  }

  // The rows as the calendar draws them: the stretched one with its new date while it still holds the one it was taken from.
  const shown = useMemo(() => !stretched || !property ? rows : rows.map((row) => row.id === stretched.rowId && written(row.properties?.[property.id]) === stretched.from
    ? { ...row, properties: { ...row.properties, [property.id]: stretched.value } } : row), [property, rows, stretched]);
  return { edgeRef, over, rows: shown, stretching };
}
