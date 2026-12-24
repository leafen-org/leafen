import * as Y from "yjs";
import type { Session } from "@/types";
import { pageTextTaken } from "./pageGoneNotice";
import { serverAway } from "./serverAnswers";
import { serverLacks } from "./serverTextLacks";
import { listYgoRecoveryLocalEdits, noteYgoRecoveryServerHas } from "./ygoRecoveryLog";

// The text this device writes in a page open here goes to the server through
// the page's room, and the page's copy here notes once the server is seen to
// hold it (noteYgoRecoveryServerHas): a device the server signs out keeps
// only the copies of pages whose text it may still have to send
// (accountDeviceCopies.ts). Only the background sender noted it before
// (keptPageTextSend.ts), for pages open in no tab, at the outbox's turn after
// the page closed: a device signed out from another while a page it wrote in
// was open, or before that turn, kept the page's copy as maybe unsent, the
// server holding its text all the while (2026-12-09).

// How long after this tab's own text was kept the server is asked, and the
// waits after for it to have stored what the room took (a NAS-class server
// stored a room's text some seconds after it came).
const QUIET_MS = 1_000;
const STORED_WAITS_MS = [500, 1_500, 3_000, 6_000] as const;

const wait = (ms: number) => new Promise<void>((resolve) => { window.setTimeout(resolve, ms); });

/**
 * Notes that the server holds the text of the page this device wrote, as far
 * as the page's copy here keeps it, when it does; whether it does (true when
 * nothing of it waits). With `sinceHeld`, only what was kept since the server
 * was last seen to hold the copy is read and asked about: asked at each pause
 * in typing, the whole copy of a long page was read, opened and merged every
 * time, and the server read its whole stored text (2026-12-10). Only reads,
 * on this device and the server: nothing is sent.
 */
export async function noteServerHoldsPageText(session: Session, pageId: string, sinceHeld = false): Promise<boolean> {
  const userId = session.user.id;
  const [page] = await listYgoRecoveryLocalEdits(userId, { unsent: true, pageId, sinceHeld });
  if (!page || page.updates.length === 0) return true;
  if (await serverLacks(session, pageId, Y.mergeUpdates(page.updates))) return false;
  await noteYgoRecoveryServerHas(userId, pageId, page.through);
  pageTextTaken(userId, pageId);
  return true;
}

/**
 * Follows a page open in this tab (collaboration.ts): once this tab's own
 * text was kept in the page's copy (`kept`) or the room synced (`synced` —
 * it sends what the copy held from before), the server is asked, a second
 * after the last, whether it holds what the copy holds of this device's
 * edits, and the copy notes it when it does. Asked only while the room is in
 * step and the server answers; what is left unasked is asked at the room's
 * next sync, and a page left with it goes to the background sender once
 * closed here (`left`), which asks it there. The whole copy is asked about
 * once, until the server is seen to hold it; after, only what was kept since
 * (the copy may hold what a tab of before kept past where it was held).
 */
export function followRoomTextHeld(signIn: () => Session, pageId: string, room: () => { synced: boolean } | null) {
  // Own text kept and syncs so far, and how many of them the server was seen to hold.
  let wrote = 0;
  let heldAt = 0;
  let timer: number | null = null;
  let asking = false;
  let stopped = false;
  let heldOnce = false;
  const due = () => wrote !== heldAt;
  const schedule = () => {
    if (stopped) return;
    if (timer !== null) window.clearTimeout(timer);
    timer = window.setTimeout(() => {
      timer = null;
      void ask();
    }, QUIET_MS);
  };
  const ask = async () => {
    if (asking || stopped) return;
    asking = true;
    const started = wrote;
    try {
      for (const after of [0, ...STORED_WAITS_MS]) {
        if (after) await wait(after);
        const at = wrote;
        if (stopped || !room()?.synced || serverAway()) return;
        if (await noteServerHoldsPageText(signIn(), pageId, heldOnce)) {
          heldAt = at;
          heldOnce = true;
          return;
        }
      }
    } catch {
      // Asked again at the next text kept or the room's next sync.
    } finally {
      asking = false;
      // Text kept while it asked is asked for in its turn; else the next text or sync asks.
      if (wrote !== started && timer === null) schedule();
    }
  };
  return {
    kept(local: boolean) {
      if (!local) return;
      wrote += 1;
      schedule();
    },
    synced() {
      wrote += 1;
      schedule();
    },
    /** What the page's copy held that the room may lack was taken into the page (lib/pageCopyKeeping.ts): asked as this tab's own. */
    took() {
      wrote += 1;
      schedule();
    },
    /** The page closed in this tab and let go of its text: what wasn't seen held goes to the background sender. */
    left() {
      stopped = true;
      if (timer !== null) window.clearTimeout(timer);
      timer = null;
      if (!due()) return;
      const session = signIn();
      void import("./keptPageTextSend").then(({ sendKeptPageText }) => sendKeptPageText(session)).catch(() => undefined);
    },
  };
}
