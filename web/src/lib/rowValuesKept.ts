import { readDatabaseRowPage, setDatabaseRowPageArchive, setDatabaseRowPageLock, setDatabaseRowPagePresentation, writeDatabaseRowPageValues } from "@/databaseRowPageApi";
import { databaseRowPageErrorCodes, type DatabaseRowPageActionResponse, type DatabaseRowPageSnapshot, type DatabaseRowPageValue } from "@/databaseRowPageWire.generated";
import { markMyTaskDone } from "@/databaseToolbarConfigApi";
import type { DatabaseMyTaskResult } from "@/databaseToolbarConfigWire.generated";
import type { Session } from "@/types";
import { contentGraphOutboxOf } from "./contentGraphSend";
import { newId } from "./ids";
import { keptRowArchiveInput, keptRowLockInput } from "./keptChangeCalls";
import { keptChangeRoutes } from "./keptChangeRoutes";
import { keptRowChange, rowPageWithKeptChanges, type KeptRowChange } from "./keptRowChanges";
import { rowPageInPlaceOf } from "./keptRowPage";
import { whenKeptChangeWent } from "./keptChangeWent";
import type { NativeRowValues } from "./nativePageLaneEntries";
import { changeMadeNow } from "./pageStateMade";
import { pageRowMadeOn, rowsMakingAhead } from "./rowMadeHere";
import { isRowValueChanged, rowValueNow } from "./rowTitleSave";
import { sendToRowOrPageNow } from "./rowPageNow";
import { sameTitle, type TitleValue } from "./titleMerge";
import { sendTitleOverBase } from "./typedTitleSend";
import { typedRowChange } from "./typedDraftSender";
import { errorField } from "@/lib/errorField";

// A row's values written through its own page's route — a row page opened
// alone (StandaloneRowPage: a task's side peek in 내 작업, a sidebar row, the
// row at its own address), a sidebar row's name, a task's title, date and
// status in 내 작업, a table title written over the one read, a row page's
// icon, cover and style, its archive and lock — go to the server this one way: kept in the outbox
// as a change of the page holding the row's database,
// behind the changes kept before it (the row's making among them), and sent
// by the row page's route in turn, as the database's own changes are; one on
// its way as the page goes doesn't go ahead of an older one
// (nativePageMutationLeaving.ts). Whether a send that failed waits for the
// server or was refused is the outbox's one rule (graphWriteWaitsForServer)
// (2026-11-25: sent straight to the server, a title typed in a new task's
// side peek while its making waited for the server waited in the tab for the
// row, and a reload took it). A title or a text typed goes so too, under the
// ID its typing was kept under on the device (typedDraftSender.ts), and is
// merged as it goes with the value the server holds then (sendKeptRowValues).

/**
 * A row page's values write as its route takes it; its ID, if given, the
 * kept change's. `overShown`: its `expected` is what its place showed, which
 * may be a render behind what was typed there and sent before, not what its
 * field says it was typed on.
 */
export type RowValuesWrite = NonNullable<NativeRowValues["input"]> & { mutationId?: string; overShown?: boolean };
/** The server's answer to a row's values, with the value written in place of the one typed when it was merged with another (sendKeptRowValues). */
export type RowValuesAnswer = DatabaseRowPageActionResponse & { merged?: Record<string, DatabaseRowPageValue> };
type TaskStatus = NonNullable<NativeRowValues["taskStatus"]>;
type Presentation = NonNullable<NativeRowValues["presentation"]>;

// The words written here and not sent once yet, by their change's ID: the server holds none of them, as it may of
// those sent again, their answer lost or their tab gone before it heard (sendKeptRowValues).
const unsent = new Set<string>();

/**
 * Writes a row's values, kept in the outbox as it is called, so writes made
 * one after another go in that order without waiting on each other's answer:
 * settles with the server's answer, or null once they went after being kept
 * for a server out of reach or behind changes the server hadn't taken yet
 * (whenKeptChangeWent) — meanwhile on the device, the page showing them as
 * written. Refused, it throws, and they are gone. `pageId` is the page
 * holding the row's database; a row made here goes on the page its making
 * went to, behind it, once that went to the outbox. Without an outbox, or a
 * page to keep it on, it goes at once.
 */
export async function sendRowValues(session: Session, rowId: string, write: RowValuesWrite, pageId?: string | null,
  signal?: AbortSignal): Promise<RowValuesAnswer | null> {
  // One value typed and kept on the device goes as the change its record names (typedDraftSender.ts).
  const only = Object.keys(write.values), typed = only.length === 1 && !write.mutationId ? typedRowChange(rowId, only[0]) : undefined;
  const { mutationId = typed?.mutationId ?? newId(), overShown, ...input } = write;
  if (input.expected && !overShown) unsent.add(mutationId);
  const sent = keepRowWrite(session, { rowId, input }, mutationId, pageId, signal) as Promise<RowValuesAnswer | null>;
  typed?.went(sent);
  return sent;
}

/** Sets a task's status as 내 작업 does (markMyTaskDone), kept and sent as a row's values are (sendRowValues). */
export function sendTaskStatus(session: Session, workspaceId: string, rowId: string, input: Omit<TaskStatus, "workspaceId"> & { requestId: string },
  pageId?: string | null): Promise<DatabaseMyTaskResult | null> {
  const { requestId, ...status } = input;
  return keepRowWrite(session, { rowId, taskStatus: { ...status, workspaceId } }, requestId, pageId) as Promise<DatabaseMyTaskResult | null>;
}

/**
 * Gives a row's page an icon, a cover or a style, kept and sent as a row's
 * values are (sendRowValues): written over the row as the server holds it
 * when it goes (sendKeptRowValues), a row made here having no revision to
 * write over before then.
 */
export function sendRowPresentation(session: Session, rowId: string, presentation: Presentation, pageId?: string | null,
  signal?: AbortSignal): Promise<DatabaseRowPageActionResponse | null> {
  return keepRowWrite(session, { rowId, presentation }, newId(), pageId, signal) as Promise<DatabaseRowPageActionResponse | null>;
}

/**
 * Archives a row's page, or brings it back (`archived` false), kept in the
 * outbox as its trash is (rowTrashKept.ts): "sent" once the server has it so,
 * "kept" while the server is out of reach, shown so meanwhile on every copy
 * of its page this device draws (keptRowChanges.ts). Refused, it throws, and
 * it is gone. `pageId` is the page holding the row's database. Sent straight
 * to the server after reading the row, one pressed just before its tab closed
 * was lost, and one pressed with the server out of reach was taken back.
 */
export function sendRowArchive(session: Session, rowId: string, archived: boolean, pageId?: string | null): Promise<"sent" | "kept"> {
  const mutationId = newId();
  return sendRowState(session, { rowId, archive: { archived, by: session.user.id, ...changeMadeNow([rowId], mutationId) } }, mutationId, pageId);
}

/**
 * Locks a row's page for everyone, or a database template's, or unlocks it,
 * kept and sent the same: presses made one after another go in that order,
 * the last one standing, where two sent at once reached the server in either
 * order and the first could stand; and one made with the server out of reach
 * stays, instead of going back to how it was.
 */
export function sendRowLock(session: Session, rowId: string, locked: boolean, pageId?: string | null): Promise<"sent" | "kept"> {
  const mutationId = newId();
  return sendRowState(session, { rowId, lock: { locked, by: session.user.id, ...changeMadeNow([rowId], mutationId) } }, mutationId, pageId);
}

async function sendRowState(session: Session, rowValues: NativeRowValues, mutationId: string, pageId?: string | null): Promise<"sent" | "kept"> {
  const { rowId } = rowValues;
  const ahead = rowsMakingAhead([rowId]);
  if (ahead) await ahead;
  const outbox = contentGraphOutboxOf(session);
  if (!outbox) {
    await sendKeptRowValues(session, { mutationId, rowValues });
    return "sent";
  }
  const delivery = await outbox.admitAndSendGraph({ mutationId, operations: [], pageId: pageRowMadeOn(rowId) ?? pageId ?? rowId, rowValues });
  return delivery.state === "kept" ? "kept" : "sent";
}

async function keepRowWrite(session: Session, rowValues: NativeRowValues, mutationId: string, pageId?: string | null, signal?: AbortSignal) {
  // Handed to the outbox as it is called, behind the making of a row made or copied here.
  const ahead = rowsMakingAhead([rowValues.rowId]);
  if (ahead) await ahead;
  const outbox = contentGraphOutboxOf(session), place = pageRowMadeOn(rowValues.rowId) ?? pageId;
  if (!outbox || !place) return sendKeptRowValues(session, { mutationId, rowValues }, signal);
  const delivery = await outbox.admitAndSendGraph({ mutationId, operations: [], pageId: place, rowValues }, signal)
    .finally(() => unsent.delete(mutationId));
  if (delivery.state === "committed") return delivery.result;
  await whenKeptChangeWent(outbox, place, mutationId);
  return null;
}

/**
 * Sends a row's kept values by its row page's route, or a task's status by
 * 내 작업's (the outbox's routes for them), under the kept change's ID. A
 * title or a text written over the value it was typed on (`expected`) meets
 * the server holding another — saved meanwhile elsewhere, or by this
 * device's own write that went already, a tab killed before it heard — and
 * is merged with it and written again over that one, by the one rule a typed
 * title goes by (typedTitleSend.ts), the answer saying what was written
 * (`merged`); the server holding what was typed already, nothing is written.
 * Sent for the first time, what was typed and what the other typed at one
 * place both stay whole (mergeTitleValues `unsent`).
 */
export function sendKeptRowValues(session: Session, { mutationId, rowValues }: { mutationId: string; rowValues: NativeRowValues },
  signal?: AbortSignal): Promise<unknown> {
  const { rowId, input, taskStatus, presentation, archive, lock } = rowValues, first = unsent.delete(mutationId);
  if (archive) {
    return sendToRowOrPageNow(session, rowId, { isArchived: archive.archived }, { ...archive, mutationId },
      () => setDatabaseRowPageArchive(session, rowId, keptRowArchiveInput(archive, mutationId), signal), signal);
  }
  if (lock) {
    return sendToRowOrPageNow(session, rowId, { isLocked: lock.locked }, { ...lock, mutationId },
      () => setDatabaseRowPageLock(session, rowId, keptRowLockInput(lock, mutationId), signal), signal);
  }
  if (taskStatus) {
    // What it shows here (`shows`) stays here: the server picks the value itself.
    const { workspaceId, done, group, statusName } = taskStatus;
    return markMyTaskDone(session, workspaceId, rowId, { done, group, statusName, requestId: mutationId }, signal);
  }
  if (presentation) return writePresentationAsHeld(session, rowId, { ...presentation, mutationId }, signal);
  const write = (values: NonNullable<NativeRowValues["input"]>, id: string) => writeDatabaseRowPageValues(session, rowId, { ...values, mutationId: id }, signal);
  const only = Object.keys(input?.values ?? {}), propertyId = only[0], typed = input?.values[propertyId], base = input?.expected?.[propertyId];
  const words = typed && rowValueWords(typed), over = base && rowValueWords(base);
  if (!input || only.length !== 1 || !words || !over || Object.keys(input.expected ?? {}).length !== 1 || input.options) {
    return write({ values: {}, ...input }, mutationId);
  }
  let tries = 0;
  const value = (title: TitleValue) => rowValueOf(typed.type, title);
  return sendTitleOverBase<TitleValue, RowValuesAnswer | null>({
    base: over, typed: words, changed: isRowValueChanged, overLast: true, unsent: first,
    readNow: () => rowValueNow(session, rowId, propertyId), titleOf: (now) => now,
    async write(title, now) {
      // Each try after the first goes as a change of its own, the same each time this change is sent again.
      tries += 1;
      const id = tries === 1 ? mutationId : `${mutationId}:${tries}`;
      // The server holding it already, nothing is written; it is shown, when it isn't what was typed.
      if (now && sameTitle(now, title)) return sameTitle(title, words) ? null
        : { rowId, containerPageId: "", authorityRevision: 0, duplicate: true, merged: { [propertyId]: value(title) } };
      const answer: RowValuesAnswer = await write({ values: { [propertyId]: value(title) },
        ...(now === null ? {} : { expected: { [propertyId]: now ? value(now) : base! } }) }, id);
      return tries === 1 ? answer : { ...answer, merged: { [propertyId]: value(title) } };
    },
  });
}

/** A title or a text of these words, as a row holds it. */
export function rowValueOf(type: string, words: TitleValue): DatabaseRowPageValue {
  return { type, value: words.title, ...(words.spans?.length ? { spans: words.spans.map((span) => ({ ...span })) as DatabaseRowPageValue["spans"] } : {}) };
}

/** A title's or a text's words, which a merge takes; none for any other value. */
export function rowValueWords(value: DatabaseRowPageValue | null | undefined): TitleValue | null {
  if (!value || (value.type !== "title" && value.type !== "rich_text") || (value.value !== null && typeof value.value !== "string")) return null;
  return { title: String(value.value ?? ""), ...(value.spans?.length ? { spans: value.spans as TitleValue["spans"] } : {}) };
}

// How many times a look met a row changed since it was read is read and sent again.
const ROW_CHANGED_TRIES = 3;

/**
 * Writes a row page's look, under the kept change's ID, which the server
 * takes once, over the row as it holds it now: read
 * first for its revision, and read and sent again when another change
 * landed between the read and the write — the icon picked last stands (a
 * kept look may go long after the read it was made on).
 */
async function writePresentationAsHeld(session: Session, rowId: string, presentation: Presentation, signal?: AbortSignal) {
  for (let tries = 1; ; tries += 1) {
    const { row } = await readDatabaseRowPage(session, rowId, { limit: 1, signal });
    try {
      return await setDatabaseRowPagePresentation(session, rowId, { ...presentation, expectedAuthorityRevision: row.authorityRevision }, signal);
    } catch (error) {
      const conflict = errorField(error, "code") === databaseRowPageErrorCodes.conflict;
      if (!conflict || tries >= ROW_CHANGED_TRIES || signal?.aborted) throw error;
    }
  }
}

// How long a row page's read, or 내 작업's, waits for the writes kept for its rows: read from
// this device they take a moment, while the store another tab holds may not
// answer at all, the page then shown as the server read it.
const KEPT_READ_WAIT_MS = 300;

/** The writes the outbox keeps for a page that wait for the server, oldest first; none past a moment's wait for them. */
export async function keptWritesOn(session: Session, pageId: string) {
  const outbox = contentGraphOutboxOf(session);
  if (!outbox) return [];
  let timer = 0;
  const writes = await Promise.race([
    outbox.pendingGraphWrites(pageId).catch(() => []),
    new Promise<[]>((resolve) => { timer = window.setTimeout(() => resolve([]), KEPT_READ_WAIT_MS); }),
  ]);
  window.clearTimeout(timer);
  return writes;
}

/** The values and look kept for a row that wait for the server, oldest first (keptRowChanges.ts). */
async function keptChangesOfRow(session: Session, holderPageId: string, rowId: string): Promise<KeptRowChange[]> {
  const place = pageRowMadeOn(rowId) ?? holderPageId;
  if (!place) return [];
  return (await keptWritesOn(session, place)).flatMap(({ rowValues }) => {
    const change = rowValues?.rowId === rowId ? keptRowChange(rowValues) : null;
    return change ? [change] : [];
  });
}

/**
 * A row page's read with what this device wrote of its row and keeps for the
 * server on top — its values typed, its title, its look — as its database's
 * page is drawn with them (snapshotKeptWrites.ts): a row page opened again
 * while they wait showed the server's values.
 */
export async function rowPageWithKept(session: Session, snapshot: DatabaseRowPageSnapshot): Promise<DatabaseRowPageSnapshot> {
  return rowPageWithKeptChanges(snapshot, await keptChangesOfRow(session, snapshot.row.containerPageId, snapshot.row.id));
}

/** A row page read from the server, with what this device keeps of its row on top (rowPageWithKept). */
export function readRowPageWithKept(session: Session, rowId: string, options: Parameters<typeof readDatabaseRowPage>[2]) {
  return readDatabaseRowPage(session, rowId, options).then((snapshot) => rowPageWithKept(session, snapshot));
}

/** A row page's copy here for a read that failed (rowPageInPlaceOf), with what this device keeps of its row on top. */
export async function rowPageInPlaceWithKept(session: Session, rowId: string, error: unknown): Promise<DatabaseRowPageSnapshot | null> {
  const kept = await rowPageInPlaceOf(session, rowId, error);
  return kept && rowPageWithKept(session, kept);
}

// At hand for the outbox as the page goes (keptChangeRoutes.ts).
keptChangeRoutes.rowValues = sendKeptRowValues;
