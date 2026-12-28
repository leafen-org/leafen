import type { WebsocketProvider } from "y-websocket";
import type { NativePageMutationBrowser } from "./nativePageMutationBrowser";
import type { PagesWithKeptChanges } from "./nativeOutboxKeptPages";
import { keptStretch } from "./textWaitOnOtherTabs";

/**
 * A page's text this device has — its copy here, written while the server was
 * away, in this tab or in one closed before it could send — reaches the server
 * only behind the page's changes this device keeps for it (its new blocks, its
 * settings), of any app's format: sent ahead, the server holds words of blocks
 * it doesn't have, in a version of the page apart from the change (2026-11-18:
 * a tab that didn't open the page sent the copy's line as it started; one
 * opening the page sent it through its room as it joined, some 30 ms ahead of
 * the block, always ahead with the block kept in a newer app's format it left
 * for that app; a tab back from an outage sent the line typed meanwhile 0.3 s
 * ahead of its Enter). The one rule for every way that text goes: the room of
 * a page no tab shows (keptPageTextSend.ts), each connection of the page's own
 * room (holdRoomTextBehindKeptChanges), and the copy taken back on a return
 * (collaboration.ts).
 */

type KeptChangesOutbox = Pick<NativePageMutationBrowser<unknown>, "pagesWithKeptChanges" | "subscribeChanges">;

const told = new Set<KeptChangesOutbox>();
// How often a wait reads the outbox again though it heard of no change.
const READ_AGAIN_MS = 3_000;
// The reads that found the outboxes in use unreadable, on end (textWaitOnOtherTabs.ts).
const unreadable = keptStretch();
const NO_PAGES: ReadonlySet<string> = new Set();
// What waits for an outbox to be told, none told yet.
let firstTold: Promise<void> | null = null;
let tellFirst = () => {};

/** Tells which outbox keeps an account's changes; the returned function stops it. */
export function tellKeptChanges(outbox: KeptChangesOutbox): () => void {
  told.add(outbox);
  tellFirst();
  firstTold = null;
  return () => { told.delete(outbox); };
}

// Settles once an outbox is told, or `signal` aborts.
function outboxTold(signal?: AbortSignal | null): Promise<void> {
  if (told.size > 0) return Promise.resolve();
  firstTold ??= new Promise<void>((resolve) => { tellFirst = resolve; });
  return signal ? Promise.race([firstTold, new Promise<void>((resolve) => signal.addEventListener("abort", () => resolve(), { once: true }))]) : firstTold;
}

/**
 * The pages whose changes the outboxes in use keep, or "every" when one can't
 * be read now — or none is told yet: what a tab closed left of a page's text,
 * taken as the store opened, read the pages before the screen told its outbox,
 * found none kept and went ahead of the blocks it left (2026-12-07).
 */
export async function pagesWithKeptChangesNow(): Promise<PagesWithKeptChanges> {
  if (told.size === 0) return "every";
  const pages = new Set<string>();
  for (const outbox of [...told]) {
    const kept = await Promise.resolve().then(() => outbox.pagesWithKeptChanges()).catch(() => "every" as const);
    if (kept === "every") return "every";
    for (const pageId of kept) pages.add(pageId);
  }
  return pages;
}

/**
 * The pages whose text waits behind the changes kept here now: those
 * pagesWithKeptChangesNow reads, "every" while the outboxes in use can't be
 * read (another tab keeps them past the wait, deviceStoreLock.ts) or none is
 * told yet, and none once they stayed unreadable a while on end, whichever
 * wait read them meanwhile (textWaitOnOtherTabs.ts). The one rule for every
 * way a page's text goes: a tab keeping the store may never let go, and a
 * page's text written here can't wait on it. Before, only a page's own room
 * went on so, each connection counting from its own start: a page left
 * within that time kept its text on this device alone, the background
 * sender waiting for the outbox to come back, with nothing said (2026-12-10:
 * a line typed a second before going Home stayed off the server three
 * minutes, until the stopped tab let go). Untold, every page waits for an
 * outbox to be told, however long: which pages are kept is known only then.
 */
export async function pagesWhoseTextWaits(): Promise<PagesWithKeptChanges> {
  if (told.size === 0) return "every";
  const kept = await pagesWithKeptChangesNow().catch(() => "every" as const);
  if (kept !== "every") {
    unreadable.free();
    return kept;
  }
  if (told.size === 0) return "every";
  return unreadable.kept() ? NO_PAGES : "every";
}

/** Whether an outbox in use is told, so which pages it keeps can be read. */
export function keptChangesTold(): boolean {
  return told.size > 0;
}

/**
 * Settles once an outbox in use tells of a change, READ_AGAIN_MS passed, or
 * `signal` aborts: false when one couldn't be heard.
 */
export function keptChangesMayHaveMoved(signal?: AbortSignal | null): Promise<boolean> {
  return new Promise<void>((resolve) => {
    let stops: (() => void)[] = [];
    let timer = 0;
    const done = () => {
      for (const stop of stops) stop();
      window.clearTimeout(timer);
      signal?.removeEventListener("abort", done);
      resolve();
    };
    stops = [...told].map((outbox) => outbox.subscribeChanges(done));
    timer = window.setTimeout(done, READ_AGAIN_MS);
    signal?.addEventListener("abort", done);
  }).then(() => true, () => false);
}

/**
 * Settles once no outbox in use keeps a change of the page, or once signal is
 * aborted: true when it waited for some. An outbox that can't be read is read
 * again a while, and holds no page once it stayed so (pagesWhoseTextWaits):
 * the page's own room doesn't wait on a tab that may never let go; nor does
 * one that fails to be heard, so it never rejects. Taken at once for none
 * kept, a read that failed for a moment while the tab moved a closed tab's
 * 30,000 lines into the store let their words go ahead of them (2026-12-07).
 */
export async function afterKeptChangesWent(pageId: string, signal?: AbortSignal | null): Promise<boolean> {
  // Which pages are kept is known once an outbox is told: until then, every one waits.
  const untold = told.size === 0;
  for (let held = untold; ; held = true) {
    await outboxTold(signal);
    if (signal?.aborted) return held;
    const kept = await pagesWhoseTextWaits();
    if ((kept !== "every" && !kept.has(pageId)) || signal?.aborted) return held;
    if (!(await keptChangesMayHaveMoved(signal))) return held;
  }
}

// y-websocket's sync message, and in it what carries text: the answer to the room's ask, and an update (y-protocols/sync).
const MESSAGE_SYNC = 0;
const SYNC_STEP_2 = 1;
const SYNC_UPDATE = 2;

function carriesText(data: unknown) {
  const bytes = data instanceof Uint8Array ? data : data instanceof ArrayBuffer ? new Uint8Array(data) : null;
  return bytes !== null && bytes.length > 1 && bytes[0] === MESSAGE_SYNC && (bytes[1] === SYNC_STEP_2 || bytes[1] === SYNC_UPDATE);
}

/**
 * Each connection of a page's room, its first and every one after a return,
 * sends the page's text only once no change of the page is kept here: what it
 * would send meanwhile — the answer to what the room lacks, and the text
 * written since — waits, in its order, while the rest goes (its presence, its
 * ask for the room's text), so the page shows the room's text and people at
 * once. One that waited tells `waited`: the changes it waited for went to a
 * server that may have told no room of them, the room not open there yet, and
 * the page reads what changed since it read (collaboration.ts catchUps). A
 * connection that closes first drops what waited; the next one's answer holds
 * it all again, and the page reads what changed as that one syncs. One closing
 * takes nothing more either, its `close` told only once the server answered it
 * or a wait passed (offline, seconds): the browser throws such a message away
 * and logs an error. Stops with `signal`.
 */
export function holdRoomTextBehindKeptChanges(provider: WebsocketProvider, pageId: string, signal: AbortSignal, waited: () => void) {
  const Socket = provider._WS as typeof WebSocket;
  const send = Socket.prototype.send;
  provider._WS = class extends Socket {
    private waiting: Parameters<WebSocket["send"]>[0][] | null = [];
    constructor(url: string | URL, protocols?: string | string[]) {
      super(url, protocols);
      const closed = new AbortController();
      this.addEventListener("close", () => closed.abort(), { once: true });
      void afterKeptChangesWent(pageId, AbortSignal.any([signal, closed.signal])).then((held) => {
        const waiting = this.waiting ?? [];
        this.waiting = null;
        if (closed.signal.aborted || signal.aborted || this.ending()) return;
        for (const data of waiting) send.call(this, data);
        if (held) waited();
      });
    }

    private ending() {
      return this.readyState === WebSocket.CLOSING || this.readyState === WebSocket.CLOSED;
    }

    send(data: Parameters<WebSocket["send"]>[0]) {
      if (this.ending()) return;
      if (this.waiting && carriesText(data)) this.waiting.push(data);
      else send.call(this, data);
    }
  };
}
