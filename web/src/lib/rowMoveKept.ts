import { api } from "@/api";
import { moveDatabaseRowPage, readDatabaseRowPage } from "@/databaseRowPageApi";
import { databaseRowPageErrorCodes, type DatabaseRowPageActionResponse } from "@/databaseRowPageWire.generated";
import { LeafenApiError } from "@/apiTransport";
import type { GraphOperation } from "@/contentGraph";
import type { Session } from "@/types";
import { contentGraphOutboxOf } from "./contentGraphSend";
import { newId } from "./ids";
import { keptChangeRoutes } from "./keptChangeRoutes";
import { whenKeptChangeWent } from "./keptChangeWent";
import type { NativeRowMove } from "./nativePageLaneEntries";
import { pageLeaving } from "./pageLeaving";
import { changeMadeNow, madeSince } from "./pageStateMade";
import { pageRowMadeOn, rowsMakingAhead } from "./rowMadeHere";
import { sendTypedRowValuesNow } from "./rowValuesTyped";
import { errorField } from "@/lib/errorField";

// A row's page moved — out under a page or to the top of a place, or into
// another database — goes to the server this one way, as rows going to the
// trash do (rowTrashKept.ts): kept in the outbox as a change of the page
// holding its database, behind the changes kept before it, and sent by the
// row's own move route in turn. Whether a send that failed waits for the
// server or was refused is the outbox's one rule (graphWriteWaitsForServer)
// (2026-11-27: sent straight from the window after reading the row, a row's
// page moved and the page reloaded, its tab reloaded or closed at once was
// left where it was, 2 times in 2 each).

// The request each row went into a database by, taken back or not, for the
// step that takes it back, or makes it again, to name: what the move made in
// the database it leaves then goes with it (database_row_page_move_made.go).
const wentBy = new Map<string, string>();
const ROWS_NAMED = 2_000;
const wentKey = (rowId: string, dataSourceId: string, back: boolean) => `${rowId}\u0000${dataSourceId}\u0000${back}`;

/**
 * How a row's move goes: as a step of a page's history (`step`); kept as a
 * change of `pageId`, the page holding the row's database, a move back as one
 * of the page the row first left, behind the move it takes back; and what it
 * shows of the row on that page's copies until it goes (`shown`).
 */
export type RowMoveSending = { step?: RowMoveStep; pageId?: string | null; shown?: GraphOperation[] };

/** A row's move as a step of a page's history: back out of the database it went to (`back`), or again out of the one it came back to. */
export type RowMoveStep = { from: string; back: boolean };

/** What such a move names: the request that brought the row where it leaves. */
export function rowMoveUndoes(rowId: string, step?: RowMoveStep): Pick<NativeRowMove["target"], "undoes"> {
  const undoes = step && wentBy.get(wentKey(rowId, step.from, !step.back));
  return undoes ? { undoes } : {};
}

function noteWentBy(rowId: string, dataSourceId: string | undefined, requestId: string, step?: RowMoveStep) {
  if (!dataSourceId) return;
  const key = wentKey(rowId, dataSourceId, Boolean(step?.back));
  wentBy.delete(key);
  wentBy.set(key, requestId);
  if (wentBy.size > ROWS_NAMED) wentBy.delete(wentBy.keys().next().value!);
}

/**
 * Moves a row's page as the row's move route takes it (`target`), handed to
 * the outbox as it is called, behind the values typed in it and held still,
 * sent now, and the making of a row made or copied here: settles with the
 * server's answer, or null once it went after being kept for a server out of
 * reach or behind changes the server hadn't taken yet (whenKeptChangeWent).
 * Refused, it throws, and it is gone. Without an outbox it goes at once.
 */
export async function sendRowMove(session: Session, rowId: string, target: NativeRowMove["target"],
  { step, pageId, shown }: RowMoveSending = {}): Promise<DatabaseRowPageActionResponse | null> {
  const mutationId = newId(), rowMove: NativeRowMove = { rowId, target, ...(shown?.length ? { shown } : {}), ...changeMadeNow([rowId], mutationId) };
  // Known from here on: its way back, pressed before the server answered, names it, and goes behind it.
  noteWentBy(rowId, target.targetDataSourceId, mutationId, step);
  const place = pageRowMadeOn(rowId) ?? pageId ?? rowId;
  sendTypedRowValuesNow(place, [rowId]);
  const ahead = rowsMakingAhead([rowId]);
  if (ahead) await ahead;
  const outbox = contentGraphOutboxOf(session);
  if (!outbox) return await sendKeptRowMove(session, { mutationId, rowMove }) as DatabaseRowPageActionResponse | null;
  const delivery = await outbox.admitAndSendGraph({ mutationId, operations: [], pageId: place, rowMove });
  if (delivery.state !== "committed") await whenKeptChangeWent(outbox, place, mutationId);
  return delivery.state === "committed" ? delivery.result as DatabaseRowPageActionResponse | null : null;
}

// How many times a row met changed since it was read is read and sent again.
const ROW_CHANGED_TRIES = 3;

const changedMeanwhile = (error: unknown) => errorField(error, "code") === databaseRowPageErrorCodes.conflict;

/**
 * Whether a row's page is where its move sends it already — by a send whose
 * answer was lost to a reload, a closed tab or the network: a page now, under
 * the page or at the top it was sent to, or a row of the database it was sent to.
 */
async function wentAlready(session: Session, { rowId, target }: NativeRowMove, signal?: AbortSignal) {
  if (target.targetDataSourceId) return false;
  const page = await api.readPage(session, rowId, signal).catch(() => null);
  return Boolean(page && !page.databaseRow && (target.targetTopLevel ? !page.parentId : page.parentId === target.targetPageId));
}

/**
 * Sends a kept move of a row's page (the outbox's route for it) on the row as
 * the server holds it now: read first, one already where it goes is left; one
 * changed between the read and the send is read and sent again, under the
 * kept change's own ID each time: a send refused as changed did nothing. As the page goes there is no time
 * to read: it goes at once as the server holds the row (asHeld), as rows going
 * to the trash do. Refused, it throws, as it is when the row was moved
 * elsewhere after it was pressed (pageStateMade.ts).
 */
export async function sendKeptRowMove(session: Session, input: { mutationId: string; rowMove: NativeRowMove }, signal?: AbortSignal) {
  const { mutationId, rowMove: { rowId, target } } = input;
  if (pageLeaving()) {
    return moveDatabaseRowPage(session, rowId, { requestId: mutationId, expectedAuthorityRevision: 0, asHeld: true, ...madeSince(input.rowMove), ...target }, signal);
  }
  for (let tries = 1; ; tries += 1) {
    let row;
    try {
      ({ row } = await readDatabaseRowPage(session, rowId, { limit: 1, signal }));
    } catch (error) {
      // No row now: a page already where it went is left as it is, and one moved out elsewhere since is said so by its move's route.
      if (!(error instanceof LeafenApiError) || error.status !== 404) throw error;
      if (await wentAlready(session, input.rowMove, signal)) return null;
      if (input.rowMove.at === undefined) throw error;
      return moveDatabaseRowPage(session, rowId, { requestId: mutationId, expectedAuthorityRevision: 0, asHeld: true, ...madeSince(input.rowMove), ...target }, signal);
    }
    if (target.targetDataSourceId && row.dataSourceId === target.targetDataSourceId) return null;
    try {
      return await moveDatabaseRowPage(session, rowId, {
        requestId: mutationId, expectedAuthorityRevision: row.authorityRevision, ...madeSince(input.rowMove), ...target,
      }, signal);
    } catch (error) {
      if (!changedMeanwhile(error) || tries >= ROW_CHANGED_TRIES || signal?.aborted) throw error;
    }
  }
}

// At hand for the outbox as the page goes (keptChangeRoutes.ts).
keptChangeRoutes.rowMove = sendKeptRowMove;
