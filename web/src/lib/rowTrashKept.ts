import type { GraphRow } from "@/contentGraph";
import { readDatabaseRowPage, restoreDatabaseRowPage, trashDatabaseRowPage } from "@/databaseRowPageApi";
import { databaseRowPageErrorCodes } from "@/databaseRowPageWire.generated";
import { contentGraphOutboxOf } from "./contentGraphSend";
import { newId } from "./ids";
import { whenKeptChangeWent } from "./keptChangeWent";
import { keptChangeRoutes } from "./keptChangeRoutes";
import type { NativeRowTrash } from "./nativePageLaneEntries";
import { graphWriteWaitsForServer } from "./nativePageMutationFailure";
import { pageLeaving } from "./pageLeaving";
import { changeMadeNow, madeSince } from "./pageStateMade";
import { pageRowMadeOn, rowsMakingAhead } from "./rowMadeHere";
import { sendToRowOrPageNow } from "./rowPageNow";
import { noteRowsBackHere, noteRowsTrashedHere } from "./rowsTrashedHere";
import { sendTypedRowValuesNow } from "./rowValuesTyped";
import type { Session } from "@/types";
import { workspaceSearchErrorCodes } from "@/workspaceSearchWire.generated";
import { errorField } from "@/lib/errorField";

// Database rows going to the trash, or out of it, wherever the press was —
// a row's menu or Del, a step of ⌘Z, a sidebar view's row, a row page's own
// menu, a task's, a copy taken back — go to the server this one way: kept in
// the outbox as a change of the page holding their database, behind the
// changes kept before it (the row's making among them), and sent by the
// rows' own route in turn. Whether a send that failed waits for the server
// or was refused is the outbox's one rule (graphWriteWaitsForServer): one the
// server can't be reached for stays on the device, the rows shown so, and
// goes once it can (2026-11-25: sent straight to the server, a row sent to
// the trash while it was out of reach came back 7 ms after the press, and ⌘Z
// of a row made took a server out of reach for the row changed elsewhere).

/** Where rows going to or out of the trash are kept: the page holding their database, and the rows as drawn there. */
export type RowTrashPlace = { pageId?: string | null; drawn?: readonly GraphRow[] };

/**
 * Sends rows to the trash, or out of it (`trash` false): "sent" once the
 * server has them so, "kept" while the server is out of reach — on the
 * device until it can take it. Refused, it throws, and it is gone. Kept, it
 * shows so on every copy of the page this device draws (rowTrashShown): the
 * rows, and those `drawn` with them, gone, or back as drawn. It is handed
 * to the outbox as it is called, behind what was made before it: the values
 * typed in the rows and held still, sent now — after the trash, a name typed
 * just before was refused, the row in the trash, and ⌘Z brought the row back
 * without it — and the making of a row made or copied here, on the page that
 * went to. Without an outbox it goes at once. The lists that name the rows
 * by themselves show them gone from the press, and back once the server has
 * them back, which they ask it for once it has answered for the trash, one
 * kept for it till then too (rowsTrashedHere.ts).
 */
export async function sendRowTrash(session: Session, rowIds: readonly string[], trash: boolean, place: RowTrashPlace = {}): Promise<"sent" | "kept"> {
  const answered = trash ? noteRowsTrashedHere(rowIds) : () => {};
  try {
    const { sent, went } = await sendRowTrashNow(session, rowIds, trash, place);
    if (!trash) noteRowsBackHere(rowIds);
    // Refused at last, some of the rows may have gone: the server says of each.
    void went.then(answered, answered);
    return sent;
  } catch (error) {
    if (trash) noteRowsBackHere(rowIds);
    throw error;
  }
}

/** `went`: once the server has answered for the rows, those kept for it too. */
async function sendRowTrashNow(session: Session, rowIds: readonly string[], trash: boolean, place: RowTrashPlace):
  Promise<{ sent: "sent" | "kept"; went: Promise<unknown> }> {
  const mutationId = newId();
  const rowTrash: NativeRowTrash = { rowIds: [...rowIds], trash, ...(place.drawn?.length ? { drawn: [...place.drawn] } : {}),
    ...changeMadeNow(rowIds, mutationId) };
  const pageId = rowIds.map(pageRowMadeOn).find(Boolean) ?? place.pageId ?? rowIds[0];
  sendTypedRowValuesNow(pageId, rowIds);
  const ahead = rowsMakingAhead(rowIds);
  if (ahead) await ahead;
  const outbox = contentGraphOutboxOf(session);
  if (!outbox || !pageId) {
    await sendKeptRowTrash(session, { mutationId, rowTrash });
    return { sent: "sent", went: Promise.resolve() };
  }
  const delivery = await outbox.admitAndSendGraph({ mutationId, operations: [], pageId, rowTrash });
  return delivery.state === "kept" ? { sent: "kept", went: whenKeptChangeWent(outbox, pageId, mutationId) } : { sent: "sent", went: Promise.resolve() };
}

// How many times a row met changed since it was read is read and sent again.
const ROW_CHANGED_TRIES = 3;
// How many of a change's rows go at once.
const ROWS_AT_ONCE = 4;

/** A refusal for the row having changed since it was read: moved to the trash or out of it, or written, meanwhile. */
function rowChangedMeanwhile(error: unknown) {
  const code = errorField(error, "code");
  return code === databaseRowPageErrorCodes.conflict || code === databaseRowPageErrorCodes.inTrash;
}

/**
 * A change's rows as they may go: those under no other of them, several at
 * once, then those under one, which go with it, in turn; all in turn where
 * their places aren't known (`drawn`).
 */
function rowsInTurns({ rowIds, drawn }: NativeRowTrash) {
  const parents = new Map(drawn?.map(({ id, subitemParentId }) => [id, subitemParentId ?? null])), named = new Set(rowIds);
  const alone = rowIds.filter((rowId) => {
    if (!parents.has(rowId)) return false;
    for (let above = parents.get(rowId), deep = 0; above; above = parents.get(above), deep += 1) if (named.has(above) || deep > parents.size) return false;
    return true;
  });
  const apart = new Set(alone);
  return { alone, inTurn: rowIds.filter((rowId) => !apart.has(rowId)) };
}

/**
 * Sends kept rows to the trash or out of it (the outbox's route for them),
 * each as the server holds it now: read first, one already where it goes —
 * by a send whose answer was lost to a reload, a closed tab or the network,
 * or with the row above it — is left; one changed between the read and the
 * send is read and sent again; one the server doesn't have is left too, going
 * to the trash. Each goes under the kept change's own ID. Refused, it
 * throws; a row whose trash was changed elsewhere after the press
 * (pageStateMade.ts) stays as that left it, and the rest go before it says so. As the page goes there is no time to
 * read: every row goes at once, as the server holds it (asHeld), which
 * leaves one already where it goes as the read would (2026-11-27: three rows
 * sent to the trash and the tab closed at once reached the server only once
 * Leafen was opened again, each row's read never answered). Of several
 * rows, each goes so too, several at once, and is read only once it wasn't
 * taken: a paste of 120 rows taken back read and sent them one at a time,
 * and on a slow network they left the server over half a minute, with
 * whatever was changed next waiting behind them.
 */
export async function sendKeptRowTrash(session: Session, input: { mutationId: string; rowTrash: NativeRowTrash }, signal?: AbortSignal) {
  const { mutationId, rowTrash: { rowIds, trash } } = input;
  const send = trash ? trashDatabaseRowPage : restoreDatabaseRowPage;
  if (pageLeaving()) {
    await Promise.all(rowIds.map((rowId) => send(session, rowId, { requestId: mutationId, expectedAuthorityRevision: 0, asHeld: true, ...madeSince(input.rowTrash) }, signal)));
    return { rowIds: [...rowIds], trash };
  }
  let changedSince: unknown;
  const sendRow = async (rowId: string, asHeld: boolean) => {
    for (let tries = 1; ; tries += 1) {
      try {
        if (asHeld && tries === 1) {
          await send(session, rowId, { requestId: mutationId, expectedAuthorityRevision: 0, asHeld: true, ...madeSince(input.rowTrash) }, signal);
          break;
        }
        const read = await sendToRowOrPageNow(session, rowId, { inTrash: trash }, { ...input.rowTrash, mutationId },
          () => readDatabaseRowPage(session, rowId, { limit: 1, signal }), signal);
        // Out of its database since, it went as the page it is now.
        if (!("row" in read)) break;
        const { row } = read;
        if ((row.trashedAt !== "") === trash) break;
        await send(session, rowId, { requestId: mutationId, expectedAuthorityRevision: row.authorityRevision, ...madeSince(input.rowTrash) }, signal);
        break;
      } catch (error) {
        const code = errorField(error, "code");
        if (asHeld && tries === 1 && code !== workspaceSearchErrorCodes.pageTrashChanged && !signal?.aborted && !graphWriteWaitsForServer(error)) continue;
        // One the server doesn't have — a copy whose making it refused, or never made — has nothing to send to the trash.
        if (trash && code === databaseRowPageErrorCodes.notFound) break;
        if (code === workspaceSearchErrorCodes.pageTrashChanged) {
          changedSince ??= error;
          break;
        }
        if (!rowChangedMeanwhile(error) || tries >= ROW_CHANGED_TRIES || signal?.aborted) throw error;
      }
    }
  };
  const { alone, inTurn } = rowsInTurns(input.rowTrash);
  const several = rowIds.length > 1, refused: unknown[] = [];
  // The first refused stops the rest, as in turn, once those on their way are answered.
  await Promise.all(Array.from({ length: Math.min(ROWS_AT_ONCE, alone.length) }, async () => {
    for (let rowId = alone.shift(); rowId && !refused.length; rowId = alone.shift()) await sendRow(rowId, several).catch((error: unknown) => refused.push(error));
  }));
  if (refused.length) throw refused[0];
  for (const rowId of inTurn) await sendRow(rowId, several);
  if (changedSince) throw changedSince;
  return { rowIds: [...rowIds], trash };
}

// At hand for the outbox as the page goes (keptChangeRoutes.ts).
keptChangeRoutes.rowTrash = sendKeptRowTrash;
