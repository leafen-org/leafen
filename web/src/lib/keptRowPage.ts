import { LeafenApiError } from "@/apiTransport";
import { databaseRowPageBounds, type DatabaseRowPageSnapshot } from "@/databaseRowPageWire.generated";
import type { Session } from "@/types";
import { localFirstProductCache, type KeptRowPage } from "./localFirstProductCache";
import { writeDownPageAccess } from "./pageAccessWrittenDown";
import { isServerUnreachable } from "./serverReach";
import { serverIdentity } from "./serverOrigin";

/**
 * A database page opened here is kept as any page is (2026-11-11: offline, a
 * row page opened online said it couldn't open while its database page
 * opened): its body as its own copy (useLocalFirstContentGraph), and here the
 * reads that draw the rest — the page itself (its row, properties and what
 * the reader may do), its database's page layout and its verification — each
 * time the server answers one. Without the server the page opens from what
 * was kept, as it was last drawn, and is read again once it answers; a page
 * the server says is gone or not the reader's lets its copy go. Of the body's
 * blocks the page's read keeps the first window only, which says whether
 * there is a body: the body itself shows from its own copy. Any page keeps
 * here too how far it reaches, which its top bar shows beside "공유"
 * (usePageOnlyReader.ts), and the path above it the server named — the
 * database a row page sits in — which its top bar draws (usePagePathsAbove.ts).
 * The copy goes with the page's other copies (recordCacheKeys `rowPage`).
 */

function identity(session: Pick<Session, "user">, rowId: string) {
  return { key: rowId, principalId: session.user.id, serverKey: serverIdentity() };
}

// Whether the copy took them.
const keepReads = (session: Pick<Session, "user">, rowId: string, reads: KeptRowPage) =>
  localFirstProductCache.rowPage.keep(identity(session, rowId), reads).then(() => true, () => false);

/** Keeps these reads of a page as its copy here. */
export function keepRowPageReads(session: Pick<Session, "user">, rowId: string, reads: KeptRowPage): void {
  void keepReads(session, rowId, reads);
}

// Each page's last read in this window, kept a minute beside its copy (rowPageReadLately).
const LATELY_MS = 60_000, LATELY_ROWS = 32;
const lately = new Map<string, { snapshot: DatabaseRowPageSnapshot; at: number }>();
// The row pages read in this window that the server then said are gone or not the reader's.
const takenAway = new Set<string>();
const latelyKey = (session: Pick<Session, "user">, rowId: string) => `${session.user.id}\u0000${serverIdentity()}\u0000${rowId}`;

/**
 * A row page read here within the last minute, which its page opening again
 * draws at once, its own read going at once behind it (StandaloneRowPage), so
 * a page just read opens again at once (read anew each time, it drew 185–195
 * ms after the press on a NAS-class server). Older, it may be behind what
 * changed meanwhile; a page the
 * server refuses lets it go (rowPageInPlaceOf).
 */
export function rowPageReadLately(session: Pick<Session, "user">, rowId: string): DatabaseRowPageSnapshot | null {
  const kept = lately.get(latelyKey(session, rowId));
  return kept && Date.now() - kept.at < LATELY_MS ? kept.snapshot : null;
}

/** Whether a row page opened in this window was taken away since: no link brought the reader to one that isn't there. */
export function rowPageTakenAway(rowId: string): boolean {
  return takenAway.has(rowId);
}

/** Keeps a row page's own read as its copy here, what the reader may do there written down at once until it is kept. */
export function keepRowPage(session: Session, snapshot: DatabaseRowPageSnapshot): void {
  const rowId = snapshot.row.id, key = latelyKey(session, rowId);
  takenAway.delete(rowId);
  lately.delete(key);
  lately.set(key, { snapshot, at: Date.now() });
  for (const old of lately.keys()) if (lately.size > LATELY_ROWS) lately.delete(old);
  writeDownPageAccess(session.user.id, rowId, snapshot.accessRole === "edit" || snapshot.accessRole === "full_access");
  void keepReads(session, rowId, { page: {
    ...snapshot,
    body: snapshot.body.slice(0, databaseRowPageBounds.bodyPageSize),
    hasMore: false,
    nextCursor: null,
  } }).then((kept) => { if (kept) writeDownPageAccess(session.user.id, rowId, null); });
}

/** What the reader may do on a row page, as its copy here says; null when none is kept. */
export async function keptRowPageRole(session: Pick<Session, "user">, rowId: string): Promise<DatabaseRowPageSnapshot["accessRole"] | null> {
  return (await readKeptRowPage(session, rowId))?.page?.accessRole ?? null;
}

/** A page's reads as kept here, or none. */
export function readKeptRowPage(session: Pick<Session, "user">, rowId: string): Promise<KeptRowPage | null> {
  return localFirstProductCache.rowPage.read(identity(session, rowId)).catch(() => null);
}

/**
 * What a row page's failed read leaves to show: its copy here when the server
 * couldn't be reached, else nothing — and a page the server says is gone or
 * not the reader's lets its copy go.
 */
export async function rowPageInPlaceOf(session: Session, rowId: string, error: unknown): Promise<DatabaseRowPageSnapshot | null> {
  if (error instanceof LeafenApiError && (error.status === 403 || error.status === 404)) {
    if (lately.delete(latelyKey(session, rowId))) takenAway.add(rowId);
    writeDownPageAccess(session.user.id, rowId, null);
    void localFirstProductCache.rowPage.drop(identity(session, rowId)).catch(() => undefined);
    return null;
  }
  return isServerUnreachable(error) ? (await readKeptRowPage(session, rowId))?.page ?? null : null;
}
