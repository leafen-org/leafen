// How a page outbox owner's lane (nativePageMutationOutbox.ts publishStep,
// and a change's writer sending it as it was made: nativeLaneSending.ts)
// waits for the server's answer to a change it sends, and what it tells
// once the server took one.
import type { NativeGraphLaneEvent } from "./nativePageLaneEntries";
import type { NativeLaneAnswers } from "./nativeLaneKeeping";

/**
 * What a turn hears of a change it gave up waiting for: that its request goes on for the answer (`outlives`, told as
 * the wait gives it up), then the server's answer when it comes (`heard`), or none (`lost`).
 */
export interface LateAnswer {
  outlives?(): void;
  heard(result: unknown): void;
  lost(): void;
}

/**
 * Sends a lane's change and waits for its answer only so long (`wait`, the
 * outbox's wait for a silent server), but its request goes on for the
 * answer as long as any write's does (apiTransport.ts writeDeadline): the
 * server makes a change it read whole though its asker goes, and what it
 * answers then is the turn's to hear (`heard`), the change leaving the
 * device as the server took it. Given up and cut as the wait ran out, a big
 * change the server took longer than that to make —
 * 30,000 pasted lines' words, sent by a tab reloaded right after the paste,
 * made in some 30 s by a busy server — stayed on the device as long as the
 * page was left alone: nothing sent it again for over 300 s, though the
 * server had it (2026-12-07). A turn after it hears that request's answer
 * rather than sending the change again beside it (leavingSendsOnce.ts). One
 * that ends with no answer — failed, or past its deadline on a network that
 * stopped — is `lost`: what keeps the change sends it again. The caller's
 * own `signal` ends it.
 */
export function answeredOrHeardLate<T>(late: LateAnswer, send: (signal: AbortSignal) => Promise<T>, wait: AbortSignal,
  signal?: AbortSignal): Promise<T> {
  const request = send(signal ?? new AbortController().signal);
  return new Promise<T>((resolve, reject) => {
    let waiting = true;
    const off = () => {
      waiting = false;
      wait.removeEventListener("abort", waitedOut);
      signal?.removeEventListener("abort", called);
    };
    // Given up by the wait, not by its caller: what the request answers then is heard.
    function waitedOut() {
      off();
      late.outlives?.();
      reject(wait.reason);
      request.then((result) => late.heard(result), () => late.lost());
    }
    function called() {
      off();
      reject(signal?.reason);
    }
    request.then((result) => {
      if (!waiting) return;
      off();
      resolve(result);
    }, (error: unknown) => {
      if (!waiting) return;
      off();
      reject(error);
    });
    if (signal?.aborted) return called();
    if (wait.aborted) return waitedOut();
    wait.addEventListener("abort", waitedOut, { once: true });
    signal?.addEventListener("abort", called, { once: true });
  });
}

/** A lane entry as the lane's events name it: a page made here (creation), a graph mutation, a settings change (metadata). */
export interface LaneEntryNamed {
  kind: string;
  mutationId?: string;
  pageId: string;
}

/** What a page outbox owner's lane does as a change it gave up waiting for is heard late. */
export interface LateLane {
  answers: NativeLaneAnswers;
  graphLane: (event: NativeGraphLaneEvent) => void;
  /** A turn of the lane nobody awaits: what waited behind the change goes, or the change again once it went unanswered. */
  goesOn: () => void;
}

/**
 * What a change hears of the server once its sender gave up waiting —
 * a turn of the lane, or its writer sending it as it was made
 * (nativeLaneSending.ts) — one rule for both: answered then, and not by
 * another turn meanwhile, it is remembered, leaves the device (`leaves`),
 * its lane events are told once, as for a change no writer awaits (its
 * writer was told it waits), and the lane goes on; with no answer, the
 * lane goes on, which sends it again. Its writer's first send was cut at
 * the wait instead, so the next turn, set off as it was told it waits,
 * sent the change again beside a server still making it (2026-12-08: each
 * first part of a 30,000-line paste's Undo, 23–29 s to make, went again
 * 6.1 s after it).
 */
export function laneLateAnswer(lane: LateLane, entryKey: string, entry: LaneEntryNamed, leaves: () => void): LateAnswer {
  return {
    lost: lane.goesOn,
    heard(answer) {
      if (lane.answers.answered(entryKey)) return;
      lane.answers.remember(entryKey, answer);
      leaves();
      tellLaneEntryWent(lane.graphLane, entry, answer, true);
      lane.goesOn();
    },
  };
}

/**
 * What a page's plain text hears of the server once its sender gave up
 * waiting — its writer sending it as it was written, or a turn of the lane —
 * by the rule of the lane's entries (laneLateAnswer): its request goes on for
 * the answer, the page's next texts held behind it and going on the cursor
 * it answers (`text`, nativePageTextChain.ts), which is what goes on behind
 * it; answered, it leaves the device (`leaves`); with no answer, the lane
 * goes on, which sends it again. Cut at the wait instead, the page's next text
 * went at once on the cursor the cut one was made on, beside it; the server,
 * making the cut one first, refused the next as made on a stale cursor, and
 * the words typed after the cut one were gone, from the server and then from
 * the screen (2026-12-08, the NAS condition, text typed while the server made
 * a 60,000-line Undo: of "seedabcdefghijkl" typed, "seedaghkl" stayed).
 */
export function textLateAnswer(lane: LateLane, text: LateAnswer, leaves: () => void): LateAnswer {
  return {
    outlives: () => text.outlives?.(),
    heard(answer) {
      text.heard(answer);
      leaves();
    },
    lost() {
      text.lost();
      lane.goesOn();
    },
  };
}

/**
 * What the lane tells as the server took one of its entries: a page made
 * here, a graph mutation answered, and its blocks merged with what the
 * server held (`merged`, not for the change its own writer awaits).
 */
export function tellLaneEntryWent(graphLane: (event: NativeGraphLaneEvent) => void,
  entry: LaneEntryNamed, result: unknown, merged: boolean) {
  if (merged && entry.kind === "graph" && result && typeof result === "object" && Reflect.get(result, "mergedBlockContent") === true) {
    graphLane({ kind: "merged", pageId: entry.pageId });
  }
  if (entry.kind === "creation") graphLane({ kind: "made", pageId: entry.pageId });
  // What waits for a row this mutation makes goes now, before the next entry (rowMadeHere.ts).
  if (entry.kind === "graph" && entry.mutationId) graphLane({ kind: "answered", mutationId: entry.mutationId, pageId: entry.pageId });
}
