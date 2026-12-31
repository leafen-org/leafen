import { useMemo, useRef } from "react";
import type { DatabaseRowPageSnapshot, DatabaseRowPageValue } from "@/databaseRowPageWire.generated";
import type { RowDatesAhead } from "@/lib/databaseDateCommandHistory";
import { rowTitleCaretAtEnd } from "@/lib/inlineDatabaseRequests";
import { givenBack, sameCell, valueStepRecorder } from "@/lib/valueSteps";
import type { Session } from "@/types";
import { landingNativeEditorCommand } from "../editor/nativeEditorCommandSteps";
import { dropNativeEditorCommand, nativeEditorCommandIsLatest, recordCommittedNativeEditorCommand } from "../editor/nativeEditorUndoOwner";

/** A value a row page saved: what it held before, what it was given, and how to write either back. */
type RowValueChange = {
  propertyId: string;
  type: string;
  before: DatabaseRowPageValue | undefined;
  after: DatabaseRowPageValue;
  /** Writes it back as no step of its own; whether it was saved. */
  write(value: DatabaseRowPageValue): Promise<boolean>;
  /** The dates its saves moved along a link, taken back with it (rowLinkDates), a save that joined its step's too. */
  dates: RowLinkDates[];
};

/** Dates a save of a relation may move, the server's command for them landing, or none, with its answer: part of the value's own step, whose key it is. */
export type RowLinkDates = RowDatesAhead & { step(forward: boolean): Promise<boolean> };

function rowLinkDates(): RowLinkDates {
  const landing = landingNativeEditorCommand(() => Promise.resolve(true));
  return { key: "", hosted: false, step: landing.step, land: landing.land, fail: landing.fail };
}

/** A saved value's step: `withdraw` takes it out again if the server refuses the save, `dates` land the dates it moved. */
export type RowValueStep = { withdraw(): void; dates?: RowLinkDates };

/**
 * Each value a database's page opened away from its database saves is a
 * step of the page's ⌘Z, as its table's cells and its peek save theirs
 * (lib/valueSteps.ts). ⌘Z
 * writes back what the value held, ⌘⇧Z the value again, each only over
 * the value as its step left it: one changed since stays, which the page
 * says, as a table's cell does. A date's step is the server's command,
 * which takes back the dates it moved with it too
 * (databaseDateCommandHistory); a link to a task it waits on takes back
 * the dates that link moved, the server's command for them its own.
 */
export function useRowPageValueSteps(input: {
  session: Session;
  rowId: string;
  workspaceId: string | undefined;
  /** The row as it shows now, while the page is this row's. */
  shown(): DatabaseRowPageSnapshot | null;
  /** Says a value was changed since its step and left as it is. */
  changedSince(): void;
}) {
  const latest = useRef(input);
  latest.current = input;
  const { rowId, workspaceId } = input, userId = input.session.user.id;
  return useMemo(() => {
    // The row's own history, which its body's editor keeps (Editor.tsx).
    const scope = `${workspaceId}/${rowId}/${userId}`;
    async function restore(changes: readonly RowValueChange[], forward: boolean) {
      const shown = latest.current.shown();
      if (shown?.row.id !== rowId) return false;
      let saved = true;
      for (const change of changes) {
        if (!sameCell(shown.row.values[change.propertyId], forward ? change.before : change.after)) {
          latest.current.changedSince();
          continue;
        }
        const value = givenBack((forward ? change.after : change.before) ?? { type: change.type, value: null });
        const saving = Promise.all([change.write(value), ...(forward ? change.dates : [...change.dates].reverse()).map((dates) => dates.step(forward))]);
        // A title taken back or made again takes the caret to its end.
        if (change.type === "title") requestAnimationFrame(() => rowTitleCaretAtEnd(rowId));
        saved = (await saving).every(Boolean) && saved;
      }
      return saved;
    }
    let last: { key: string; dates: RowLinkDates[] } | null = null;
    const record = valueStepRecorder<RowValueChange>({
      cell: (change) => change.propertyId,
      record: (key, changes) => {
        last = { key, dates: changes[0].dates };
        recordCommittedNativeEditorCommand(scope, key, (forward) => restore(changes, forward));
      },
      isLatest: (key) => nativeEditorCommandIsLatest(scope, key),
      drop: (key) => dropNativeEditorCommand(scope, key),
    });
    /** Notes a save as a step as it shows; what it gives takes the step out again if the server refuses it. */
    return (change: Omit<RowValueChange, "dates">): RowValueStep | undefined => {
      if (!workspaceId || change.type === "date" || sameCell(change.before, change.after)) return undefined;
      const dates = change.type === "relation" ? rowLinkDates() : undefined, own = dates ? [dates] : [];
      const withdraw = record([{ ...change, dates: own }]);
      if (dates && last) {
        // Picked right after another, it joined that one's step.
        if (last.dates !== own) last.dates.push(dates);
        dates.key = last.key;
      }
      return { withdraw, dates };
    };
  }, [rowId, userId, workspaceId]);
}
