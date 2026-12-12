import { readDatabaseRowPage, setDatabaseRowPageArchive, setDatabaseRowPageLock } from "@/databaseRowPageApi";
import type { Session } from "@/types";
import { sentOnRowAsRead } from "./rowActionAsRead";

/** What a wiki's page menu changes of the page that its wiki's route does not take: its archive and its lock. */
export type WikiPageRowState = { isArchived?: boolean; isLocked?: boolean };

/** Whether a page change asks a wiki's page's archive or lock of it. */
export function asksWikiPageRowState(change: WikiPageRowState) {
  return change.isArchived !== undefined || change.isLocked !== undefined;
}

/**
 * Archives or locks a wiki's page, or takes either back, as the wiki
 * database's page it is: both are kept on its row (database_row_page_archive.go,
 * the row's lock), whose own routes set them with the row's revision read
 * first — read again and sent again when the row changed meanwhile, as a
 * row's menu does (sentOnRowAsRead). The wiki's page route takes its title,
 * icon, place and trash alone: a "보관" or "페이지 잠금" sent there went
 * nowhere, the page saying it was archived while it stayed as it was. One
 * already as asked is left.
 */
export async function sendWikiPageRowState(session: Session, pageId: string, change: WikiPageRowState, signal?: AbortSignal) {
  if (!asksWikiPageRowState(change)) return;
  const read = async () => (await readDatabaseRowPage(session, pageId, { limit: 1, signal })).row;
  let row = await read();
  const readAgain = async () => (row = await read()).authorityRevision;
  if (change.isArchived !== undefined && Boolean(row.archivedAt) !== change.isArchived) {
    const archived = change.isArchived;
    const done = await sentOnRowAsRead((sent) => setDatabaseRowPageArchive(session, pageId, sent, signal),
      { archived, expectedAuthorityRevision: row.authorityRevision }, readAgain, { signal });
    row = { ...row, authorityRevision: done.authorityRevision };
  }
  if (change.isLocked !== undefined && row.locked !== change.isLocked) {
    const locked = change.isLocked;
    await sentOnRowAsRead((sent) => setDatabaseRowPageLock(session, pageId, sent),
      { locked, expectedAuthorityRevision: row.authorityRevision }, readAgain, { signal });
  }
}
