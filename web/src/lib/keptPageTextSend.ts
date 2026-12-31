import * as Y from "yjs";
import { openCopyRoom } from "@/collaboration";
import type { Session } from "@/types";
import { pageNotYetMade } from "./pagesNotYetMade";
import { isServerUnreachable } from "./serverReach";
import { listYgoRecoveryLocalEdits, listYgoRecoveryUnsentPages, noteYgoRecoveryServerHas } from "./ygoRecoveryLog";
import { serverAway } from "./serverAnswers";
import { learnedDataEpoch, serverWasRestored } from "./dataEpoch";
import { withPageClosedEverywhere } from "./pageTextOpenLock";
import { serverLacks } from "./serverTextLacks";
import { DLP_REFUSED_CLOSE_CODE } from "./dlpHeldText";
import { pageGoneAnswer, pageTakesNoEdits, pageTextTaken, tellPageTextGone, tellRefusedBlocks } from "./pageGoneNotice";
import { keptChangesMayHaveMoved, keptChangesTold, pagesWhoseTextWaits } from "./pageTextBehindKeptChanges";

// Page text written on this device that the server may not have goes to it
// once it answers, though no tab has the page open: a tab that wrote a page's
// text while away and was closed before it could send left it only in the
// page's copy here, and everyone else saw the page's new blocks empty until
// the page was opened here again (2026-11-13). A page open in a tab here
// sends its own through its room; the others, among the pages this device
// edited (as sign-out counts them, lib/deviceSignOutData.ts) that the server
// wasn't seen to hold since their last edit here, go one at a time through a
// room of their own that closes once the server holds them. The outbox goes
// first (useNativeSyncStatus.ts), so text reaches the server after its blocks:
// a page whose changes the outbox still keeps — of any app's format, one this
// app leaves for a newer one too — or that the server hasn't made yet keeps its
// text here until they went, and goes as they do (sendOnceChangesWent): an
// outbox sending each change as it is made tells no one it caught up, and a new
// page's center peek closed right after its words were typed left them on this
// device alone, its blocks empty everywhere else, until another page closed
// here. While the outbox can't be read
// (another tab keeps it) every page waits, read again a while, and goes once
// it stayed so (pagesWhoseTextWaits, lib/pageTextBehindKeptChanges.ts); a
// page open in this tab or in another that answers is that tab's to send,
// and one whose text another tab keeps without answering is asked again so,
// and goes once it stayed kept (withPageClosedEverywhere,
// lib/pageTextOpenLock.ts). A page's copy is read only as it goes: each turn
// read and opened every copy the server might lack before asking about any
// page, a page being written in among them, every few seconds while it
// waited (2026-12-10).

const MAX_PAGES_PER_TURN = 20;
// How long a page's room may take to sync, and the waits after it for the
// server to have stored what it took (2026-11-13: some 4 seconds on a
// NAS-class server).
const ROOM_SYNC_WAIT_MS = 20_000;
const STORED_WAITS_MS = [500, 1_500, 3_000, 6_000] as const;

// Opens the page's room with the copy (collaboration.ts, the one owner of
// rooms), so the server takes what it lacks of it, and settles once the room
// synced (true) or it can't (false). A room let go with the sign-in it was
// opened under, or as the server was restored, tells retired: what it took
// is not waited for, and the turn stops.
export function syncThroughRoom(session: Session, pageId: string, document: Y.Doc) {
  return new Promise<{ synced: boolean; refused: boolean; retired: () => boolean; close: () => void }>((resolve) => {
    let settled = false;
    let gone = false;
    let refused = false;
    const room = openCopyRoom(session, pageId, document, () => {
      gone = true;
      settle(false);
    });
    const settle = (synced: boolean) => {
      if (settled) return;
      settled = true;
      window.clearTimeout(timer);
      if (!synced) room.close();
      resolve({ synced, refused, retired: () => gone, close: room.close });
    };
    const timer = window.setTimeout(() => settle(false), ROOM_SYNC_WAIT_MS);
    room.provider.on("sync", (synced: boolean) => { if (synced) settle(true); });
    // A room closed before it synced is tried again at a later turn; one the
    // DLP policy closed for the copy's text, once it is written to again.
    room.provider.on("connection-close", (event: CloseEvent | null) => { refused = event?.code === DLP_REFUSED_CLOSE_CODE; settle(false); });
    room.provider.connect();
  });
}

const wait = (ms: number) => new Promise<void>((resolve) => { window.setTimeout(resolve, ms); });

// Copies this tab couldn't send, by where they stood: the server didn't take
// them (a page in the trash or turned read-only, told of as it is found so,
// pageGoneNotice.ts; one locked, which the page lets go and says once opened)
// or refused to be asked (a page gone for the person, told of alike), or
// that hold something this device can't open, the rest of it sent. They
// aren't tried again from here until written to.
const notTaken = new Map<string, number>();

/** Whether this tab's sending let a page's copy, as it stands at `through`, go untaken: it waits for an edit to it. */
export function copyNotTaken(userId: string, pageId: string, through: number): boolean {
  return notTaken.get(JSON.stringify([userId, pageId])) === through;
}

async function sendPage(session: Session, pageId: string, updates: Uint8Array[], through: number) {
  const userId = session.user.id;
  const copy = Y.mergeUpdates(updates);
  if (!(await serverLacks(session, pageId, copy))) {
    await noteYgoRecoveryServerHas(userId, pageId, through);
    return true;
  }
  const document = new Y.Doc();
  try {
    Y.applyUpdate(document, copy);
    const room = await syncThroughRoom(session, pageId, document);
    if (!room.synced) return room.refused ? false : null;
    try {
      for (const ms of STORED_WAITS_MS) {
        await wait(ms);
        if (room.retired()) return null;
        if (!(await serverLacks(session, pageId, copy))) {
          await noteYgoRecoveryServerHas(userId, pageId, through);
          return true;
        }
      }
      return false;
    } finally {
      room.close();
    }
  } finally {
    document.destroy();
  }
}

// The pages whose text waits behind their changes, by account, followed
// together. The outbox is read whole each time, a big paste's parts a long
// read, so no more than a fifth of the time goes to it.
const behindChanges = new Map<string, Set<string>>();
const READS_ONE_PART_IN = 5;

/**
 * Sends the kept text again once the changes a page's text waits behind went,
 * or the server made the page. Left while the server is away: the outbox,
 * catching up after that, sends it (useNativeSyncStatus.ts).
 */
function sendOnceChangesWent(session: Session, pageId: string) {
  const userId = session.user.id, followed = behindChanges.get(userId);
  if (followed) {
    followed.add(pageId);
    return;
  }
  const pages = new Set([pageId]);
  behindChanges.set(userId, pages);
  const went = async () => {
    const made: string[] = [];
    for (const page of pages) if (!(await pageNotYetMade(page))) made.push(page);
    const held = made.length ? await pagesWhoseTextWaits() : "every";
    return held !== "every" && made.some((page) => !held.has(page));
  };
  void (async () => {
    for (;;) {
      const moved = keptChangesMayHaveMoved(), asked = performance.now();
      if (await went()) return true;
      await wait((READS_ONE_PART_IN - 1) * (performance.now() - asked));
      if (serverAway() || !keptChangesTold() || !(await moved)) return false;
    }
  })().catch(() => false).then((go) => {
    behindChanges.delete(userId);
    if (go) sendKeptPageText(session);
  });
}

// One turn: "more" when pages were left for the next, "away" when the server
// stopped answering or the room was let go with the sign-in it went under,
// "unread" when the outbox couldn't be read yet (every page waits behind it),
// "kept" when another tab here kept a page's text, to be asked again.
async function sendTurn(session: Session): Promise<"done" | "more" | "away" | "unread" | "kept"> {
  const userId = session.user.id;
  let asked = 0;
  let kept = false;
  // Its rooms name the history the copies are from.
  await learnedDataEpoch(userId);
  for (const page of await listYgoRecoveryUnsentPages(userId)) {
    const key = JSON.stringify([userId, page.pageId]);
    if (notTaken.get(key) === page.through) continue;
    if (serverWasRestored(userId) || serverAway()) return "away";
    if (asked >= MAX_PAGES_PER_TURN) return "more";
    if (await pageNotYetMade(page.pageId)) {
      sendOnceChangesWent(session, page.pageId);
      continue;
    }
    // Read before each page, as the outbox goes on meanwhile.
    const held = await pagesWhoseTextWaits();
    if (held === "every") return keptChangesTold() ? "unread" : "done";
    if (held.has(page.pageId)) {
      sendOnceChangesWent(session, page.pageId);
      continue;
    }
    // Where the copy stands, and whether some of it can't be opened here: what can goes, and the rest stays as it is.
    let stands = page.through, unopened = false;
    try {
      let sent = undefined as boolean | null | undefined;
      const ran = await withPageClosedEverywhere(userId, page.pageId, async () => {
        const [copy] = await listYgoRecoveryLocalEdits(userId, { unsent: true, pageId: page.pageId });
        if (!copy || copy.updates.length === 0) return;
        stands = Math.max(page.through, copy.through);
        unopened = copy.through < stands;
        if (notTaken.get(key) === stands) return;
        asked += 1;
        sent = await sendPage(session, page.pageId, copy.updates, copy.through);
      });
      if (ran === false) kept = true;
      // In the trash meanwhile, or theirs to read alone now: it takes none of the text, and no wait changes that.
      // Nor in a workspace moved to another server, which hadn't it as it went.
      const closed = (sent === false || sent === null) && !serverAway() && await pageTakesNoEdits(session, page.pageId);
      if (closed) {
        notTaken.set(key, stands);
        await tellPageTextGone(session, page.pageId, closed);
        continue;
      }
      if (sent === null) return "away";
      if (sent) {
        if (unopened) notTaken.set(key, stands);
        else notTaken.delete(key);
        pageTextTaken(userId, page.pageId);
      }
      else if (sent === false) notTaken.set(key, stands);
      // Open in a tab while it takes no edits, the page says what it let go itself (refusedTextLetGo.ts).
      if (page.refusedBlocks && (ran === true ? sent !== false : ran === "open" && !await pageTakesNoEdits(session, page.pageId))) {
        await tellRefusedBlocks(session, page.pageId, page.refusedBlocks);
      }
    } catch (error) {
      if (isServerUnreachable(error)) return "away";
      notTaken.set(key, stands);
      // Gone, or closed to the person: what they wrote is told of, to copy.
      if (pageGoneAnswer(error)) await tellPageTextGone(session, page.pageId, page.movedAway && "moved", page.movedAway?.title).catch(() => undefined);
    }
  }
  return kept ? "kept" : "done";
}

const MORE_PAGES_AFTER_MS = 2_000;
// How soon a page whose text another tab kept is asked again: well within
// the gap that keeps the asks one stretch (lib/textWaitOnOtherTabs.ts).
const KEPT_ASKED_AGAIN_MS = 3_000;
const sending = new Map<string, { again: boolean; session: Session }>();

/**
 * Sends the page text this device kept that the server may lack, of pages
 * open in no tab here and with no change of theirs kept here; once at a time
 * per person, again after a turn under way when asked meanwhile, and while
 * the outbox can't be read or another tab keeps a page's text, again a while
 * after (pagesWhoseTextWaits, withPageClosedEverywhere).
 */
export function sendKeptPageText(session: Session): void {
  const userId = session.user.id;
  const running = sending.get(userId);
  if (running) {
    running.again = true;
    running.session = session;
    return;
  }
  const turn = { again: false, session };
  sending.set(userId, turn);
  void (async () => {
    for (;;) {
      const ended = await sendTurn(turn.session).catch(() => "done" as const);
      if (ended === "more") await wait(MORE_PAGES_AFTER_MS);
      else if (ended === "unread") await keptChangesMayHaveMoved();
      else if (ended === "kept") await wait(KEPT_ASKED_AGAIN_MS);
      else if (!turn.again || ended === "away") break;
      turn.again = false;
    }
  })().finally(() => sending.delete(userId));
}
