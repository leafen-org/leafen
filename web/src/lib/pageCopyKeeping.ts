import * as Y from "yjs";
import { appendYgoRecoveryUpdate, compactYgoRecoveryUpdates, sealYgoRecoveryInClear } from "@/offline";
import type { Session } from "@/types";
import { createCollaborationRecoveryCollector } from "./collaborationRecovery";
import { afterKeptChangesWent } from "./pageTextBehindKeptChanges";
import { holdPageTextOpen } from "./pageTextOpenLock";
import { followRoomTextHeld } from "./roomTextHeld";
import { listYgoRecoveryLocalEdits } from "./ygoRecoveryLog";

const RECOVERY_COLLECTION_MS = 100;
const MAX_RECOVERY_BATCH_BYTES = 1 << 20;
const MAX_RECOVERY_UPDATE_BYTES = 64 << 20;
const TAKE_GAP_MS = 10_000;

export type PageCopyFailureStage = "browser_recovery_append" | "browser_recovery_compaction";

/**
 * This device's copy of an open page's text (offline.ts): the room's
 * updates and this tab's own collected and appended as they come, the
 * appended ones compacted after, a piece at a time while more wait. A
 * failure to keep it is told with its stage; stop() ends the compaction
 * (the collector is disposed by its owner, which waits for what it holds).
 * Whether the server holds the edits it keeps of this tab is followed as
 * they are kept and as the room syncs (`held`, lib/roomTextHeld.ts). The
 * page's text goes through its room here, not in the background
 * (lib/keptPageTextSend.ts), till `letTextGo`: a background sender here,
 * this tab's or another's, finding it open has it `take` what the copy holds
 * that the room may lack — kept since the server was last seen to hold it,
 * such as what another tab wrote and left — once the page's changes kept
 * here went (lib/pageTextOpenLock.ts).
 */
export function keepPageCopy(userId: string, pageId: string, failed: (error: unknown, stage: PageCopyFailureStage) => void,
  { signIn, room, take, signal, writer }: {
    signIn: () => Session; room: () => { synced: boolean } | null; take: (update: Uint8Array) => void; signal: AbortSignal;
    /** The page's document's Yjs client, which writes this tab's own text. */
    writer: number;
  }) {
  const held = followRoomTextHeld(signIn, pageId, room);
  // One take at a time, and the next TAKE_GAP_MS after: a background sender
  // asks at each of its turns.
  let taking = false;
  let takeAgain = false;
  const takeLeftText = () => {
    if (taking) {
      takeAgain = true;
      return;
    }
    taking = true;
    void afterKeptChangesWent(pageId, signal)
      .then(() => listYgoRecoveryLocalEdits(userId, { unsent: true, pageId, sinceHeld: true }))
      .then(([copy]) => {
        if (signal.aborted || !copy?.updates.length) return;
        for (const update of copy.updates) take(update);
        held.took();
      })
      .catch(() => undefined)
      .then(() => new Promise((resolve) => { window.setTimeout(resolve, TAKE_GAP_MS); }))
      .then(() => {
        taking = false;
        if (takeAgain && !signal.aborted) {
          takeAgain = false;
          takeLeftText();
        }
      });
  };
  const letTextGo = holdPageTextOpen(userId, pageId, takeLeftText);
  // What a device kept in the clear before its copies were sealed is sealed too, once.
  sealYgoRecoveryInClear(userId);
  let stopped = false;
  let compactionTimer: number | null = null;
  let compactionRunning = false;
  let compactionRequested = false;
  const scheduleCompaction = () => {
    if (stopped) return;
    compactionRequested = true;
    if (compactionRunning || compactionTimer !== null) return;
    compactionTimer = window.setTimeout(() => {
      compactionTimer = null;
      void runCompaction();
    }, 0);
  };
  const runCompaction = async () => {
    if (stopped || compactionRunning) return;
    compactionRunning = true;
    compactionRequested = false;
    let hasMore = false;
    let failure = false;
    try {
      hasMore = await compactYgoRecoveryUpdates(userId, pageId, (updates) => Y.mergeUpdates(updates));
    } catch (error) {
      failure = true;
      compactionRequested = false;
      failed(error, "browser_recovery_compaction");
    } finally {
      compactionRunning = false;
    }
    if (!failure && (hasMore || compactionRequested)) scheduleCompaction();
  };
  const recovery = createCollaborationRecoveryCollector({
    append: async (update, local) => {
      const ready = await appendYgoRecoveryUpdate(userId, pageId, update, local, [writer]);
      held.kept(local);
      if (ready) scheduleCompaction();
    },
    merge: (updates) => Y.mergeUpdates(updates),
    onFailure: (error) => failed(error, "browser_recovery_append"),
    schedule: (callback, delayMs) => window.setTimeout(callback, delayMs),
    cancel: (timer) => window.clearTimeout(timer),
    collectionMs: RECOVERY_COLLECTION_MS,
    maxBatchBytes: MAX_RECOVERY_BATCH_BYTES,
    maxUpdateBytes: MAX_RECOVERY_UPDATE_BYTES,
  });
  const stop = () => {
    stopped = true;
    compactionRequested = false;
    if (compactionTimer !== null) window.clearTimeout(compactionTimer);
    compactionTimer = null;
  };
  return { recovery, scheduleCompaction, stop, held, letTextGo };
}
