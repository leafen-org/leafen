// How a page outbox owner (nativePageMutationOutbox.ts) sends a change just
// made: kept on the device as it goes, after every older change the outbox
// keeps, and answered to its writer.
import { isDeviceStoreOut } from "./deviceStoreLock";
import type { NativeGraphLaneEvent, NativeGraphMutationDelivery } from "./nativePageLaneEntries";
import { heardLaneAnswer, watchKeep, type NativeLaneAnswers } from "./nativeLaneKeeping";
import { laneLateAnswer, tellLaneEntryWent, type LaneEntryNamed, type LateAnswer, type LateLane } from "./nativeLaneLateAnswers";
import type { NativeChangeTurn } from "./nativePageStoreOpening";

// How often a change asks for the lane again after other tabs took it over.
const MAX_LANE_TAKEOVERS = 8;
/** The most steps one turn of the lane reads. */
export const MAX_LANE_STEPS = 64;

interface LaneReceipt {
  entryKey: string;
}

/** What one step of the lane did (nativePageMutationOutbox.ts publishStep). */
interface LaneStep {
  /** When the list it sent to its end was read (the lane's "drained"), or null with something left. */
  drainedAt: number | null;
  graphWaiting: boolean;
  nextAfterSeq: number | null;
  reached: NativeGraphMutationDelivery | { error: unknown; state: "rejected" } | null;
  takenOver: boolean;
}

export function createNativeLaneSending<Receipt extends LaneReceipt>(owner: {
  answers: NativeLaneAnswers;
  /** Sends a change just made under the wait the server is given (and its caller's signal); one given up goes on for its answer (`late`). */
  answeredInTime: <T>(send: (signal: AbortSignal) => Promise<T>, signal?: AbortSignal, late?: LateAnswer) => Promise<T>;
  graphLane: (event: NativeGraphLaneEvent) => void;
  /** The changes kept here on their way to the store, and how one answered leaves it, by each keep once (createKeepsOnTheirWay). */
  keepsOnTheirWay: { aheadOnTheirWay(entryKey: string): boolean; drop(receipt: Receipt): Promise<boolean> };
  /** What a change hears once its sender gave up waiting, as a turn of the lane hears it (laneLateAnswer). */
  lateLane: LateLane;
  outbox: {
    listReplayStep(input: { afterSeq: number | null; limit: number }): Promise<{ items: { entry: { entryKey: string } }[] }>;
    runReplayExclusive<T>(work: (taken: AbortSignal) => Promise<T>): Promise<T>;
  };
  /** Sends what the lane keeps, a step at a time, up to `target` (publishStep). */
  publishStep(target: string, signal: AbortSignal | undefined, afterSeq: number | null, taken: AbortSignal, targetGoing: boolean): Promise<LaneStep>;
  serverSilent(): boolean;
  waitsForServer(error: unknown): boolean;
}) {
  // The store can't be had (deviceStoreLock.ts isDeviceStoreOut) — another tab
  // keeps it past the wait, its lock or its database, or it failed — so what it
  // keeps can't be read: the change goes out by itself meanwhile. It stays kept until the server took it, so one refused
  // now, perhaps for an older change yet to go, or not answered, goes in turn
  // when the lane moves; given up at the wait, its request goes on for the
  // answer, as sendWhileKept's. The lane not there to order it, it goes once those handed in before it are done (`turn`).
  const sendPastHeldLane = async (
    send: (signal: AbortSignal) => Promise<unknown>,
    signal: AbortSignal | undefined,
    receipt: Receipt,
    entry: LaneEntryNamed,
    kept: () => void,
    turn?: NativeChangeTurn,
  ): Promise<NativeGraphMutationDelivery> => {
    await turn?.past();
    const leaves = () => void owner.keepsOnTheirWay.drop(receipt).catch(() => undefined);
    let result: unknown;
    try {
      result = await owner.answeredInTime(send, signal, laneLateAnswer(owner.lateLane, receipt.entryKey, entry, leaves));
    } catch {
      kept();
      return { state: "kept" };
    }
    owner.answers.remember(receipt.entryKey, result);
    leaves();
    return { result, state: "committed" };
  };

  /**
   * Keeps a lane entry (`entry`, as the lane's events name it) and sends it
   * after every older change the outbox keeps, telling the lane that it waits
   * for the server, or that the server took or refused it. Throws when the
   * server refuses it, which drops it.
   * It goes while it is being kept, from here (2026-11-19: a 100 x 300
   * table's change left 33 s after the paste, behind its megabyte's keep and
   * the read of it back, on a thread busy drawing the table): with nothing
   * in the lane ahead of it, as read before its keep is written — a read the
   * store is asked for first goes before a write asked for later — it isn't
   * read back; with older changes there, they go first and it follows, kept
   * or not yet. It waits for the server only once it is kept; given up at
   * the wait, its request goes on for the answer (laneLateAnswer).
   * Its `turn` is its place among the changes handed in: one that leaves the
   * lane waits for those before it, and one in the lane for those that left it.
   */
  const sendInTurn = async (
    entryKey: string,
    entry: LaneEntryNamed,
    keep: () => Promise<Receipt>,
    send: (signal?: AbortSignal) => Promise<unknown>,
    signal?: AbortSignal,
    turn?: NativeChangeTurn,
  ): Promise<NativeGraphMutationDelivery> => {
    // Another writer's turn sent it already, taken or refused: its writer hears that answer, and it goes no more.
    const answered = owner.answers.answered(entryKey);
    if (answered) return heardLaneAnswer(answered);
    const keeping = keep();
    const keepState = watchKeep(keeping);
    // Kept, it waits for the server: a settings change says so only by its writer.
    const kept = () => { if (entry.kind !== "metadata") owner.graphLane({ kind: "kept", pageId: entry.pageId }); };
    // Answered, it leaves the store by its keep once that lands.
    const leaves = () => void keeping.then((receipt) => owner.keepsOnTheirWay.drop(receipt)).catch(() => undefined);
    // Without room to keep it, the change goes out as it is or fails, as
    // it did before the outbox kept such changes.
    const sendUnkept = async (): Promise<NativeGraphMutationDelivery> => {
      await turn?.past();
      const result = await send(signal);
      owner.answers.remember(entryKey, result);
      return { result, state: "committed" };
    };
    // Once kept it waits for the server; not kept, it goes as it is, or fails
    // as it failed already (`failed`) — the caller then keeps it past the store.
    const keptOrSent = (failed?: { error: unknown }) => keeping.then(
      (): NativeGraphMutationDelivery => (kept(), { state: "kept" }),
      () => (failed ? Promise.reject(failed.error) : sendUnkept()),
    );
    // One kept here before it and not in the store yet goes first: this one waits to be kept behind it.
    const behindOwn = owner.keepsOnTheirWay.aheadOnTheirWay(entryKey);
    if (owner.serverSilent() || behindOwn) await keeping.catch(() => undefined);
    if (keepState() === "failed") return sendUnkept();
    if (owner.serverSilent()) return keptOrSent();
    const nothingAhead = behindOwn ? null : owner.outbox.listReplayStep({ afterSeq: null, limit: 1 })
      .then(({ items }) => items.length === 0 || items[0].entry.entryKey === entryKey, () => false);
    // It waits for the server (`waits`), after failing to reach it (`waits.error`) or behind older changes that do.
    type Waits = { waits: { error: unknown } | null };
    const sendWhileKept = async (drainedAt: number | null): Promise<NativeGraphMutationDelivery | Waits> => {
      let result: unknown;
      try {
        // Given up at the wait, the turn set off as it is told it waits hears this request rather than sending the
        // change again beside it (leavingSendsOnce.ts), and its answer is heard as a turn's of the lane.
        result = await owner.answeredInTime((bounded) => send(bounded), signal, laneLateAnswer(owner.lateLane, entryKey, entry, leaves));
      } catch (error) {
        if (signal?.aborted || owner.waitsForServer(error)) return { waits: { error } };
        owner.answers.refuse(entryKey, error);
        if (entry.kind === "graph" && entry.mutationId) {
          owner.graphLane({ kind: "answered", mutationId: entry.mutationId, pageId: entry.pageId, refused: true, error });
        }
        // Refused for good, it is dropped once kept, before the lane moves on.
        await keeping.then((receipt) => owner.keepsOnTheirWay.drop(receipt)).catch(() => false);
        throw error;
      }
      owner.answers.remember(entryKey, result);
      // Its writer reads its answer: what it merged is that writer's to read again.
      tellLaneEntryWent(owner.graphLane, entry, result, false);
      if (drainedAt !== null) owner.graphLane({ kind: "drained", listedAt: drainedAt });
      leaves();
      return { result, state: "committed" };
    };
    // A change a step of the lane answered — taken, or refused for good — while
    // its keep was on its way to the store: the step listed the store before
    // that keep landed and dropped what it listed, so the change leaves the
    // store by its own keep once that lands, and the lane's drain is told then
    // (2026-11-24: a database's new property, kept as it was made and again
    // as it was sent, stayed in the store answered; its page counted as
    // waiting for the server for good, every read of the page waiting for it,
    // and "작업 데이터베이스로 전환" never closed). One that landed before the
    // step listed it the step dropped already: by the same keep, it goes once.
    const dropKept = (drainedAt: number | null) => keeping.then((receipt) => owner.keepsOnTheirWay.drop(receipt))
      .catch(() => false).then(() => { if (drainedAt !== null) owner.graphLane({ kind: "drained", listedAt: drainedAt }); });
    try {
      const pastAhead = turn?.pastAhead();
      if (pastAhead) await pastAhead;
      // Taken over by another tab meanwhile, the lane is asked for again:
      // that tab sends what the outbox keeps in its order, this change too
      // when it was kept before that tab's own, and this one goes on after.
      for (let turn = 0; turn < MAX_LANE_TAKEOVERS; turn += 1) {
        const delivery = await owner.outbox.runReplayExclusive(async (taken): Promise<NativeGraphMutationDelivery | Waits | null> => {
          // Sent by a turn of the lane while this one waited for it (the outbox's own, as the page's room came back),
          // it goes no more: kept again meanwhile, it leaves the store (2026-11-30: a change went twice, 100–300 ms apart).
          const meanwhile = owner.answers.answered(entryKey);
          if (meanwhile) return dropKept(null).then(() => heardLaneAnswer(meanwhile));
          // Not in the store yet, no other tab can have sent it: it goes without the store read back.
          if (turn === 0 && nothingAhead && (await nothingAhead) && keepState() === "going" && !taken?.aborted) return sendWhileKept(null);
          const going = keepState() !== "kept";
          // What a step leaves (sent and dropped, or a page's text that waits)
          // stays behind it, so the next step goes on after it.
          let afterSeq: number | null = null;
          for (let step = 0; step < MAX_LANE_STEPS; step += 1) {
            const { drainedAt, graphWaiting, nextAfterSeq, reached, takenOver } = await owner.publishStep(entryKey, signal, afterSeq, taken, going);
            // Answered in the step while its keep was on its way, it goes from the store by that keep, the lane's drain told after.
            const dropped = going && (reached?.state === "committed" || reached?.state === "rejected") ? dropKept(drainedAt) : null;
            if (reached?.state === "rejected") {
              await dropped;
              throw reached.error;
            }
            if (reached) return reached;
            if (takenOver) return null;
            if (graphWaiting) break;
            if (nextAfterSeq === null) return going || keepState() === "failed" ? sendWhileKept(drainedAt) : { state: "published" };
            afterSeq = nextAfterSeq;
          }
          return { waits: null };
        });
        if (delivery && "waits" in delivery) return keptOrSent(delivery.waits ?? undefined);
        if (delivery) return delivery;
      }
      return keptOrSent();
    } catch (error) {
      // The store failed a step of it, not the server or a check here the change: it goes on without the store.
      if (!isDeviceStoreOut(error)) throw error;
      const receipt = await keeping.catch(() => null);
      if (!receipt) return sendUnkept();
      return sendPastHeldLane((bounded) => send(bounded), signal, receipt, entry, kept, turn);
    }
  };
  // What the lane answers for it is this writer's to hear till it is done (NativeLaneAnswers expect).
  return async (...change: Parameters<typeof sendInTurn>) => {
    try {
      return await sendInTurn(...change);
    } finally {
      owner.answers.heard(change[0]);
    }
  };
}
