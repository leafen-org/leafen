import type { GraphOperation, GraphRowValue } from "@/contentGraph";
import type { DatabaseMyTask, DatabaseMyTaskSource } from "@/databaseToolbarConfigWire.generated";
import { keptRowChange } from "@/lib/keptRowChanges";
import type { NativeRowValues } from "@/lib/nativePageLaneEntries";
import { pageRowMadeOn } from "@/lib/rowMadeHere";
import { keptWritesOn } from "@/lib/rowValuesKept";
import type { Session } from "@/types";
import { dueValue, taskWithDue } from "./myTaskDue";
import { taskWithStatusSet, taskWithStatusValue } from "./myTaskRows";

type KeptWrite = { operations: readonly unknown[]; rowValues?: NativeRowValues };

/**
 * "내 작업"'s tasks as read from the server, with what this device wrote of
 * them and keeps for the server on top, in the order made, as a page opened
 * again shows its own (snapshotKeptWrites.ts): a status set here, a title or a
 * date typed, an icon given (kept as the row's values, rowValuesKept.ts), and
 * a task's values written in its own table or its going to the trash there
 * (kept as its database's page's changes). 2026-11-28: a task checked done
 * while the server was out of reach, 내 작업 opened again while the write
 * waited showed it not done, as the server still had it.
 */
export async function tasksWithKept(session: Session, tasks: readonly DatabaseMyTask[],
  sources: readonly DatabaseMyTaskSource[]): Promise<DatabaseMyTask[]> {
  const placeOf = (task: DatabaseMyTask) => pageRowMadeOn(task.rowId) ?? task.pageId;
  const places = [...new Set(tasks.map(placeOf))];
  const kept = new Map(await Promise.all(places.map(async (pageId) => [pageId, await keptWritesOn(session, pageId)] as const)));
  if (![...kept.values()].some((writes) => writes.length)) return tasks as DatabaseMyTask[];
  const bySource = new Map(sources.map((source) => [source.dataSourceId, source]));
  return tasks.flatMap((task) => {
    const shown = taskWithKept(task, kept.get(placeOf(task)) ?? [], bySource.get(task.dataSourceId));
    return shown ? [shown] : [];
  });
}

/** A task with the kept writes of its page on top; none when they take it to the trash or the archive. */
function taskWithKept(task: DatabaseMyTask, writes: readonly KeptWrite[], source: DatabaseMyTaskSource | undefined): DatabaseMyTask | null {
  let shown: DatabaseMyTask | null = task;
  for (const { operations, rowValues } of writes) {
    if (rowValues?.rowId === task.rowId) {
      const change = keptRowChange(rowValues);
      // Archived, a task leaves 내 작업, as the server lists it.
      if (change?.look.archivedAt !== undefined) shown = change.look.archivedAt ? null : shown ?? task;
      else if (shown && rowValues.taskStatus) shown = taskWithStatusSet(shown, source, rowValues.taskStatus);
      else if (shown && change) shown = withValues({ ...shown, ...lookOf(change.look) }, change.values, source);
      continue;
    }
    for (const operation of operations as readonly GraphOperation[]) {
      if (operation.kind === "deleteRow" && operation.rowDeletion.id === task.rowId) shown = null;
      // A task's row back from the trash is written whole (rowTrashShown).
      if (operation.kind === "upsertRow" && operation.row.id === task.rowId) shown = withValues(shown ?? task, operation.row.values, source);
    }
  }
  return shown;
}

const lookOf = (look: { icon?: string; iconType?: string }): Partial<DatabaseMyTask> =>
  look.icon !== undefined ? { icon: look.icon ?? "", iconType: (look.iconType ?? "none") as DatabaseMyTask["iconType"] } : {};

/** A task with values of its database's row over its own: its title, its date and its status. */
function withValues(task: DatabaseMyTask, values: Record<string, GraphRowValue>, source: DatabaseMyTaskSource | undefined): DatabaseMyTask {
  let shown = task;
  const title = values[task.titlePropertyId], due = values[task.dueDatePropertyId], status = source && values[source.statusPropertyId];
  if (title) shown = { ...shown, title: typeof title.value === "string" ? title.value : "" };
  if (due) shown = taskWithDue(shown, dueValue(due.value));
  return status ? taskWithStatusValue(shown, source, status.value) : shown;
}
