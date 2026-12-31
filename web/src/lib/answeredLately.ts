import { localFirstProductCache } from "./localFirstProductCache";
import { graphWriteWaitsForServer } from "./nativePageMutationFailure";
import type { NativeGraphLaneEvent, NativeGraphMutation, NativeMetadataMutation, NativePageCreation } from "./nativePageLaneEntries";
import { dataGoingOn, onServerGoesOn, serverGoesOnUndone } from "./dataEpoch";
import { keptRuntimeConfig } from "./runtimeConfigService";
import { retryWhenServerMayAnswer } from "./serverReach";
import { logProductError } from "./safeErrorLog";
import { serverNow } from "./serverClock";
import { noteYgoRecoveryServerMayLack } from "./ygoRecoveryLog";

// The changes of pages the server answered as taken in the last minutes, kept
// a while longer: a server that stopped may have answered one its standby never
// heard of, and a standby that takes over goes on seconds behind it
// (internal/app/data_goes_on.go). A line typed two seconds before the server
// stopped was on it and nowhere else: the device had let it go as answered, and
// its words, which the page's room sends again, had no line to stand in. Told
// from which moment the new server may lack changes, this sends those answered
// since then again, in the order made, before anything else of a page goes;
// the server takes each once, by its receipt.
//
// Each tab keeps its own, and where a standby follows the server this device
// keeps them too, a minute's to a record, for a tab opened again before the
// standby took over.

export const ANSWERED_KEPT_MS = 10 * 60_000;
// The server's clock against this device's, and against the one before it.
const CLOCKS_APART_MS = 60_000;
const MINUTE_MS = 60_000;
const SLOTS = ANSWERED_KEPT_MS / MINUTE_MS + 2;
const WRITE_AFTER_MS = 1_000;

type Sends = {
  graph: (input: NativeGraphMutation, signal?: AbortSignal) => Promise<unknown>;
  metadata: (input: NativeMetadataMutation, signal?: AbortSignal) => Promise<unknown>;
  creation: (input: NativePageCreation, signal?: AbortSignal) => Promise<unknown>;
};
type Kind = keyof Sends;
type Answered = { at: number; kind: Kind; id: string; input: unknown };
type Kept = { minute: number; answered: Answered[] };

const KEPT_AS: Record<Kind, string> = { graph: "content_graph_mutation", metadata: "page_metadata", creation: "page_create" };

function keptOf(value: unknown): Kept | null {
  const kept = value as Partial<Kept> | null | undefined;
  return typeof kept?.minute === "number" && Array.isArray(kept.answered) ? kept as Kept : null;
}

export function createAnsweredLately({ onGraphLane, sends, userId }: {
  /** Hears of one the server refuses as it is sent again, as of any change kept here. */
  onGraphLane: (event: NativeGraphLaneEvent) => void;
  sends: Sends;
  userId: string;
}) {
  let lately: Answered[] = [];
  const unwritten: Answered[] = [];
  let writing = 0;
  const write = async () => {
    writing = 0;
    const byMinute = new Map<number, Answered[]>();
    for (const answered of unwritten.splice(0)) {
      const minute = Math.floor(answered.at / MINUTE_MS);
      byMinute.set(minute, [...byMinute.get(minute) ?? [], answered]);
    }
    for (const [minute, answered] of byMinute) {
      await localFirstProductCache.answeredLately.change(userId, minute % SLOTS, (stored) => {
        const kept = keptOf(stored), before = kept !== null && kept.minute === minute ? kept.answered : [];
        return { minute, answered: [...before, ...answered] } satisfies Kept;
      });
    }
  };
  const note = (kind: Kind, input: { mutationId?: string }) => {
    const now = Date.now(), answered = { at: now, kind, id: `${kind}:${input.mutationId ?? now}`, input };
    lately = [...lately.filter(({ at }) => now - at < ANSWERED_KEPT_MS), answered];
    if (!keptRuntimeConfig()?.standbyFollows) return;
    unwritten.push(answered);
    writing ||= window.setTimeout(() => void write().catch(() => undefined), WRITE_AFTER_MS);
  };

  /** What was answered since `since`, by this device's clock, this tab's and what the device keeps, in the order made. */
  const answeredSince = async (since: number) => {
    const slots = await Promise.all(Array.from({ length: SLOTS }, (_, slot) => localFirstProductCache.answeredLately.read(userId, slot).catch(() => null)));
    const found = new Map([...slots.flatMap((stored) => keptOf(stored)?.answered ?? []), ...lately].map((answered) => [answered.id, answered]));
    return [...found.values()].filter(({ at }) => at >= since).sort((a, b) => a.at - b.at);
  };

  const serverMayAnswer = () => new Promise<void>((resolve) => { const stop = retryWhenServerMayAnswer(() => { stop(); resolve(); }); });
  // Each till the server took or refused it: nothing made after it goes before.
  const sendAgain = async (lacksSince: number) => {
    if (lacksSince <= 0) return;
    const since = lacksSince - (serverNow() - Date.now()) - CLOCKS_APART_MS;
    // The pages' text goes by their copies here, once more asked about (keptPageTextSend.ts).
    await noteYgoRecoveryServerMayLack(userId, since).catch(() => undefined);
    for (const { kind, input } of await answeredSince(since)) {
      for (;;) {
        try {
          await sends[kind](input as never);
          break;
        } catch (error) {
          if (graphWriteWaitsForServer(error)) { await serverMayAnswer(); continue; }
          logProductError("warn", "outbox.persistence", error, { causeStage: "outbox.serverGoesOn" });
          const { mutationId = "", pageId = "" } = input as { mutationId?: string; pageId?: string };
          onGraphLane({ error, kind: "rejected", pageId, written: { ...input as object, kind: KEPT_AS[kind] }, entryKey: `native-${kind}:${mutationId}`,
            ...(kind === "metadata" ? { settings: true } : {}) });
          break;
        }
      }
    }
  };
  // A tab closed within the second writes down the last of them as it goes.
  const leaving = () => { if (writing) { window.clearTimeout(writing); void write().catch(() => undefined); } };
  window.addEventListener("pagehide", leaving);
  const stop = onServerGoesOn(userId, sendAgain);
  serverGoesOnUndone(userId);

  return {
    /** A kind's send: it waits while what the server may lack goes again, and is kept a while once answered. */
    keeping<K extends Kind>(kind: K): Sends[K] {
      return (async (input: never, signal?: AbortSignal) => {
        const going = dataGoingOn(userId);
        if (going) await going;
        const result = await sends[kind](input, signal);
        note(kind, input);
        return result;
      }) as Sends[K];
    },
    dispose() {
      stop();
      window.removeEventListener("pagehide", leaving);
      leaving();
    },
  };
}
