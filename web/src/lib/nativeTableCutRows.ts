import { api } from "@/api";
import type { GraphRow } from "@/contentGraph";
import { moveDatabaseRowPage, movePageIntoDatabase, readDatabaseRowPage, restoreDatabaseRowPage } from "@/databaseRowPageApi";
import { newId } from "@/lib/ids";
import { commitNativePageMetadata } from "@/lib/nativePageMetadata";
import { sentUntilAnswered } from "@/lib/unansweredRequests";
import type { Session } from "@/types";

// A row or a sub-page cut and pasted among a database's rows
// (nativeTableRowsPasted.ts) is the same page, out of the trash and in its
// place there: a row of this database's stands where it was pasted, one of
// another's leaves that database for this one, and a sub-page leaves its page.
// The database takes on no property for a value it lacks one for, which waits
// for the row's return; its properties are named to the person. Taken back,
// each goes where it was cut from: back among its database's rows where it
// stood, or under its page.

/** A cut page brought in as a row: where it was cut from, and the place it was given here. */
export type CutRowIn = {
  rowId: string;
  /** Its place among the rows of the database it was in (`dataSourceId`) and the item it was under, or the page it was under. */
  from: { dataSourceId: string; position: string; under: string | null } | { parentId: string; teamspaceId: string };
  position: string;
  /** The request that moved it into this database from another, which its way back names. */ movedBy?: string;
};

type Into = { dataSourceId: string; position: string; workspaceId?: string | null };

const revisionOf = async (session: Session, rowId: string) => (await readDatabaseRowPage(session, rowId, { limit: 1 })).row.authorityRevision;

/** Takes a cut page out of the trash and into the database; null for one that is in it no more, pasted or restored since. One of another workspace doesn't come. */
export async function bringCutRowIn(session: Session, rowId: string, { dataSourceId, position, workspaceId }: Into): Promise<{ cut: CutRowIn; left: string[] } | null> {
  const page = await sentUntilAnswered(() => api.readPage(session, rowId));
  if (!page.inTrash) return null;
  if (workspaceId && page.workspaceId !== workspaceId) throw new Error("A page cut in another workspace stays there.");
  if (!page.databaseRow) {
    await commitNativePageMetadata(session, page, { inTrash: false });
    await movePageIntoDatabase(session, rowId, { requestId: newId(), dataSourceId, position });
    return { cut: { rowId, from: { parentId: page.parentId, teamspaceId: page.teamspaceId ?? "" }, position }, left: [] };
  }
  const { row } = await readDatabaseRowPage(session, rowId, { limit: 1 }), from = { dataSourceId: row.dataSourceId, position: row.position, under: row.subitemParentId ?? null };
  await restoreDatabaseRowPage(session, rowId, { requestId: newId(), expectedAuthorityRevision: row.authorityRevision });
  if (row.dataSourceId === dataSourceId) return { cut: { rowId, from, position }, left: [] };
  const target = { targetDataSourceId: dataSourceId, omitMissingProperties: true }, expectedAuthorityRevision = await revisionOf(session, rowId);
  const { droppedProperties = [] } = await moveDatabaseRowPage(session, rowId, { requestId: newId(), expectedAuthorityRevision, ...target, preview: true });
  const movedBy = newId();
  await moveDatabaseRowPage(session, rowId, { requestId: movedBy, expectedAuthorityRevision, ...target, position,
    ...(droppedProperties.length ? { acceptDroppedPropertyIds: droppedProperties.map(({ propertyId }) => propertyId) } : {}) });
  return { cut: { rowId, from, position, movedBy }, left: droppedProperties.map(({ name }) => name) };
}

/** Whether a cut row was another of this database's, which its step only puts back in its place. */
export const cutHere = (cut: CutRowIn, dataSourceId: string) => "dataSourceId" in cut.from && cut.from.dataSourceId === dataSourceId;

/** A cut row of this database's as a write putting it at a place among the others carries it. */
export function cutRowAt({ rowId, from }: CutRowIn, position: string): GraphRow {
  const { dataSourceId, under } = from as Extract<CutRowIn["from"], { dataSourceId: string }>;
  return { id: rowId, dataSourceId, subitemParentId: under, position, values: {} };
}

/** Takes a cut page brought in from elsewhere back where it was cut from, or (`forward`) brings it in again. */
export async function stepCutRowIn(session: Session, cut: CutRowIn, dataSourceId: string, forward: boolean) {
  const { rowId, from, position, movedBy } = cut, into = "dataSourceId" in from;
  if (forward && !into) {
    await movePageIntoDatabase(session, rowId, { requestId: newId(), dataSourceId, position });
    return;
  }
  const expectedAuthorityRevision = await revisionOf(session, rowId), requestId = newId();
  const target = !into ? { leaveDatabase: true, ...(from.parentId ? { targetPageId: from.parentId } : { targetTopLevel: true, targetTeamspaceId: from.teamspaceId }) }
    : { acceptDroppedComingBack: true, ...(forward ? { targetDataSourceId: dataSourceId, position, omitMissingProperties: true }
      : { targetDataSourceId: from.dataSourceId, position: from.position, ...(movedBy ? { undoes: movedBy } : {}) }) };
  await moveDatabaseRowPage(session, rowId, { requestId, expectedAuthorityRevision, ...target });
  if (forward) cut.movedBy = requestId;
}

// Rows sent to the trash from here, as they were drawn, for a paste that brings them back to show them so at the press.
const TRASHED_KEPT = 200;
const trashed = new Map<string, GraphRow>();

/** Keeps how rows sent to the trash were drawn. */
export function keepRowsAsTrashed(rows: readonly GraphRow[]) {
  for (const row of rows) { trashed.delete(row.id); trashed.set(row.id, row); }
  for (const id of trashed.keys()) { if (trashed.size <= TRASHED_KEPT) break; trashed.delete(id); }
}

/** A row sent to the trash from here, as it was drawn then. */
export const rowAsTrashed = (rowId: string) => trashed.get(rowId);
