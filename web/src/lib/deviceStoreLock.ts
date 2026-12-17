// A person's store on this device — the changes kept for the server (the
// outbox) and the copies kept to open without it (the record cache) — is
// used by one tab at a time, under one Web Lock. A tab waits for it only so
// long: another tab left holding it (2026-10-16: a tab open across a server
// upgrade held it, and a new tab's first screen waited on it forever) then
// doesn't hold this one up. Having waited once, a tab's next steps ask only
// briefly until they have the lock again, so a stopped tab doesn't cost every
// step the same wait (2026-11-05: five seconds each held a page's body and
// what was typed on it). The step fails as an unavailable store does — the
// server's answer is read without the kept copy, and a change goes straight
// to the server — and the next step asks for the lock again.
//
// The wait is for another tab only (giveUpPastOthers): the time this tab's
// own steps hold the store, and the time its own thread was too busy to look,
// don't count against it. A step of this tab waits as long as the steps
// before it here take; a change is never dropped because this tab was still
// keeping a large copy (2026-11-19: offline, a 100 x 300 table pasted drew on
// screen, the page's copy held the store four to ten seconds, the change gave
// up its keep after one, went to the unreachable server and was gone once
// back).
//
// The store's database is waited for so too: a tab stopped (in the debugger,
// frozen or busy) in the middle of one of its transactions holds the database
// though not the lock, and every other tab's changes waited on it as long
// (2026-11-08: over 40 seconds, none of them sent meanwhile). A transaction
// that started is this tab's own work, however long it takes.
//
// The lane that sends what the outbox keeps is one tab's at a time as well,
// but one that keeps it past the wait has it taken over (2026-11-08: a
// stopped tab held it, and another tab's kept changes waited behind it while
// its new ones went past them out of order). The tab taking it over sends
// what the outbox keeps in its order; the one it was taken from hears so and
// stops before its next change, and a change both sent the server takes once,
// by its mutation.
//
// While a tab sends what the outbox keeps, or takes in what tabs gone left
// (asStoreWorkNobodyAwaits), its steps wait longer for another tab's
// (SENDING_STORE_WAIT_MS): nobody waits on them, and one given up leaves
// what the server took kept on the device till its turn goes again, or what
// a tab left out of the store, its lines off the server, a minute or two.
// A tab busy with its own work hands the store on only between its steps,
// each held as long as its thread is busy, one queued behind the other:
// the sending tab's steps, giving up after a second, and after the first
// one a tenth of one, never had it (2026-12-08: a page just reloaded on
// 30,000 lines kept the store for its copy two minutes on, step after step,
// as the tab beside had sent them all; the 30 parts the server held stayed
// kept on the device, counted as waiting, those two minutes). A tab whose
// thread was busy most of the time it waited for the lane doesn't take it
// over: it would send no sooner than the tab that has it (2026-12-08, the
// Windows app: that page took the lane over from the tab sending and held
// it, drawing, a minute and a half with nothing sent, though the server
// still lacked some of the lines). It takes it over once it is free half the
// time, or once it waited the takeover's wait several times over, as from a
// tab stopped.
//
// It takes the lane over only from a holder that doesn't answer when asked
// (the lane's voice, deviceStoreLaneWatch.ts) — stopped, its thread stuck,
// or gone — one whose thread was busy most of the last moments (it sends no
// sooner than this tab, free), or one that held it past LIVE_HOLDER_MOST_MS.
// A holder that answers free is sending, waiting for the server's answer or
// the store: taken from it, the change it was on went twice, and the lane
// went back two seconds on, over and over (2026-12-08: a page busy drawing
// and the tab beside it traded the lane so, each sending again what the
// other had sent).

const DEVICE_STORE_LOCK_WAIT_MS = 1_000;
const HELD_LOCK_WAIT_MS = 100;
const HELD_LOCK_REMEMBERED_MS = 10_000;
const DATABASE_WAIT_MS = 1_000;
const HELD_DATABASE_WAIT_MS = 300;
const SENDING_STORE_WAIT_MS = 5_000;
const LANE_TAKEOVER_MS = 2_000;
const BUSY_LANE_TAKEOVER_MS = 5 * LANE_TAKEOVER_MS;
const LIVE_HOLDER_MOST_MS = 60_000;
const LANE_ANSWER_WAIT_MS = 1_000;
const BUSY_SHARE_MS = LANE_TAKEOVER_MS;
/** A tab's thread busy more than this share of the last moments sends no sooner than one free (recentBusyShare). */
export const BUSY_MOST_SHARE = 0.5;
const STORE_KEPT_AGAIN_MS = 500;
const STORE_KEPT_AGAIN_MAX_MS = 2_000;
// The lanes this tab holds now, sending what the outbox keeps, and the other store work it does that nobody waits on.
let sending = 0;
const heldUntil = new Map<string, number>();
// When a step of this tab last gave up on the store, kept elsewhere past the wait.
let keptAt = Number.NEGATIVE_INFINITY;
const databaseHeldUntil = new Map<string, number>();
// What of the store this tab's own steps hold now — the lock, the lane, the
// database in a transaction — and when they last let each go, with the time
// this tab's thread was too busy to look by then (busyTime).
const holdingHere = new Map<string, number>();
const letGoHere = new Map<string, { at: number; busy: number }>();
// How long this tab's thread was too busy to look while a step waited or it
// held a lane: a look every BUSY_LOOK_MS, each one's time past its due
// (beyond a frame's slack) busy. A hidden page's looks are put off by the
// browser, not its thread.
const BUSY_LOOK_MS = 50;
const BUSY_LOOK_SLACK_MS = 20;
let busyMs = 0;
let waiting = 0;
let busyLookDue = 0;
let busyLook: ReturnType<typeof setTimeout> | undefined;
// The lanes this tab holds: its thread is looked at then too, for the share of
// the last moments it was busy (recentBusyShare), from these samples of busyTime.
let lanesHeld = 0;
const busySamples: { at: number; busy: number }[] = [];

/**
 * How this tab speaks of the lanes with the other tabs (deviceStoreLaneWatch.ts,
 * which gives it as it loads): whether it waits for one or holds it, and its
 * question to another tab holding one — that tab's time holding it and the
 * share of the last moments its thread was busy (recentBusyShare), or
 * undefined once `waitFor` ended the wait with no holder answering. Without
 * it, a lane kept past the wait is taken over as from a holder that doesn't
 * answer.
 */
export interface DeviceStoreLaneVoice {
  askHolder(name: string, waitFor: (end: () => void) => () => void): Promise<{ busy: number; heldMs: number } | undefined>;
  holding(name: string): () => void;
  waiting(name: string): () => void;
}

let voice: DeviceStoreLaneVoice | null = null;

/** Gives this tab its voice on the lanes. */
export function speakOfLanes(given: DeviceStoreLaneVoice): void {
  voice = given;
}

export interface DeviceStoreLockManager {
  request<T>(
    name: string,
    options: { mode: "exclusive"; signal?: AbortSignal; steal?: boolean },
    callback: () => Promise<T>,
  ): Promise<T>;
}

function waitExceeded(): DOMException {
  return new DOMException("Another tab kept this device's store past the wait.", "TimeoutError");
}

function lookOverdue(): number {
  if (busyLook === undefined || globalThis.document?.visibilityState === "hidden") return 0;
  return Math.max(0, Date.now() - busyLookDue - BUSY_LOOK_SLACK_MS);
}

/** The time this tab's thread has been too busy to look so far, while any step waited or it held a lane. */
function busyTime(): number {
  return busyMs + lookOverdue();
}

function lookOnBusy(): void {
  busyLookDue = Date.now() + BUSY_LOOK_MS;
  busyLook = setTimeout(() => {
    busyMs += lookOverdue();
    busyLook = undefined;
    const at = Date.now();
    busySamples.push({ at, busy: busyMs });
    while (busySamples.length > 1 && busySamples[1].at <= at - BUSY_SHARE_MS) busySamples.shift();
    if (waiting > 0 || lanesHeld > 0) lookOnBusy();
    else busySamples.length = 0;
  }, BUSY_LOOK_MS);
}

/** Looks at this tab's thread from now on, while a step waits or it holds a lane. */
function startLooks(): void {
  if (busyLook !== undefined) return;
  if (busySamples.length === 0) busySamples.push({ at: Date.now(), busy: busyTime() });
  lookOnBusy();
}

/**
 * The share of the last moments (BUSY_SHARE_MS) this tab's thread was too
 * busy to look, 0 to 1, while it waits for the store or holds a lane: one
 * busy most of them sends no sooner than a tab beside it free.
 */
export function recentBusyShare(): number {
  const from = busySamples[0];
  const span = from ? Date.now() - from.at : 0;
  return span > 0 ? Math.min(1, Math.max(0, (busyTime() - from.busy) / span)) : 0;
}

function holdHere(key: string): void {
  holdingHere.set(key, (holdingHere.get(key) ?? 0) + 1);
}

function letGoOf(key: string): void {
  const left = (holdingHere.get(key) ?? 1) - 1;
  if (left > 0) holdingHere.set(key, left);
  else holdingHere.delete(key);
  letGoHere.set(key, { at: Date.now(), busy: busyTime() });
}

/**
 * Calls `giveUp` once `wait` passed with `key` held by another tab only.
 * While this tab holds it the wait goes on; once this tab let it go, what
 * holds it next has the whole wait from then; and the time this tab's thread
 * was too busy to look (busyTime) doesn't count, as what the lock or the
 * database answers this tab waits behind that work to be heard (2026-12-07:
 * a page drawing 30,000 lines just pasted, its thread busy nine tenths of
 * each second, gave up its own steps — the lock granted to it, the database
 * answering it — on looks only a tenth of a second late, and keeps of its
 * changes and of its copy with them, no other tab holding the store over
 * a sixth of a second). Returns what ends the watch.
 */
function giveUpPastOthers(key: string, wait: number, giveUp: () => void): () => void {
  let timer: ReturnType<typeof setTimeout> | undefined;
  let ended = false;
  const started = { at: Date.now(), busy: busyTime() };
  waiting += 1;
  startLooks();
  const end = () => {
    if (ended) return;
    ended = true;
    waiting -= 1;
    clearTimeout(timer);
  };
  const lookIn = (after: number) => {
    timer = setTimeout(() => {
      if (ended) return;
      const letGo = letGoHere.get(key);
      const from = letGo && letGo.at > started.at ? letGo : started;
      const free = Date.now() - from.at - (busyTime() - from.busy);
      if (holdingHere.has(key)) lookIn(wait);
      else if (free < wait) lookIn(wait - free);
      else {
        end();
        giveUp();
      }
    }, after);
  };
  lookIn(wait);
  return end;
}

/** A signal another tab's holding `key` past the wait aborts (giveUpPastOthers). */
function abortedPastOthers(key: string, wait: number): { signal?: AbortSignal; stop: () => void } {
  if (typeof AbortController !== "function") return { stop: () => undefined };
  const waiting = new AbortController();
  return { signal: waiting.signal, stop: giveUpPastOthers(key, wait, () => waiting.abort(waitExceeded())) };
}

/**
 * Runs `work` holding the store's lock, once it's had within the wait — longer
 * for a step a person asked for (the passphrase lock's custody).
 */
export async function requestDeviceStoreLock<T>(
  locks: DeviceStoreLockManager,
  name: string,
  work: () => Promise<T>,
  waitMs?: number,
): Promise<T> {
  const wait = waitMs ?? (sending > 0 ? SENDING_STORE_WAIT_MS
    : Date.now() < (heldUntil.get(name) ?? 0) ? HELD_LOCK_WAIT_MS : DEVICE_STORE_LOCK_WAIT_MS);
  const { signal, stop } = abortedPastOthers(name, wait);
  try {
    return await locks.request(name, signal ? { mode: "exclusive", signal } : { mode: "exclusive" }, async () => {
      stop();
      heldUntil.delete(name);
      holdHere(name);
      try {
        return await work();
      } finally {
        letGoOf(name);
      }
    });
  } catch (error) {
    if (isDeviceStoreLockWaitExceeded(error)) {
      keptAt = Date.now();
      heldUntil.set(name, keptAt + HELD_LOCK_REMEMBERED_MS);
    }
    throw error;
  } finally {
    stop();
  }
}

/**
 * Runs `work` holding the outbox's sending lane, taking it over from another
 * tab that kept it past the wait and sends no sooner — it doesn't answer, or
 * answers busy; this tab's own work keeping it, which goes on as this tab
 * runs, is waited for. `taken`
 * tells the work that another tab took the lane over meanwhile: it ends
 * before its next change, and what it did stands.
 */
export async function requestDeviceStoreLane<T>(
  locks: DeviceStoreLockManager,
  name: string,
  work: (taken: AbortSignal) => Promise<T>,
): Promise<T> {
  const taken = new AbortController();
  let working: Promise<T> | null = null;
  // At the lane, waiting for it and then holding it, this tab answers when asked.
  const waits = voice?.waiting(name) ?? (() => undefined);
  const hold = async (options: { mode: "exclusive"; signal?: AbortSignal; steal?: boolean }) => {
    let holds = null as (() => void) | null;
    try {
      return await locks.request(name, options, () => {
        holdHere(name);
        holds = voice?.holding(name) ?? (() => undefined);
        waits();
        sending += 1;
        lanesHeld += 1;
        startLooks();
        return working = work(taken.signal);
      });
    } catch (error) {
      if (!working) throw error;
      // Taken over while working (or the work failed): it ends on its own.
      taken.abort(error);
      return working;
    } finally {
      if (holds) {
        letGoOf(name);
        sending -= 1;
        lanesHeld -= 1;
        holds();
      }
    }
  };
  // The time this tab's thread was free while it waited, over every wait.
  let freeWaited = 0;
  try {
    for (;;) {
      const round = { at: Date.now(), busy: busyTime() };
      const { signal, stop } = abortedPastOthers(name, LANE_TAKEOVER_MS);
      if (!signal) return await hold({ mode: "exclusive" });
      try {
        return await hold({ mode: "exclusive", signal });
      } catch (error) {
        // Only a wait for the lane goes on here; the work's own failure is the step's.
        if (working || !isDeviceStoreLockWaitExceeded(error)) throw error;
      } finally {
        stop();
      }
      const busy = busyTime() - round.busy;
      const free = Date.now() - round.at - busy;
      freeWaited += free;
      if (holdingHere.has(name) || (busy > free && freeWaited < BUSY_LANE_TAKEOVER_MS)) continue;
      // A holder that answers, its thread free most of the last moments,
      // sends; this tab waits its turn behind it, the answer's wait counting
      // only the time this tab's thread was free.
      const holder = await voice?.askHolder(name, (end) => giveUpPastOthers(`answer:${name}`, LANE_ANSWER_WAIT_MS, end));
      if (holder && holder.heldMs < LIVE_HOLDER_MOST_MS && holder.busy <= BUSY_MOST_SHARE) continue;
      return await hold({ mode: "exclusive", steal: true });
    }
  } finally {
    waits();
  }
}

/**
 * Runs `work`, work on the store nobody waits on — what tabs gone left going
 * in — its steps waiting for another tab's as the sending tab's do.
 */
export async function asStoreWorkNobodyAwaits<T>(work: () => Promise<T>): Promise<T> {
  sending += 1;
  try {
    return await work();
  } finally {
    sending -= 1;
  }
}

/** How long one of the store's database transactions may wait for the database before it is given up. */
export function deviceStoreDatabaseWaitMs(name: string): number {
  if (sending > 0) return SENDING_STORE_WAIT_MS;
  return Date.now() < (databaseHeldUntil.get(name) ?? 0) ? HELD_DATABASE_WAIT_MS : DATABASE_WAIT_MS;
}

/**
 * Watches a transaction on the store's database `name`, which `giveUp` gives
 * up once it waited past the wait for the database another tab holds. Once
 * one of its requests is answered it started: it is this tab's own work from
 * then, however long it takes, and this tab's others wait for it as for this
 * tab's hold of the lock (giveUpPastOthers). Returns what to call once the
 * transaction ended.
 */
export function watchDeviceStoreTransaction(name: string, transaction: IDBTransaction, giveUp: () => void): () => void {
  const key = `database:${name}`;
  const stop = giveUpPastOthers(key, deviceStoreDatabaseWaitMs(name), giveUp);
  let started = false;
  const start = () => {
    if (started) return;
    started = true;
    stop();
    holdHere(key);
  };
  // A request's answer goes through its transaction on its way to it.
  const listens = typeof transaction.addEventListener === "function";
  if (listens) {
    transaction.addEventListener("success", start, { capture: true });
    transaction.addEventListener("error", start, { capture: true });
  }
  return () => {
    stop();
    if (listens) {
      transaction.removeEventListener("success", start, { capture: true });
      transaction.removeEventListener("error", start, { capture: true });
    }
    if (started) letGoOf(key);
  };
}

/**
 * Notes a transaction given up past the wait, so the next ones wait only
 * briefly, and returns the error its step fails with: the one a step that
 * waited for the lock past the wait fails with.
 */
export function deviceStoreDatabaseKept(name: string): DOMException {
  keptAt = Date.now();
  databaseHeldUntil.set(name, keptAt + HELD_LOCK_REMEMBERED_MS);
  return waitExceeded();
}

/** Notes a transaction that ended within the wait: the database is free again. */
export function deviceStoreDatabaseFree(name: string): void {
  databaseHeldUntil.delete(name);
}

/** Whether a step failed because another tab kept the store's lock or database past the wait. */
export function isDeviceStoreLockWaitExceeded(error: unknown): boolean {
  return error instanceof DOMException && error.name === "TimeoutError";
}

/** The name of a step's failure that is the device's store's own (OutboxDurabilityError, outboxSettlementCoordinator.ts). */
export const DEVICE_STORE_FAILED = "OutboxDurabilityError";

/**
 * Whether a step failed because the device's store can't be had now: kept by
 * another tab past the wait, or failed itself (DEVICE_STORE_FAILED) — its
 * connection gone, no room, its owner closing. That says nothing of the change it was to keep: only the server's
 * answer and this device's own checks refuse a change, and one the store
 * can't take goes to the server as with no store.
 */
export function isDeviceStoreOut(error: unknown): boolean {
  return isDeviceStoreLockWaitExceeded(error) || (error instanceof Error && error.name === DEVICE_STORE_FAILED);
}

/**
 * Whether a turn of work on the store that began at `began` (Date.now()) met
 * it kept elsewhere past the wait: it failed so, or it ended with more to do
 * — not waiting for the server — while a step of this tab gave up so
 * meanwhile, such as taking off what the server took.
 */
export function metDeviceStoreKept(began: number, outcome: { error: unknown } | { deferred?: boolean; hasMore: boolean }): boolean {
  if ("error" in outcome) return isDeviceStoreLockWaitExceeded(outcome.error);
  return outcome.hasMore && !outcome.deferred && keptAt >= began;
}

/**
 * A turn nobody awaits — the changes kept here going on after one the server
 * answered late, after what a page left went in — that met the store kept
 * elsewhere (metDeviceStoreKept) goes again soon by itself: half a second
 * after, doubling to two, while it meets it so, as the outbox's own turns do
 * (nativePageMutationRecovery.ts). Nothing else asked for it again till the
 * next try for a server away, half a minute on (2026-12-07: a change the
 * server answered late as a tab beside kept the store fifteen seconds stayed
 * kept on the device, counted as waiting, fifteen seconds after it was let go).
 * Returns what runs it now; its promise ends with the first try, never failing.
 */
export function goesAgainWhileStoreKept(turn: () => Promise<{ deferred?: boolean; hasMore: boolean }>): () => Promise<void> {
  let timer: ReturnType<typeof setTimeout> | undefined;
  let tries = 0;
  const go = (): Promise<void> => {
    const began = Date.now();
    return turn().then((result) => result, (error: unknown) => ({ error })).then((outcome) => {
      if (!metDeviceStoreKept(began, outcome)) {
        tries = 0;
        return;
      }
      if (timer !== undefined) return;
      const delay = Math.min(STORE_KEPT_AGAIN_MAX_MS, STORE_KEPT_AGAIN_MS * 2 ** tries);
      tries += 1;
      timer = setTimeout(() => {
        timer = undefined;
        void go();
      }, delay);
    });
  };
  return go;
}
