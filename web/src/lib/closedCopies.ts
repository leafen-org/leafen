import { request } from "@/apiTransport";
import type { Session } from "@/types";
import { copiesLetGoElsewhere, serverWasRestored } from "./dataEpoch";
import { localFirstProductCache } from "./localFirstProductCache";
import { evictCachedWorkspaceFiles, keptWorkspaceFileIds } from "./offlineFiles";
import { keptChangesMayHaveMoved, pagesWhoseTextWaits } from "./pageTextBehindKeptChanges";
import { onServerAnswersAgain, serverAway } from "./serverAnswers";
import { serverIdentity } from "./serverOrigin";
import { afterStart } from "./startSettled";
import { followAccess } from "./workspaceChangeCheck";
import { forgetYgoRecoveryPage, listYgoRecoveryPages, listYgoRecoveryUnsentPages } from "./ygoRecoveryLog";

// What this device keeps of the pages the person read goes from it once those
// pages are closed to them, though they never open them again: a copy went
// only as its page was opened and refused, so one taken away and left alone
// stayed, its words and the pictures of its comments even then. While it is
// connected the device asks the server which of its copies are closed — as
// the app starts, as the server answers it again, and as the person's access
// may have changed — and only what the server names goes, a list without a
// page saying nothing of it (lists hold some of the pages alone). Away from
// the server nothing can be known, so nothing goes till it is back.
//
// What the person wrote on such a page that the server hasn't stays, with the
// page's copy, for the notice that gives it back to them (pageGoneNotice.ts),
// and nothing goes while a restored server's question waits, which gives what
// they wrote from these copies (ServerRestoredDialog).

const MAX_ASKED = 100;
// Accesses change in runs, and a device may keep thousands of pages: the
// requests of one asking go a while apart, and one asking after another.
const SETTLE_MS = 1_000;
const BETWEEN_REQUESTS_MS = 500;
const BETWEEN_ASKINGS_MS = 10_000;
const OUTBOX_READS = 5;

type ClosedCopies = { pageIds: string[]; pagesByDatabases: string[]; fileIds: string[] };

const pause = (ms: number) => new Promise<void>((resolve) => { window.setTimeout(resolve, ms); });
const mayAsk = (userId: string) => !serverAway() && !serverWasRestored(userId) && !copiesLetGoElsewhere(userId);

/** The pages with changes made here that the server may not have; null when that can't be known now. */
async function pagesUnsent(userId: string): Promise<ReadonlySet<string> | null> {
  for (let read = 0; read < OUTBOX_READS; read += 1) {
    const waiting = await pagesWhoseTextWaits();
    if (waiting !== "every") return new Set([...waiting, ...(await listYgoRecoveryUnsentPages(userId)).map(({ pageId }) => pageId)]);
    if (!await keptChangesMayHaveMoved()) return null;
  }
  return null;
}

async function letGo(userId: string, closed: ClosedCopies, words: ReadonlySet<string>) {
  if (closed.fileIds.length) await evictCachedWorkspaceFiles(closed.fileIds, userId);
  // One read by a database shared alone keeps the copy of that reading, which has no words of the page.
  const pageIds = [...closed.pageIds, ...closed.pagesByDatabases.filter((pageId) => words.has(pageId))];
  if (!pageIds.length) return;
  const unsent = await pagesUnsent(userId);
  if (!unsent || serverWasRestored(userId)) return;
  for (const pageId of pageIds) {
    if (unsent.has(pageId)) continue;
    await localFirstProductCache.graph.forgetCopy({ key: pageId, principalId: userId, serverKey: serverIdentity() });
    await forgetYgoRecoveryPage(userId, pageId, { unlessUnsent: true });
  }
}

async function askOnce(session: Session, stopped: () => boolean) {
  const userId = session.user.id;
  if (!mayAsk(userId)) return;
  const words = new Set(await listYgoRecoveryPages(userId));
  const pages = [...new Set([...await localFirstProductCache.graph.keptPageIds(userId), ...words])];
  const files = await keptWorkspaceFileIds(userId);
  for (let from = 0; from < Math.max(pages.length, files.length); from += MAX_ASKED) {
    if (from) await pause(BETWEEN_REQUESTS_MS);
    if (stopped() || !mayAsk(userId)) return;
    const closed = await request<ClosedCopies>("/closed-copies", {
      method: "POST",
      body: JSON.stringify({ pageIds: pages.slice(from, from + MAX_ASKED), fileIds: files.slice(from, from + MAX_ASKED) }),
    }, session);
    // The server was found restored meanwhile: its answer is of other pages than these copies are.
    if (stopped() || !mayAsk(userId)) return;
    await letGo(userId, closed, words);
  }
}

// One tab asks at a time, each in its turn: what one heard changed another may not have.
async function ask(session: Session, stopped: () => boolean): Promise<void> {
  const locks = globalThis.navigator?.locks;
  const once = () => askOnce(session, stopped);
  if (typeof locks?.request !== "function") return once();
  await locks.request(`leafen-closed-copies:${session.user.id}`, once);
}

const followers = new Map<string, { count: number; session: Session; ask: () => void; stop: () => void }>();

/** Asks again which of the person's copies are closed, as when a page was just refused them. */
export function askClosedCopies(userId: string) {
  followers.get(userId)?.ask();
}

/** Lets go of the copies here of what is closed to the person, while a screen of theirs is open; returns what stops it. */
export function followClosedCopies(session: Session): () => void {
  const userId = session.user.id;
  let following = followers.get(userId);
  if (following) {
    following.count += 1;
    following.session = session;
  } else {
    let timer = 0, asking = false, again = false, lastEnd = 0, over = false;
    const askSoon = () => {
      if (over) return;
      if (asking) again = true;
      else if (!timer) timer = window.setTimeout(run, Math.max(SETTLE_MS, lastEnd ? lastEnd + BETWEEN_ASKINGS_MS - Date.now() : 0));
    };
    const run = () => {
      timer = 0;
      asking = true;
      // What couldn't be read or answered is asked about the next time.
      void ask(followers.get(userId)?.session ?? session, () => over).catch(() => undefined).finally(() => {
        asking = false;
        lastEnd = Date.now();
        if (again) { again = false; askSoon(); }
      });
    };
    const stops = [followAccess(askSoon), onServerAnswersAgain(askSoon)];
    window.addEventListener("online", askSoon);
    following = {
      count: 1, session, ask: askSoon,
      stop: () => {
        over = true;
        window.clearTimeout(timer);
        window.removeEventListener("online", askSoon);
        for (const stop of stops) stop();
      },
    };
    followers.set(userId, following);
    afterStart(askSoon);
  }
  let stopped = false;
  return () => {
    const current = followers.get(userId);
    if (stopped || !current) return;
    stopped = true;
    current.count -= 1;
    if (current.count > 0) return;
    current.stop();
    followers.delete(userId);
  };
}
