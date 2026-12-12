import { duplicateDatabaseRowPage, readDatabaseRowPage } from "@/databaseRowPageApi";
import { databaseRowPageErrorCodes, type DatabaseRowPageActionInput } from "@/databaseRowPageWire.generated";
import type { Session } from "@/types";
import { errorField } from "@/lib/errorField";
import { keptSentFor } from "./keptSentFor";
import { sentUntilAnswered } from "./unansweredRequests";

// How many times a row action met its row changed since it was read is read and sent again, as a row's kept trash or
// move is (rowTrashKept.ts, rowMoveKept.ts).
const ROW_CHANGED_TRIES = 3;

/** A row's revision as the server holds it once what this device wrote of the row went (keptSentFor). */
export async function rowRevisionAfterKeptWrites(session: Session, rowId: string, signal?: AbortSignal) {
  const read = () => readDatabaseRowPage(session, rowId, { limit: 1, signal });
  const first = await read();
  return (await keptSentFor(session, first.row.containerPageId) ? await read() : first).row.authorityRevision;
}

/**
 * A row action a person pressed — a copy, the trash or back out of it, a
 * favorite, an archive, a lock, a move's preview — sent on the row's revision
 * as read (`input`), and, refused because the row changed between that read
 * and the send (this device's own write to it landing just then, or another
 * person's), read again (`readAgain`) and sent again under the same request
 * ID, as a row's kept trash or move is: the action is on the row as the
 * server holds it. A refused request made nothing, so its ID goes again — a
 * copy's ID, which the copy drawn at the press stands under, comes from it
 * (2026-12-01: of two ⌘D pressed on a row just made while its save was on
 * its way, the first copy showed, was refused as the row changed, and went).
 * `resent` hears each input sent again.
 */
export async function sentOnRowAsRead<Input extends { expectedAuthorityRevision: number }, Result>(send: (input: Input) => Promise<Result>,
  input: Input, readAgain: () => Promise<number | null>, options: { signal?: AbortSignal; resent?: (input: Input) => void } = {}) {
  for (let tries = 1, sent = input; ; tries += 1) {
    try {
      return await send(sent);
    } catch (error) {
      if (errorField(error, "code") !== databaseRowPageErrorCodes.conflict || tries >= ROW_CHANGED_TRIES || options.signal?.aborted) throw error;
      const revision = await readAgain();
      if (revision === null) throw error;
      sent = { ...input, expectedAuthorityRevision: revision };
      options.resent?.(sent);
    }
  }
}

/**
 * A person's copy of a row (⌘D, a menu's "복제", a row page's, a wiki page's), sent as sentOnRowAsRead says; one whose
 * answer never came goes again as it went once the server may answer, which answers the copy it made (sentUntilAnswered).
 */
export function duplicateRowAsRead(session: Session, rowId: string, input: DatabaseRowPageActionInput, signal?: AbortSignal,
  readAgain: () => Promise<number | null> = () => rowRevisionAfterKeptWrites(session, rowId, signal)) {
  return sentOnRowAsRead((sent) => sentUntilAnswered(() => duplicateDatabaseRowPage(session, rowId, sent, signal), signal), input, readAgain,
    { signal });
}
