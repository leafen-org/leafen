import * as Y from "yjs";
import type { WebsocketProvider } from "y-websocket";
import { blockChangeTextOf, type BlockChangeText } from "./blockChangeText";
import { blockChangesOnTheirWay, type BlockChangeOnItsWay } from "./blockChangesInFlight";
import { bytesToBase64 } from "./collaborationCrdtCodec";

// The longest this tab's text waits for its block changes; then it goes anyway.
const TEXT_WAIT_LIMIT_MS = 1000;
// An update this large written while a big block change is still collected is written down with it at once (hold).
const WRITTEN_WITH_COLLECTED_FROM = 16 * 1024;
// The longest text gone with a change that isn't kept on this device waits
// for its answer once the change is sent; then it goes to the room too.
// Counted from when the change was cut, the words of 30,000 lines pasted went
// alone 10 s on, the last of the paste's changes, which took them, still
// waiting behind the others (2026-12-07). Text gone with a change kept here
// waits for it however long: kept with it, it goes with it.
const RIDING_LIMIT_MS = 10_000;

type UpdateSender = WebsocketProvider["_updateHandler"];

// The text one moment wrote, the block changes made before it that were on
// their way then, and whether it may go; `riding`, the change it went with
// to the server; `stored`, whether that change stored it, so the room takes
// it from the server.
type Batch = { updates: Uint8Array[]; ahead: BlockChangeOnItsWay[]; ready: boolean; riding: string | null; stored: boolean; at: number;
  /** Whether the page's copy on this device has it already. */ inCopy?: true };

/**
 * Text that goes to the server with a block change: `going` as the change is
 * sent, `keptWithIt` when the change is kept on this device with the text (the
 * outbox); once answered, `stored` or not; `kept` with the change to wait for the
 * server, it is as stored, going with it, till the change is answered (textOfChangeAnswered).
 */
export type TextRiding = { text: BlockChangeText; going(keptWithIt: boolean): void; answered(stored: boolean): void; kept(): void };

// The pages whose text waits here, by page, for the change that may take it.
const holders = new Map<string, (mutationId: string) => TextRiding | null>();

// What the room is to have after all of the text gone with a change kept here, by the change.
const keptWith = new Map<string, () => void>();

/**
 * A change kept on this device was answered. The text gone with it is the
 * server's once it is taken; refused, that text goes to the room, with what
 * takes it back (blockChangesRefused.ts): without it the server held back all
 * this tab wrote in the page after it, which it knows only as what comes next.
 */
export function textOfChangeAnswered(mutationId: string, refused: boolean) {
  const send = keptWith.get(mutationId);
  keptWith.delete(mutationId);
  if (refused) send?.();
}

// The text the batches wrote, as one update in base64; null for none.
function textOf(batches: Batch[]) {
  const updates = batches.flatMap((batch) => batch.updates);
  if (updates.length === 0) return null;
  return bytesToBase64(updates.length === 1 ? updates[0] : Y.mergeUpdates(updates));
}

/**
 * The text this tab wrote in a page that waits only for block changes sent
 * by now — with the change `mutationId`, which is being sent, or before it:
 * it goes with that change, stored with it, and reaches the page's room only
 * once the change is committed (content_graph_mutation_words.go). None when
 * no such text waits.
 */
export function textRidingWith(pageId: string, mutationId: string): TextRiding | null {
  return holders.get(pageId)?.(mutationId) ?? null;
}

/**
 * Sends what this tab writes in a page's collaborative text to the server
 * only with or after the block changes made here before it
 * (lib/blockChangesInFlight.ts), so text never reaches the server, and the
 * tabs opening or showing the page, ahead of its blocks: a line merged into
 * the one above, a line split by Enter, a line put back by ⌘Z reach the
 * others with their blocks. Text that waits for the block changes one change
 * sends goes with it (textRidingWith), stored in the same commit; any other
 * goes to the room once they are saved, or when that change didn't store it.
 * Text written later waits only for the changes made before it, and goes in
 * the order written. The page here shows its text at once; only the sending
 * waits, at most TEXT_WAIT_LIMIT_MS from when its moment ended but for text
 * gone with a change. What a moment wrote is looked at once it ends, as an
 * Undo writes its text before its blocks. Each update goes to `kept`, the
 * page's copy on this device, as it goes, in the order written: kept as it
 * was written, a tab opening the page in this browser meanwhile drew it from
 * the copy beside the server's blocks from before it — a merged line beside
 * its emptied one (2026-11-13); the change it waits for keeps it in the
 * outbox meanwhile.
 * Returns a function that sends what waits at once, as the page goes, but
 * text gone with a change, which goes only with it (release).
 */
export function holdTextBehindBlockChanges(provider: WebsocketProvider, document: Y.Doc, pageId: string, kept: (update: Uint8Array) => void) {
  const send: UpdateSender = provider._updateHandler;
  const batches: Batch[] = [], held = new Set<string>();
  let open: Batch | null = null;
  let limit = 0;
  const sendReady = () => {
    const updates: Uint8Array[] = [];
    while (batches[0]?.ready) {
      const batch = batches.shift()!;
      if (!batch.inCopy) for (const update of batch.updates) kept(update);
      if (!batch.stored) updates.push(...batch.updates);
    }
    if (updates.length) send(updates.length === 1 ? updates[0] : Y.mergeUpdates(updates), null);
    waitNoLonger();
  };
  // Each moment's text waits at most TEXT_WAIT_LIMIT_MS from when it was
  // written, however many came after it (2026-11-13: one wait for them all,
  // in a run of merges and Undos it sent the newest text a moment after it
  // was written, ahead of its blocks, about once a second).
  // Text that waits for a block change still being collected here doesn't
  // count its wait yet: that change goes in a frame or so, and the text with
  // it (ride). Counted meanwhile, the words of 30,000 lines pasted in the Mac
  // app went alone, ahead of their blocks, the frame after the paste coming
  // more than a second after it (2026-12-07).
  const waitNoLonger = () => {
    window.clearTimeout(limit);
    limit = 0;
    const waiting = (batch: Batch) => !batch.ready && !batch.riding && batch !== open
      && batch.ahead.every((change) => change.settled || change.mutationId !== null);
    const oldest = batches.find(waiting);
    if (!oldest) return;
    limit = window.setTimeout(() => {
      limit = 0;
      const now = performance.now();
      for (const batch of batches) if (waiting(batch) && now - batch.at >= TEXT_WAIT_LIMIT_MS) batch.ready = true;
      sendReady();
    }, Math.max(0, oldest.at + TEXT_WAIT_LIMIT_MS - performance.now()));
  };
  // As the page goes, or its room closes: what waits goes at once, in its
  // order, but text gone with a block change. That stays with its change —
  // kept with it on this device, and stored with it wherever it is sent from
  // — and is only kept in the page's copy here (and written down as the page
  // goes, collaboration.ts): sent to the room, it reached the server ahead
  // of the change's blocks, which then waited on the device for a tab to send
  // them (2026-12-07: 30,000 lines pasted and the tab closed at once, their
  // words on the server in 4 s, their blocks in 25).
  const release = () => {
    open = null;
    for (const batch of batches) {
      if (batch.riding) batch.stored = true;
      batch.ready = true;
      batch.riding = null;
    }
    sendReady();
  };
  const close = () => {
    const batch = open;
    open = null;
    if (!batch) return;
    // Its wait starts as the moment that wrote it ends: a paste of 30,000
    // lines took its whole wait writing them, its words going ahead of the
    // change they rode with, sent a frame later (2026-12-07).
    batch.at = performance.now();
    batch.ahead = blockChangesOnTheirWay(pageId).filter((change) => !change.settled);
    if (batch.ahead.length) void Promise.all(batch.ahead.map(({ saved }) => saved)).then(() => {
      if (batch.riding || !batches.includes(batch)) return;
      batch.ready = true;
      sendReady();
    });
    else batch.ready = true;
    sendReady();
  };
  const hold: UpdateSender = (update, origin) => {
    // What the room sent is the room's already.
    if (origin === provider) return;
    if (!open) {
      open = { updates: [], ahead: [], ready: false, riding: null, stored: false, at: performance.now() };
      batches.push(open);
      queueMicrotask(close);
    }
    open.updates.push(update);
    // The words of a big paste, written after its lines in the same long task, go with the lines' last part, still
    // collected till the task ends: written down with it now (nativeLeavingAtOnce.ts), a tab closed meanwhile keeps them.
    const collected = update.length >= WRITTEN_WITH_COLLECTED_FROM
      ? blockChangesOnTheirWay(pageId).filter((change) => change.mutationId === null && change.wordsWritten) : [];
    const words = collected.length ? textOf([open]) : null;
    if (words) for (const change of collected) change.wordsWritten?.(words);
  };
  // The text first in line that waits only for changes saved or sent by
  // now goes with this one, committed after them, past text gone with one
  // sent before and not answered yet (2026-11-13: stopped at it, a change
  // sent while the server was slow went without its text); text behind
  // waits for what it waits for. What was written before this change goes
  // apart from what was written with it, as the typing it is, stored first
  // (content_graph_mutation_words.go): merged, a line typed in the second
  // after Enter and removed with the block menu went with its emptying, its
  // words in no version of the page (2026-11-18).
  const ride = (mutationId: string): TextRiding | null => {
    const going: Batch[] = [];
    for (const batch of batches) {
      if (batch.riding) continue;
      if (batch.ready || batch === open) break;
      if (!batch.ahead.every((change) => change.settled || change.mutationId !== null)) break;
      going.push(batch);
    }
    if (going.length === 0) return null;
    for (const batch of going) batch.riding = mutationId;
    // What waits behind them counts its wait now that the changes ahead of it are on their way.
    waitNoLonger();
    const withIt = going.findIndex((batch) => batch.ahead.some((change) => change.mutationId === mutationId));
    const typing = textOf(withIt < 0 ? going : going.slice(0, withIt));
    const words = withIt < 0 ? null : textOf(going.slice(withIt));
    let unanswered = 0;
    const riding: TextRiding = {
      kept() {
        const updates = going.flatMap((batch) => batch.updates);
        riding.answered(true);
        keptWith.set(mutationId, () => {
          batches.unshift({ updates, ahead: [], ready: true, riding: null, stored: false, inCopy: true, at: performance.now() });
          // After the moment being written now, which goes with it (close).
          queueMicrotask(sendReady);
        });
        held.add(mutationId);
      },
      text: blockChangeTextOf({ words: words ?? undefined, typing: typing ?? undefined }),
      going(keptWithIt) {
        // Sent to the room while its change waits on this device, it reached the server ahead of its blocks.
        if (!unanswered && !keptWithIt) unanswered = window.setTimeout(() => riding.answered(false), RIDING_LIMIT_MS);
      },
      answered(stored) {
        window.clearTimeout(unanswered);
        for (const batch of going) {
          if (batch.riding !== mutationId) continue;
          batch.riding = null;
          batch.ready = true;
          batch.stored = stored;
          // Answered, the change holds nothing back any more.
          for (const change of batch.ahead) if (change.mutationId === mutationId) change.settled = true;
        }
        for (const batch of batches) if (batch !== open && !batch.riding && batch.ahead.every((change) => change.settled)) batch.ready = true;
        // Refused, what takes its words back is being written now (blockChangesRefused.ts) and goes with them.
        if (stored || !open) sendReady();
      },
    };
    return riding;
  };
  // The provider sends through its own handler, which it also takes off as it goes.
  document.off("update", send);
  provider._updateHandler = hold;
  document.on("update", hold);
  holders.set(pageId, ride);
  window.addEventListener("pagehide", release);
  return () => {
    window.removeEventListener("pagehide", release);
    if (holders.get(pageId) === ride) holders.delete(pageId);
    for (const mutationId of held) keptWith.delete(mutationId);
    release();
  };
}
