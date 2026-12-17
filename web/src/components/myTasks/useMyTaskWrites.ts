import { useCallback, useRef, type RefObject } from "react";
import type { GraphRow } from "@/contentGraph";
import type { DatabaseRowPageValue } from "@/databaseRowPageWire.generated";
import type { DatabaseMyTask, DatabaseMyTaskSource } from "@/databaseToolbarConfigWire.generated";
import { newId } from "@/lib/ids";
import { sendRowValues, sendTaskStatus } from "@/lib/rowValuesKept";
import { holdRowTypedIn } from "@/lib/rowTypedIn";
import { holdTypedRowValue } from "@/lib/rowValuesTyped";
import { TYPED_VALUE_MS, typingRun } from "@/lib/valueSteps";
import type { Session } from "@/types";
import { dueOf, dueValue, dueWritten, sameDue, taskWithDue } from "./myTaskDue";
import { DUE, groupOfOption, nameOfOption, STATUS, statusChanges, statusOptionOf, statusWrite, TITLE } from "./myTaskRows";
import type { MyTasksStep, useMyTasksUndo } from "./useMyTasksUndo";
import type { useTaskEditsShownAtOnce } from "./useTaskEditsShownAtOnce";

type ShownEdits = ReturnType<typeof useTaskEditsShownAtOnce>;

/** Steps made by one press, taken back and made again as one. */
export const stepsTogether = (steps: readonly MyTasksStep[]): MyTasksStep => ({
  back: () => { for (const step of steps) step.back(); },
  again: () => { for (const step of steps) step.again(); },
});

/**
 * What a change in "내 작업" writes: a task's name, status and due date, each
 * to its own property in the task's own database, shown at once and sent
 * behind (useTaskEditsShownAtOnce). The status goes as its option, its
 * group's first for a group's own. Each change is told from the task as it
 * shows, a change of this device's not yet read back included.
 */
export function useMyTaskWrites({ session, workspaceId, sources, tasks, rows, shownEdits, writeShown, recordStep }: {
  session: Session; workspaceId: string; sources: readonly DatabaseMyTaskSource[];
  /** The tasks as read, and their rows as drawn. */
  tasks: RefObject<ReadonlyMap<string, DatabaseMyTask>>;
  rows: RefObject<readonly GraphRow[]>;
  shownEdits: ShownEdits["shown"];
  writeShown: ShownEdits["write"];
  recordStep: ReturnType<typeof useMyTasksUndo>;
}) {
  const latestShown = useRef(shownEdits);
  latestShown.current = shownEdits;
  // A group's own set over a task — its check, a card moved to a group's column — shows at once as the option its own
  // database gives it there, its group's first (myTaskStatus.optionIn): checked off, a task stood under its
  // database's first "완료" option, not the first of all its sources'.
  const ownOption = useCallback((dataSourceId: string, option: string) => {
    const group = groupOfOption(option);
    const first = nameOfOption(option) ? undefined : sources.find((candidate) => candidate.dataSourceId === dataSourceId)?.statusOptions
      ?.find((candidate) => candidate.group === group);
    return first ? `${group}|${first.name}` : option;
  }, [sources]);
  // `typed`: its name typed into its cell, which goes as a database's typed values do (rowValuesTyped.ts). Gives the step it makes, none for a row that changes nothing.
  const writeTask = useCallback((row: GraphRow, typed = false): MyTasksStep | null => {
    const read = tasks.current.get(row.id);
    if (!read) return null;
    const showing = latestShown.current.get(row.id)?.values ?? {};
    const titled: DatabaseMyTask = { ...read, ...(showing[TITLE] ? { title: String(showing[TITLE].value ?? "") } : {}) };
    const task = showing[DUE] ? taskWithDue(titled, dueValue(showing[DUE].value)) : titled;
    // Each write kept in the outbox behind the task's making, on the page holding its database (rowValuesKept.ts).
    const writes: Array<() => Promise<unknown>> = [], source = sources.find(({ dataSourceId }) => dataSourceId === read.dataSourceId), holder = source?.pageId;
    const shown: GraphRow["values"] = {};
    // The status goes as the option itself, so ⌘Z puts back the one the task
    // had, not its group's first (useMyTasksUndo; a check's group's own goes as ownOption says).
    const asked = row.values[STATUS]?.value;
    const status = typeof showing[STATUS]?.value === "string" ? showing[STATUS].value : statusOptionOf(read);
    if (typeof asked === "string" && statusChanges(asked, status)) {
      const written = ownOption(read.dataSourceId, asked);
      const input = statusWrite(written, newId(), source);
      shown[STATUS] = { type: "status", value: written };
      writes.push(() => sendTaskStatus(session, workspaceId, task.rowId, input, holder));
    }
    const values: Parameters<typeof sendRowValues>[2]["values"] = {};
    const title = row.values[TITLE]?.value;
    if (typeof title === "string" && title !== task.title && task.titlePropertyId) {
      values[task.titlePropertyId] = { type: "title", value: title };
      shown[TITLE] = row.values[TITLE];
    }
    // A date cell writes "start", "start/end" or an object with its reminder,
    // deadline or zone; it goes whole, its times on their writer's clock, as a
    // database's own table writes one (myTaskDue.ts) — a reminder alone set
    // changes it too. A row that carries no date cell — a ⌘Z or ⌘⇧Z step's,
    // which carries the cells it changed alone — leaves the task's date as it is.
    const due = DUE in row.values ? dueWritten(row.values[DUE]?.value) : undefined;
    if (due !== undefined && !sameDue(due, dueOf(task)) && task.dueDatePropertyId) {
      values[task.dueDatePropertyId] = { type: "date", value: due };
      shown[DUE] = { type: "date", value: due };
    }
    const titleTyped = typed && holder && task.titlePropertyId && Object.keys(values).length === 1 && values[task.titlePropertyId] ? task.titlePropertyId : "";
    if (titleTyped) {
      // Kept on the device at each key and sent once, as the typing pauses or ends, over the name it was typed on: one
      // save, which the task's database's automations hear once (each key was one, 2026-11-27).
      const value = values[titleTyped] as DatabaseRowPageValue, write = (base: DatabaseRowPageValue | null) => sendRowValues(session, task.rowId,
        { values, ...(base ? { expected: { [titleTyped]: base } } : {}) }, holder).then(() => true);
      writes.push(() => holdTypedRowValue({ rowId: task.rowId, propertyId: titleTyped, value, hostPageId: holder!, before: { type: "title", value: task.title } },
        write).then((saved) => { if (!saved) throw new Error("The task's name wasn't saved."); }));
    } else if (Object.keys(values).length) {
      const mutationId = newId();
      writes.push(() => sendRowValues(session, task.rowId, { mutationId, values }, holder));
    }
    if (!writes.length) return null;
    // What the changed cells showed before, to put back, and them again — the
    // changed cells alone, so a step leaves the task's other values as they
    // are then; the task leaves and comes back with its status, a card
    // moved to another group on a board too, in its place there.
    const before = rows.current.find(({ id }) => id === row.id)?.values ?? {};
    const back: GraphRow = { ...row, values: Object.fromEntries(Object.keys(shown).map((key) => [key, before[key]])) };
    const again: GraphRow = { ...row, values: { ...shown } };
    writeShown(row.id, shown, writes);
    return { back: () => { writeTaskRef.current(back); }, again: () => { writeTaskRef.current(again); } };
  }, [ownOption, rows, session, sources, tasks, workspaceId, writeShown]);
  const writeTaskRef = useRef(writeTask);
  writeTaskRef.current = writeTask;
  // The step of the name being typed, which a key typed on joins.
  const typing = useRef<{ key: string; rowId: string; run: number; at: number; step: MyTasksStep } | null>(null);
  /**
   * Writes the rows a press changed as one step of the page's ⌘Z, put back
   * through this same way. `alongside`: what the press changed besides them —
   * their place in the view — taken back and made again with it. `key` names
   * the step, for another of the same press to join (moveRows).
   */
  const commitRows = useCallback((changed: readonly GraphRow[], { alongside, typed, key }: { alongside?: MyTasksStep; typed?: boolean; key?: string } = {}) => {
    // The task typed in stands where it is till the typing ends (rowTypedIn.ts).
    if (typed && changed.length === 1) holdRowTypedIn(rows.current.find(({ id }) => id === changed[0].id));
    const steps = changed.flatMap((row) => writeTask(row, typed) ?? []);
    if (alongside) steps.push(alongside);
    if (!steps.length) return null;
    // A name typed on is one step, as a database's value is (valueSteps.ts).
    if (typed && steps.length === 1) {
      const last = typing.current, rowId = changed[0].id, run = typingRun(), at = Date.now();
      if (last && last.rowId === rowId && last.run === run && at - last.at < TYPED_VALUE_MS && recordStep.isLatest(last.key)) {
        last.step.again = steps[0].again;
        last.at = at;
        return last.step;
      }
      const step = { ...steps[0], key: `values/${newId()}` };
      typing.current = { key: step.key, rowId, run, at, step };
      recordStep(step);
      return step;
    }
    const step = { ...stepsTogether(steps), ...(key ? { key } : {}) };
    recordStep(step);
    return step;
  }, [recordStep, rows, writeTask]);
  return { ownOption, commitRows };
}
