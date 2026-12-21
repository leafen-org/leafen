import type { ContentGraph, GraphRow } from "@/contentGraph";
import { sameCell } from "@/lib/valueSteps";

/**
 * Records the dates of rows shown moved ahead of their save as a step of the
 * page's ⌘Z (useDatabaseDateCommandHistory recordDatesShown); what it gives
 * is called once the save is answered or refused.
 */
export type RecordDatesShown = (rowIds: readonly string[]) => (() => void) | undefined;

/**
 * The rows shown whose dates a save changes: the server answers such a
 * change with a command of its own that takes the dates back with those it
 * moved along (a new row's dates are its making's, not such a change).
 */
export function rowsWhoseDatesMove(graph: ContentGraph, changes: readonly GraphRow[]) {
  return changes.flatMap((change) => {
    const shown = graph.rows.find(({ id }) => id === change.id);
    return shown && Object.entries(change.values).some(([propertyId, after]) => shown.values[propertyId]?.type === "date"
      && (after?.type ?? "date") === "date" && !sameCell(shown.values[propertyId], after)) ? [change.id] : [];
  });
}
