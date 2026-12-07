/**
 * The pages read here for their databases alone: someone a page is closed to
 * reads the databases of it shared with them on their own, and nothing else
 * of the page (database_share_access.go). What a screen asks of a page itself
 * — its comments, backlinks, sharing, actions, visits and views counted — it
 * doesn't ask of such a page, which isn't theirs to read: a database's own
 * is asked of the database, as its share window's summary is.
 */
const readAlone = new Map<string, readonly string[]>();

/** Notes a page as read: for its databases alone, or not. */
export function notePageRead(page: { id: string; databasesAlone?: readonly string[] }) {
  if (page.databasesAlone?.length) readAlone.set(page.id, page.databasesAlone);
  else readAlone.delete(page.id);
}

/** The databases a page was read for alone, the first the one it is asked about by; none for a page read whole. */
export function pageReadAlone(pageId: string | null | undefined): readonly string[] | undefined {
  return pageId ? readAlone.get(pageId) : undefined;
}

/** Notes the pages of the list shown, as each was read: a page kept on this device for its databases alone opens so again. */
export function notePagesRead(pages: readonly { id: string; databasesAlone?: readonly string[] }[]) {
  for (const page of pages) if (page.databasesAlone?.length || readAlone.has(page.id)) notePageRead(page);
}
