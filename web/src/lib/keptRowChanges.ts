import type { GraphRow, GraphRowValue } from "@/contentGraph";
import type { DatabaseRowPageSnapshot } from "@/databaseRowPageWire.generated";
import type { NativeRowValues } from "./nativePageLaneEntries";
import { unlockedInThisTab } from "./pageUnlockSession";

/**
 * A row's values and its page's look as a kept write of them sets them
 * (rowValuesKept.ts): a cell typed in a table or a board, a row page's title
 * or a peek's value, a row page's icon, cover or style, its archive or lock. Kept in the outbox as
 * changes of the page holding the row's database, they are no graph writes,
 * so a page read while they wait shows them over the server's answer through
 * these (snapshotKeptWrites.ts), and a row page opened alone the same way
 * (rowValuesKept.ts): 2026-11-28, a table opened again while a typed note
 * waited for the server showed the server's note. A task's status set in
 * 내 작업 names no property for the server, which sets the database's task
 * status; it shows here as the value it was set as there (`shows`), the task's
 * table and page opened again while it waited having shown the server's.
 */
export type KeptRowChange = {
  rowId: string;
  values: Record<string, GraphRowValue>;
  look: Partial<Pick<GraphRow, "icon" | "iconType" | "cover" | "coverPosition" | "fullWidth" | "smallText" | "archivedAt" | "archivedBy">>
    & Partial<Pick<DatabaseRowPageSnapshot["row"], "font" | "tableOfContentsDisplay" | "locked" | "lockedBy" | "unlockedForMe">>;
};

const LOOK_FIELDS = ["icon", "iconType", "cover", "coverPosition", "fullWidth", "smallText", "font", "tableOfContentsDisplay"] as const;

/** What a kept row write shows of the row, or none for a write that shows nothing here (a task's status of an unknown value). */
export function keptRowChange(rowValues: NativeRowValues | undefined): KeptRowChange | null {
  if (!rowValues) return null;
  const { rowId, input, taskStatus, presentation, archive, lock } = rowValues;
  const values = input?.values ?? taskStatus?.shows;
  if (values) return { rowId, values: values as Record<string, GraphRowValue>, look: {} };
  if (archive) {
    return { rowId, values: {}, look: archive.archived ? { archivedAt: new Date(archive.at).toISOString(), archivedBy: archive.by } : { archivedAt: "", archivedBy: "" } };
  }
  if (lock) return { rowId, values: {}, look: { locked: lock.locked, lockedBy: lock.locked ? lock.by : "", unlockedForMe: lock.locked && unlockedInThisTab(rowId) } };
  if (!presentation) return null;
  const look: Record<string, unknown> = {};
  for (const field of LOOK_FIELDS) {
    if (presentation[field] !== undefined) look[field] = presentation[field];
  }
  return { rowId, values: {}, look: look as KeptRowChange["look"] };
}

/** A row with a kept write of it on top: the values it names over the row's, and its look. */
function rowWith<Row extends { values: Record<string, unknown> }>(row: Row, change: KeptRowChange): Row {
  return { ...row, ...change.look, values: { ...row.values, ...change.values } };
}

/** The rows with the kept writes of them on top, in the order they were made; rows not shown stay unshown. */
export function rowsWithKeptChanges(rows: readonly GraphRow[], changes: readonly KeptRowChange[]): GraphRow[] {
  if (changes.length === 0) return rows as GraphRow[];
  return rows.map((row) => changes.reduce((now, change) => change.rowId === row.id ? rowWith(now, change) : now, row));
}

/** A row page's read with the kept writes of its row on top. */
export function rowPageWithKeptChanges(snapshot: DatabaseRowPageSnapshot, changes: readonly KeptRowChange[]): DatabaseRowPageSnapshot {
  const own = changes.filter((change) => change.rowId === snapshot.row.id);
  if (own.length === 0) return snapshot;
  return { ...snapshot, row: own.reduce((row, change) => rowWith(row, change) as DatabaseRowPageSnapshot["row"], snapshot.row) };
}
