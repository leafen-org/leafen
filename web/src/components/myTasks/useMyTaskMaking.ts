import { useCallback } from "react";
import type { GraphRow } from "@/contentGraph";
import type { DatabaseMyTask, DatabaseMyTaskSource } from "@/databaseToolbarConfigWire.generated";
import { newId } from "@/lib/ids";
import { makeMyTask } from "@/lib/myTaskMadeHere";
import { afterPageMade } from "@/lib/pagesNotYetMade";
import { sendRowValues, sendTaskStatus } from "@/lib/rowValuesKept";
import type { Session } from "@/types";
import { dueWritten } from "./myTaskDue";
import { DUE, STATUS, statusChanges, statusOptionOf, statusWrite, taskRow, TITLE } from "./myTaskRows";
import type { MyTasksStep } from "./useMyTasksUndo";
import type { useTaskEditsShownAtOnce } from "./useTaskEditsShownAtOnce";

/**
 * Makes a task in "내 작업" from any of its views, in the source added last —
 * the last one the reader may add to — with what the place it is made in
 * gives it (`values`, by property): the status of the group or column, the
 * day of a calendar or a timeline, a name. Made on this device first
 * (myTaskMadeHere.ts) with its first To-do option and no date, it shows with
 * them at once and they go behind its making, the task standing in its place
 * throughout; the tasks are read again after that, a read before then missing
 * it (useMyTasksRead). Making it is a step of the page's ⌘Z, a name typed in
 * it since another before it.
 */
export function useMyTaskMaking({ session, workspaceId, sources, sourceId, ownOption, writeShown, remember, recordStep, taskMadeStep, onTaskMade, onChanged }: {
  session: Session; workspaceId: string; sources: readonly DatabaseMyTaskSource[]; sourceId: string;
  ownOption(dataSourceId: string, option: string): string;
  writeShown: ReturnType<typeof useTaskEditsShownAtOnce>["write"];
  /** Keeps the row among those made here and not yet read (myTasksDropGroup.ts). */
  remember(row: GraphRow): GraphRow;
  recordStep(step: MyTasksStep): void;
  /** The step of a task made: it goes to the trash, and comes back (useMyTasksTrash). */
  taskMadeStep(rowId: string): MyTasksStep;
  onTaskMade(task: DatabaseMyTask): void;
  onChanged(): void;
}) {
  return useCallback(async (values: Readonly<Record<string, unknown>> = {}): Promise<GraphRow | null> => {
    const target = [...sources].reverse().find((candidate) => candidate.canEdit);
    if (!target) return null;
    const task = await makeMyTask(session, workspaceId, target);
    const shown: GraphRow["values"] = {}, writes: Array<() => Promise<unknown>> = [];
    // A column of an option gives the task that option, one of a group its database's first there (ownOption).
    const status = values[STATUS];
    if (typeof status === "string" && status && statusChanges(status, statusOptionOf(task))) {
      const option = ownOption(task.dataSourceId, status), input = statusWrite(option, newId(), target);
      shown[STATUS] = { type: "status", value: option };
      writes.push(() => sendTaskStatus(session, workspaceId, task.rowId, input, target.pageId));
    }
    const given: Parameters<typeof sendRowValues>[2]["values"] = {}, due = dueWritten(values[DUE]), title = values[TITLE];
    if (due && task.dueDatePropertyId) given[task.dueDatePropertyId] = (shown[DUE] = { type: "date", value: due });
    if (typeof title === "string" && title && task.titlePropertyId) given[task.titlePropertyId] = (shown[TITLE] = { type: "title", value: title });
    if (Object.keys(given).length) {
      const mutationId = newId();
      writes.push(() => sendRowValues(session, task.rowId, { mutationId, values: given }, target.pageId));
    }
    onTaskMade(task);
    recordStep(taskMadeStep(task.rowId));
    if (writes.length) writeShown(task.rowId, shown, writes);
    else void afterPageMade(task.rowId).then(onChanged, onChanged);
    // Drawn as the task the list shows (taskRow), with no template (myTaskMadeHere.ts).
    return remember(taskRow(task, sourceId, "z", shown));
  }, [onChanged, onTaskMade, ownOption, recordStep, remember, session, sourceId, sources, taskMadeStep, workspaceId, writeShown]);
}
