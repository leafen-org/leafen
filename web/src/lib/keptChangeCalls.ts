import type { GraphMutationRouteCall } from "@/contentGraphWire.generated";
import { databaseRowPageOperations as rowRoutes, type DatabaseRowPageActionInput, type DatabaseRowPageArchiveInput,
  type DatabaseRowPageLockInput, type DatabaseRowPagePresentationInput, type DatabaseRowPageValuesInput } from "@/databaseRowPageWire.generated";
import { databaseToolbarConfigOperations, type DatabaseMyTaskDoneInput } from "@/databaseToolbarConfigWire.generated";
import { formActions, formOperations, type FormConfigureRequest } from "@/formWire.generated";
import type { NativeGraphMutation } from "./nativePageLaneEntries";
import { madeSince } from "./pageStateMade";
import type { NativeRowArchive, NativeRowLock } from "./rowStateEntry";

// What only a route of its own takes of a page's kept changes — rows going
// to the trash or out of it, a row's icon, cover or style, its archive or lock, a
// task's status, a date taken back, a row's copy and its move, a form as its builder saves it —
// as the requests it goes by, for its turn among the page's changes as the
// page goes (nativeLeavingTogether.ts): each under the kept change's own ID,
// and on the row as the server holds it (asHeld), there being no time to read
// it. Sent by itself each goes as its own module sends it (keptChangeRoutes.ts).

const route = ({ method, path }: { method: string; path: string }, names: Record<string, string>, body: object): GraphMutationRouteCall => ({
  method, path: Object.entries(names).reduce((filled, [name, id]) => filled.replace(`{${name}}`, encodeURIComponent(id)), path), body,
});

/**
 * A row's kept archive, or its lock, as its route takes it, now: under the
 * kept change's ID, which the server takes once, and over no change of the
 * same made after it — it says how long ago it was pressed (pageStateMade.ts)
 * and no revision, so nothing is read first.
 */
export function keptRowArchiveInput({ archived, ...pressed }: NativeRowArchive, mutationId: string): DatabaseRowPageArchiveInput {
  return { archived, mutationId, expectedAuthorityRevision: 0, ...madeSince(pressed) };
}
export function keptRowLockInput({ locked, ...pressed }: NativeRowLock, mutationId: string): DatabaseRowPageLockInput {
  return { locked, mutationId, expectedAuthorityRevision: 0, ...madeSince(pressed) };
}

/** The requests a kept change goes by on a route of its own, in order; null for one the content or the row's values route takes, or that is read first. */
export function keptChangeCalls(change: NativeGraphMutation): GraphMutationRouteCall[] | null {
  const { mutationId, pageId, operations, rowTrash, rowValues, rowCopy, rowMove, formSave } = change;
  if (operations.length > 0) return null;
  const held = { requestId: mutationId, expectedAuthorityRevision: 0, asHeld: true } satisfies DatabaseRowPageActionInput;
  if (rowTrash) {
    const to = rowTrash.trash ? rowRoutes.trash : rowRoutes.restore;
    return rowTrash.rowIds.map((rowId) => route(to, { rowId }, { ...held, ...madeSince(rowTrash) }));
  }
  if (rowCopy) {
    const { rowId, position } = rowCopy;
    return [route(rowRoutes.duplicate, { rowId }, { ...held, ...(position ? { position } : {}) } satisfies DatabaseRowPageActionInput)];
  }
  if (rowMove) return [route(rowRoutes.move, { rowId: rowMove.rowId }, { ...held, ...madeSince(rowMove), ...rowMove.target } satisfies DatabaseRowPageActionInput)];
  if (formSave) return [route(formOperations.configure, {}, { ...formSave, mutationId, pageId, action: formActions.configure } satisfies FormConfigureRequest)];
  if (!rowValues) return null;
  const { rowId, input, presentation, taskStatus, archive, lock } = rowValues;
  if (archive) return [route(rowRoutes.archive, { rowId }, keptRowArchiveInput(archive, mutationId))];
  if (lock) return [route(rowRoutes.lock, { rowId }, keptRowLockInput(lock, mutationId))];
  if (presentation) {
    return [route(rowRoutes.presentation, { rowId }, { ...presentation, mutationId, expectedAuthorityRevision: 0, asHeld: true } satisfies DatabaseRowPagePresentationInput)];
  }
  if (taskStatus) {
    const { workspaceId, done, group, statusName } = taskStatus;
    return [route(databaseToolbarConfigOperations.myTaskDone, { workspaceId, rowId }, { done, requestId: mutationId, ...(group ? { group } : {}),
      ...(statusName ? { statusName } : {}) } satisfies DatabaseMyTaskDoneInput)];
  }
  if (input?.restoreDateCommand) return [route(rowRoutes.writeValues, { rowId }, { ...input, mutationId } satisfies DatabaseRowPageValuesInput)];
  return null;
}

/** The rows a kept change of a route of its own is of, its copy's too; none for one of another route. */
export function rowsOfKeptCall({ rowTrash, rowValues, rowCopy, rowMove }: NativeGraphMutation): string[] {
  return [...rowTrash?.rowIds ?? [], ...(rowTrash?.drawn ?? []).map(({ id }) => id), ...(rowValues ? [rowValues.rowId] : []),
    ...(rowCopy ? [rowCopy.rowId, ...rowCopy.drawn.map(({ id }) => id)] : []), ...(rowMove ? [rowMove.rowId] : [])];
}
