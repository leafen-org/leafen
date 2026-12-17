import type { GraphRow } from "@/contentGraph";
import { duplicateDatabaseRowPage, readDatabaseRowPage } from "@/databaseRowPageApi";
import type { Session } from "@/types";
import { contentGraphOutboxOf } from "./contentGraphSend";
import { copiesAnswered, copiesKept } from "./copiesOnTheirWay";
import { keptChangeRoutes } from "./keptChangeRoutes";
import { hearFromLane, whenKeptChangeWent } from "./keptChangeWent";
import type { NativeRowCopy } from "./nativePageLaneEntries";
import { pageLeaving } from "./pageLeaving";
import { duplicateRowAsRead, sentOnRowAsRead } from "./rowActionAsRead";

// A table's copy of a database item — ⌘D, the selection bar's and a row's or
// card's "복제" — drawn at the press (rowCopiesHere.ts) and made by the
// server behind it, kept in the outbox meanwhile as a change of the page
// holding its database: in its turn, behind the changes kept before it (a
// name typed into the item just before, the item's own making), and what is
// done to the copy next — sent to the trash, written, moved — goes behind it
// (copiesOnTheirWay.ts). Sent straight to the server, the copy and what was
// done to it lived in the tab alone until the server answered, and a reload,
// a closed tab or a killed browser meanwhile took them (a copy sent to the
// trash came back as the page was reloaded).

/**
 * Keeps the copy of `rowId` its press drew (`drawn`, the item's copy and its
 * sub-items'), as the server names it for `requestId` (`copyId`), on
 * `pageId`'s lane, and sends it in its turn: handed to the outbox as it is
 * called, so what is done after the call goes behind it, what is done to the
 * copy too (copiesKept). Settles with the copy's ID once the server made it;
 * refused, it throws. Without an outbox it goes at once, until the server
 * answers it.
 */
export function keepRowCopy(session: Session, copy: { rowId: string; copyId: string; requestId: string; position?: string; drawn: GraphRow[] },
  pageId: string): Promise<string> {
  const { rowId, copyId, requestId, position, drawn } = copy;
  const rowCopy: NativeRowCopy = { rowId, ...(position ? { position } : {}), drawn };
  const outbox = contentGraphOutboxOf(session);
  if (!outbox) {
    const revision = async () => (await readDatabaseRowPage(session, rowId, { limit: 1 })).row.authorityRevision;
    return revision().then((expectedAuthorityRevision) => duplicateRowAsRead(session, rowId,
      { requestId, expectedAuthorityRevision, ...(position ? { position } : {}) }, undefined, revision)).then((answer) => answer.rowId);
  }
  const change = { mutationId: requestId, operations: [], pageId, rowCopy };
  const stopHearing = hearFromLane(outbox, requestId, () => copiesAnswered(drawn.map(({ id }) => id)));
  void outbox.keepGraph(change).catch(() => undefined);
  copiesKept(drawn, pageId);
  return (async () => {
    const delivery = await outbox.admitAndSendGraph(change);
    if (delivery.state === "committed") return (delivery.result as { rowId?: string } | null)?.rowId ?? copyId;
    await whenKeptChangeWent(outbox, pageId, requestId);
    return copyId;
  })().finally(stopHearing);
}

/**
 * Sends a kept copy (the outbox's route for it) under the kept change's ID,
 * which the server names the copy by: on the item as the server holds it
 * now, read first — the changes kept before it went already, in their turn —
 * and read and sent again when it changed between. One the server made
 * already, its answer lost to a reload, a closed tab or the network, is
 * answered as made. As the page goes there is no time to read: it goes in its
 * turn among the page's changes, as the server holds the item
 * (nativeLeavingTogether.ts), and stays kept should that not arrive.
 */
export async function sendKeptRowCopy(session: Session, input: { mutationId: string; rowCopy: NativeRowCopy }, signal?: AbortSignal) {
  const { mutationId, rowCopy: { rowId, position } } = input;
  if (pageLeaving()) throw new Error("A row's copy waits for the next opening as the page goes.");
  const revision = async () => (await readDatabaseRowPage(session, rowId, { limit: 1, signal })).row.authorityRevision;
  // Unanswered, it throws: the outbox keeps it and sends it again under the same ID, which the server answers with the copy it made.
  return sentOnRowAsRead((sent) => duplicateDatabaseRowPage(session, rowId, sent, signal),
    { requestId: mutationId, expectedAuthorityRevision: await revision(), ...(position ? { position } : {}) }, revision, { signal });
}

// At hand for the outbox as the page goes (keptChangeRoutes.ts).
keptChangeRoutes.rowCopy = sendKeptRowCopy;
