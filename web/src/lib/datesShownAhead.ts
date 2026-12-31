import type { Dispatch, SetStateAction } from "react";
import type { ContentGraph, GraphOperation, GraphRow } from "@/contentGraph";
import { storedTimeZone, writtenDateRange } from "@/components/database/dateUtils";
import { dependencyShiftsOf, rowsLinkedAnew } from "@/lib/dependencyShiftShown";
import { rowPlace } from "@/lib/rowPlaceKept";
import { replaceItems } from "@/lib/rowsReplaced";
import { sameCell } from "@/lib/valueSteps";

/**
 * Dates a save writes over in rows shown: the rows, and what shows those
 * dates back, or again, over the cells still as the save left them.
 */
export type DatesMoved = { rowIds: readonly string[]; show(forward: boolean): void };

/**
 * Records the dates of rows shown moved ahead of their save as a step of the
 * page's ⌘Z (useDatabaseDateCommandHistory recordDatesShown); what it gives
 * is called once the save is answered or refused.
 */
export type RecordDatesShown = (dates: DatesMoved) => (() => void) | undefined;

type Cell = GraphRow["values"][string] | undefined;
const NO_DATE: GraphRow["values"][string] = { type: "date", value: null };

/**
 * Two cells hold the same, however a date is written: a range made here as
 * "start/end" comes back from the server as its start and end (2026-11-14: a
 * timeline bar brought back with ⌘⇧Z read as changed, and the next ⌘Z kept
 * it).
 */
export function sameHeld(shown: Cell, held: Cell) {
  if (sameCell(shown, held) || shown?.type !== "date" || held?.type !== "date") return sameCell(shown, held);
  const left = writtenDateRange(shown.value), right = writtenDateRange(held.value);
  return left.start === right.start && left.end === right.end && storedTimeZone(shown.value) === storedTimeZone(held.value);
}

/**
 * The rows shown whose dates a save changes: the server answers such a
 * change with a command of its own that takes the dates back with those it
 * moved along (a new row's dates are its making's, not such a change). A
 * date written where the row held none is one too: left out, cells pasted
 * over an empty date column took two ⌘Z, the dates first and then the rest.
 * So is a link written (rowsLinkedAnew), which may move a task at its other
 * end: the server's command for the dates it moved is the step of the link,
 * whether this screen saw them coming or not. `operations`, how the change
 * goes where it goes as another write than its rows (a link drawn on a timeline).
 */
export function datesMovedBy(graph: ContentGraph, changes: readonly GraphRow[], setGraph: Dispatch<SetStateAction<ContentGraph>>,
  operations: readonly GraphOperation[] = changes.map((row) => ({ kind: "upsertRow", row }))): DatesMoved {
  const linked = rowsLinkedAnew(operations);
  const along = linked.length ? [...dependencyShiftsOf(graph, operations)].map(([id, values]) => ({ id, values })) : [];
  const moved = [...changes, ...along].flatMap((change) => {
    const shown = graph.rows[rowPlace(graph.rows, change.id)];
    const dates = shown ? Object.entries(change.values).filter(([propertyId, after]) => {
      const held = shown.values[propertyId];
      return (after?.type ?? held?.type) === "date" && (held?.type ?? "date") === "date" && !sameCell(held, after);
    }) : [];
    return dates.length ? [{ rowId: change.id, dates: dates.map(([propertyId, after]) => ({ propertyId, before: shown.values[propertyId], after })) }] : [];
  });
  const answered = new Set(changes.map(({ id }) => id));
  return { rowIds: [...new Set([...moved.flatMap(({ rowId }) => answered.has(rowId) ? [rowId] : []), ...linked])], show: (forward) => setGraph((current) => {
    const rows = new Map<number, GraphRow>();
    for (const { rowId, dates } of moved) {
      const at = rowPlace(current.rows, rowId), row = current.rows[at];
      const back = dates.filter(({ propertyId, before, after }) => row && sameHeld(row.values[propertyId], forward ? before : after));
      if (back.length) rows.set(at, { ...row, values: { ...row.values, ...Object.fromEntries(back.map(({ propertyId, before, after }) => [propertyId, (forward ? after : before) ?? NO_DATE])) } });
    }
    return rows.size ? { ...current, rows: replaceItems(current.rows, rows) } : current;
  }) };
}
