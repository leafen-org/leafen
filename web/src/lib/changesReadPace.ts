/**
 * When a page reads the changes the room tells of (usePageBodyEditing's
 * follower). At once as a rule: another's edit shows as soon as it is read.
 * While this tab's own changes are being saved the word may be of them,
 * which usually settle first, so it waits a moment; a read refused looks
 * again after a while, doubling up to the most.
 *
 * After a read that brought many rows — a CSV merged into the database, an
 * import or an agent writing in turns — the next one waits a moment for
 * the changes to gather, so each read brings several turns' rows: read at
 * once after every turn, the reads took the slower server's time from the
 * merge itself (2026-12-05: a 20,000-row merge into a 50,000-row table on a
 * NAS-class server, 400 reads of some 50 rows each, about 105 s of requests,
 * and the merge 304–353 s with the table open where it took 241–290 s with
 * none; read so, some 90 reads of 250 rows). It goes once as many rows wait as it
 * would read at most comfortably, by the rows the last read brought for each
 * change: a server that changes faster than the wait still has its changes
 * read as changes, never the whole page again (a read of more than 500 rows'
 * changes is one of the whole graph).
 */

// How long the room's word waits while this tab's own changes are saved.
const OWN_CHANGES_SETTLE_MS = 250;
// A refused read of a page's changes looks again after this, doubling up to the most.
const FOLLOW_REFUSED_MS = 500;
const FOLLOW_REFUSED_MAX_MS = 4_000;
// A read that brought this many rows makes the next wait up to PAUSE_MS, or till WAITING_ROWS rows wait.
const MANY_ROWS = 40;
const PAUSE_MS = 3_000;
const WAITING_ROWS = 250;

const lastReads = new Map<string, { at: number; rows: number; changes: number }>();

/** Notes a read of a page's changes: the rows it brought, over how many of the page's changes. */
export function noteChangesRead(pageId: string, rows: number, changes: number) {
  lastReads.set(pageId, { at: performance.now(), rows, changes: Math.max(1, changes) });
}

/**
 * How long the next read of a page's changes waits, `waiting` changes past
 * what it shows, with `refused` reads refused in a row; `paced` when it
 * waits only for changes to gather, which more changes told of end.
 */
export function changesReadWait(pageId: string, { ownWrites, refused, waiting }: { ownWrites: boolean; refused: number; waiting: number }) {
  const settle = ownWrites ? OWN_CHANGES_SETTLE_MS : 0;
  if (refused) return { ms: Math.max(settle, Math.min(FOLLOW_REFUSED_MAX_MS, FOLLOW_REFUSED_MS * 2 ** (refused - 1))), paced: false };
  const last = lastReads.get(pageId);
  const gathering = last && last.rows >= MANY_ROWS && waiting * last.rows / last.changes < WAITING_ROWS
    ? last.at + PAUSE_MS - performance.now() : 0;
  return gathering > settle ? { ms: gathering, paced: true } : { ms: settle, paced: false };
}
