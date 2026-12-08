// What a page outbox owner (nativePageMutationOutbox.ts) knows of its own
// changes beside its store: what the lane's turns answered, and the changes
// it is keeping on the device that haven't landed in the store yet.

/**
 * What the lane's turns answered, by entry key, outliving an outbox owner as
 * the texts do: an entry one writer kept that another's turn sent and the
 * server answered is gone from the outbox, and its writer keeping it again
 * under the same key would send it twice (2026-11-14: a line's change went
 * again 6 s after its 201). Kept again, it stays answered and its writer
 * hears that answer — the server's refusal too: a change kept ahead of its
 * send that a turn of the lane sent (the outbox sent again as the page's
 * room came back) and the server refused went a second time from its writer,
 * 100–300 ms later, refused again, and the page was read once more for the
 * lane's word of it (2026-11-30, NAS condition). A change sent goes once,
 * and its writer here alone says it was refused (`expect`). The newest few
 * hundred are remembered.
 */
export interface NativeLaneAnswers {
  answered(entryKey: string): { result: unknown } | { refused: unknown } | undefined;
  remember(entryKey: string, result: unknown): void;
  /** The server refused it for good: remembered, and whether a writer here awaits it, which hears it as its own. */
  refuse(entryKey: string, error: unknown): boolean;
  /** A writer here keeps it ahead of sending it itself, and hears what the lane answers for it till it is done (`heard`). */
  expect(entryKey: string): void;
  /** Whether a writer here awaits it so (`expect`), which hears the lane's answer for it as its own. */
  awaits(entryKey: string): boolean;
  heard(entryKey: string): void;
}

export function createNativeLaneAnswers(limit = 512): NativeLaneAnswers {
  const answers = new Map<string, { result: unknown } | { refused: unknown }>(), awaited = new Set<string>();
  const keep = (entryKey: string, answer: { result: unknown } | { refused: unknown }) => {
    answers.delete(entryKey);
    answers.set(entryKey, answer);
    if (answers.size > limit) answers.delete(answers.keys().next().value as string);
  };
  return {
    answered: (entryKey) => answers.get(entryKey),
    remember: (entryKey, result) => keep(entryKey, { result }),
    refuse(entryKey, error) {
      keep(entryKey, { refused: error });
      return awaited.has(entryKey);
    },
    expect(entryKey) {
      awaited.add(entryKey);
      if (awaited.size > limit) awaited.delete(awaited.values().next().value as string);
    },
    awaits: (entryKey) => awaited.has(entryKey),
    heard: (entryKey) => { awaited.delete(entryKey); },
  };
}

/** What the lane answered for a change, as its writer hears it: the server's answer, or its refusal thrown. */
export function heardLaneAnswer(answer: { result: unknown } | { refused: unknown }) {
  if ("refused" in answer) throw answer.refused;
  return { result: answer.result, state: "committed" as const };
}

/** What the lane answered for a change, as a turn of the lane reaching it gives it. */
export function laneAnswerReached(answer: { result: unknown } | { refused: unknown }) {
  return "refused" in answer ? { error: answer.refused, state: "rejected" as const } : { result: answer.result, state: "committed" as const };
}

/**
 * Keeps a change on the device as it is made, ahead of its send (keepGraph,
 * keepMetadata, keepPageCreation), unless a turn answered it already; gives
 * whether it still waits for the server once kept. One the server took while
 * it was being kept — its own send went meanwhile, taking this keep as its
 * own (createKeepsOnTheirWay) and dropping it from the store once landed —
 * waits for nothing, and its page isn't told it waits (2026-11-24: a new
 * page's making, kept just after the server made it, held every request
 * about the page a second, its title's among them, and the database changes
 * made behind that title piled up in the lane). Kept by a `writer` that
 * sends it itself, the lane's answer for it is that writer's (expect).
 */
export function keepUnansweredWith<Receipt>(answers: NativeLaneAnswers, drop: (receipt: Receipt) => Promise<unknown>) {
  return async (entryKey: string, keep: () => Promise<Receipt>, writer = false) => {
    if (answers.answered(entryKey)) return false;
    if (writer) answers.expect(entryKey);
    const receipt = await keep();
    if (!answers.answered(entryKey)) return true;
    // Answered while it was being kept — kept again after a turn sent it and
    // dropped the keep it listed, or kept as its sender's own: it leaves the
    // store by this keep, once whoever drops it (createKeepsOnTheirWay drop).
    await drop(receipt).catch(() => false);
    return false;
  };
}

/** What a keep's receipt names: its entry, and which keep of it (the stamp it was kept with, in its tab's store). */
interface KeptReceipt {
  entryKey: string;
  tabId: string;
  updatedAt: number;
}

function plainRecord(value: unknown): value is Record<string, unknown> {
  return Boolean(value) && typeof value === "object" && Object.getPrototypeOf(value) === Object.prototype;
}

/** Whether two kept entries hold the same change: their fields the same values, a list's or a record's two levels down. */
function sameKept(left: unknown, right: unknown, depth = 2): boolean {
  if (left === right) return true;
  if (depth === 0) return false;
  if (Array.isArray(left) && Array.isArray(right)) {
    return left.length === right.length && left.every((item, index) => sameKept(item, right[index], depth - 1));
  }
  if (!plainRecord(left) || !plainRecord(right)) return false;
  const keys = Object.keys(left);
  return keys.length === Object.keys(right).length
    && keys.every((key) => Object.hasOwn(right, key) && sameKept(left[key], right[key], depth - 1));
}

/**
 * The changes an owner is keeping on the device, by entry key, until each
 * landed in its store or failed to. One kept again with the same content
 * while on its way takes that keep: a page's structure change is kept as it
 * is made and again as it is sent (nativeContentGraphWriteCoordinator.ts
 * keep, then write), and a 100 x 300 table's change wrote its megabyte
 * twice, the second behind the page's copy on the store's lock, on a thread
 * busy drawing the table (2026-11-19: its first request left 33 s after the
 * paste). A change being sent learns from them whether one kept here before
 * it may not be in the store yet (nativeLaneSending.ts).
 *
 * A change answered leaves the store through them too (`drop`), by each of
 * its keeps once, `settle` naming that keep. Several learn it was answered —
 * its sender as its keep lands, the keep its writer made as it made it
 * (keepUnansweredWith), a turn of the lane that listed it — and each dropped
 * it as it learned: a change the server took before its keep landed, the
 * common case online, was removed twice by the same keep: one more write each
 * time in the device store's queue, which a big paste fills (2026-12-01).
 */
export function createKeepsOnTheirWay<Receipt extends KeptReceipt>(settle: (receipt: Receipt) => Promise<boolean>, limit = 512) {
  const going = new Map<string, { entry: object; kept: Promise<Receipt>; order: number }>();
  // By entry key, the keep it last left the store by, while that goes and once it went.
  const drops = new Map<string, { dropping: Promise<boolean>; receipt: Receipt }>();
  let kepts = 0;
  return {
    keep(entryKey: string, entry: object, write: () => Promise<Receipt>): Promise<Receipt> {
      const same = going.get(entryKey);
      if (same && sameKept(same.entry, entry)) return same.kept;
      // Kept anew, it is one more keep to drop once answered.
      drops.delete(entryKey);
      let kept: Promise<Receipt>;
      try {
        kept = write();
      } catch (error) {
        kept = Promise.reject(error);
      }
      kepts += 1;
      const record = { entry, kept, order: kepts };
      going.set(entryKey, record);
      const landed = () => {
        if (going.get(entryKey) === record) going.delete(entryKey);
      };
      void kept.then(landed, landed);
      return kept;
    },
    /**
     * Whether a change kept here before `entryKey`'s is still on its way to
     * the store: the store takes them in the order kept, so once that one
     * landed none is.
     */
    aheadOnTheirWay(entryKey: string): boolean {
      const own = going.get(entryKey);
      if (!own) return false;
      for (const record of going.values()) if (record.order < own.order) return true;
      return false;
    },
    /**
     * Drops an answered change from the store by the keep `receipt` names,
     * once: whoever drops that keep again meanwhile or after it went hears
     * the same. One that didn't go — refused by the store, or that keep no
     * longer there — may be tried again.
     */
    drop(receipt: Receipt): Promise<boolean> {
      const done = drops.get(receipt.entryKey);
      if (done && done.receipt.updatedAt === receipt.updatedAt && done.receipt.tabId === receipt.tabId) return done.dropping;
      let dropping: Promise<boolean>;
      try {
        dropping = settle(receipt);
      } catch (error) {
        dropping = Promise.reject(error);
      }
      const record = { dropping, receipt };
      drops.delete(receipt.entryKey);
      drops.set(receipt.entryKey, record);
      if (drops.size > limit) drops.delete(drops.keys().next().value as string);
      const forget = () => {
        if (drops.get(receipt.entryKey) === record) drops.delete(receipt.entryKey);
      };
      void dropping.then((went) => { if (!went) forget(); }, forget);
      return dropping;
    },
  };
}

/** Where a change's keep stands: on its way, in the store, or failed (no room). */
export function watchKeep<Receipt>(kept: Promise<Receipt>): () => "going" | "kept" | "failed" {
  let state: "going" | "kept" | "failed" = "going";
  void kept.then(() => { state = "kept"; }, () => { state = "failed"; });
  return () => state;
}
