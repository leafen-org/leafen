import { serverPath, serverScopedName } from "@/lib/serverOrigin";
import { workspaceMembershipErrorCodes } from "@/workspaceMembershipWire.generated";

// Which history of the server's data this device's copies are from. A
// restore, or taking one back, gives the server's data a new epoch
// (data_epoch.go): a device whose copies are from before would carry that
// history back in with its writes and live edits, so the server refuses
// them, and the device keeps its copies aside, unsent, until its person
// lets them go and takes the server's anew. Each account keeps its own, as
// each keeps its own copies.

const HEALTH_PATH = "/api/leafen/v1/health";
// A live connection that keeps failing asks the server's epoch at most
// this often.
const CHECK_INTERVAL_MS = 10_000;

type Listener = (epoch: string | null) => void;

const listeners = new Map<string, Set<Listener>>();
const known = new Map<string, string>();
// The accounts whose copies here the server is known to have moved past,
// each with the server's epoch once told. It is the account's, not the
// page's: a sign-in kept here from an earlier server at this address has
// its writes refused when it sends them, which says nothing of an account
// that joins this server in the same page (2026-12-02: one joining by an
// invite link was asked about its copies, and its writes were refused here).
const restored = new Map<string, string | null>();
// The accounts the question about those copies (ServerRestoredDialog) still
// waits to be answered for, shown or held back meanwhile, each with what goes
// on once it is put off. Answered by taking the server's data anew, the page
// opens afresh, and what waited starts again there.
const unanswered = new Map<string, Set<() => void>>();
let lastCheck = 0;

const EPOCH_KEY = "leafen:v2:data-epoch:";

function storageKey(userId: string): string {
  return serverScopedName(`${EPOCH_KEY}${userId}`);
}

// Kept in an epoch's place while one tab lets an account's copies here go: no
// server is in it, so nothing is sent, and what another tab still writes down
// meanwhile isn't kept (copiesLetGoElsewhere).
const LETTING_GO = "letting-go";

// Let go in one tab, an account's copies here are gone for all of them: the
// others start anew too, rather than each asking again (2026-11-05), whether
// they had noticed that the server's data changed or not.
if (typeof window !== "undefined") {
  window.addEventListener("storage", ({ key, newValue }) => {
    const userId = key?.startsWith(EPOCH_KEY) ? key.slice(EPOCH_KEY.length).split("@")[0] : "";
    // Gone on with there, the copies stand: this tab learns of it by its own next request (serverGoesOn).
    if (!userId || !newValue || newValue === LETTING_GO || !copiesLetGoElsewhere(userId)) return;
    window.setTimeout(() => window.location.reload(), Math.random() * 3000);
  });
}

function storedEpoch(userId: string): string | null {
  try {
    return window.localStorage.getItem(storageKey(userId));
  } catch {
    return null;
  }
}

/**
 * The epoch an account's copies here are from, as its writes and live
 * connections name it — kept even once the server is known to have moved
 * on, so the server goes on refusing them until the copies are let go. Null
 * where none is kept yet, which is looked at again each time: a tab opened on
 * the server's settings alone held on to that null after its other tabs had
 * learned the epoch, and sent their changes naming none (2026-12-30).
 */
export function dataEpochFor(userId: string): string | null {
  const held = known.get(userId);
  if (held) return held;
  const stored = storedEpoch(userId);
  if (stored) known.set(userId, stored);
  return stored;
}

/**
 * Whether another tab let the account's copies here go, or is letting them go
 * now: what this one still holds is of the history before, and isn't kept
 * anew beside the server's.
 */
export function copiesLetGoElsewhere(userId: string): boolean {
  const held = known.get(userId), stored = held ? storedEpoch(userId) : null;
  if (!held || !stored || stored === held) return false;
  const went = wentOn(userId);
  return !(went?.to === stored && went.from.includes(held));
}

/** Refuses to keep a change of those copies, as the server refuses one naming their epoch. */
export function refuseCopiesLetGoElsewhere(userId: string): void {
  if (!copiesLetGoElsewhere(userId)) return;
  throw Object.assign(new Error("This device's copies were let go in another tab."), { status: 409, code: workspaceMembershipErrorCodes.dataEpochChanged });
}

const learning = new Map<string, Promise<string | null>>();

/**
 * The epoch an account's copies here are from, learned from the server first
 * where this device keeps none yet: nothing written here goes out unnamed. Null
 * only when the server doesn't tell.
 */
export function learnedDataEpoch(userId: string): Promise<string | null> {
  const kept = dataEpochFor(userId);
  if (kept) return Promise.resolve(kept);
  const asking = learning.get(userId);
  if (asking) return asking;
  const learned = askServerDataEpoch().then((epoch) => {
    if (epoch && !dataEpochFor(userId)) rememberDataEpoch(userId, epoch);
    return dataEpochFor(userId);
  }).finally(() => learning.delete(userId));
  learning.set(userId, learned);
  return learned;
}

/** Keeps the epoch an account's copies here are now from. */
export function rememberDataEpoch(userId: string, epoch: string): void {
  try {
    window.localStorage.setItem(storageKey(userId), epoch);
  } catch {
    // A device that can't keep it learns it again at the next start.
  }
  known.set(userId, epoch);
  restored.delete(userId);
}

/**
 * Lets an account's copies here go and keeps the epoch the server's data, taken
 * anew, is in. This device's other tabs keep nothing more from the moment it
 * begins; one that can't be finished leaves the copies' epoch as it was.
 */
export async function takeDataEpochAnew(userId: string, epoch: string, letGo: () => Promise<void>): Promise<void> {
  const before = dataEpochFor(userId);
  const keep = (value: string) => { try { window.localStorage.setItem(storageKey(userId), value); } catch { /* Told apart by this tab alone. */ } };
  keep(LETTING_GO);
  try {
    await letGo();
  } catch (error) {
    if (before) keep(before);
    throw error;
  }
  rememberDataEpoch(userId, epoch);
}

// A standby that took the server's data over goes on from the history the
// copies here are from (internal/app/data_goes_on.go): they aren't asked about,
// and go on with it. What the server before answered and this one may lack goes
// again first (onServerGoesOn: answeredLately.ts, the pages' text), and what is
// written meanwhile waits for that. Noted for this device's other tabs, whose
// copies are the same, and until it is done, for a tab closed in between.
type WentOn = { from: string[]; to: string; lacksSince: number; done: boolean };
const WENT_ON_KEY = "leafen:v2:data-went-on:";
const goingOn = new Map<string, Promise<void>>();
const goesOnWork = new Map<string, Set<(lacksSince: number) => Promise<void>>>();
const wentOnListeners = new Map<string, Set<() => void>>();

function wentOn(userId: string): WentOn | null {
  try {
    const noted = JSON.parse(window.localStorage.getItem(serverScopedName(`${WENT_ON_KEY}${userId}`)) ?? "null") as Partial<WentOn> | null;
    return Array.isArray(noted?.from) && typeof noted.to === "string" ? { from: noted.from, to: noted.to, lacksSince: Number(noted.lacksSince) || 0, done: noted.done === true } : null;
  } catch {
    return null;
  }
}

function noteWentOn(userId: string, noted: WentOn): void {
  try {
    window.localStorage.setItem(serverScopedName(`${WENT_ON_KEY}${userId}`), JSON.stringify(noted));
  } catch {
    // This tab goes on all the same.
  }
}

/**
 * Goes on with a server whose data goes on from the history the account's
 * copies here are from, in the epoch named now, which may lack what was taken
 * since `lacksSince` (0 for nothing). Settles once what it may lack went.
 */
export function serverGoesOn(userId: string, epoch: string, lacksSince: number): Promise<void> {
  const from = dataEpochFor(userId);
  const going = goingOn.get(userId);
  if (!from || from === epoch) return going ?? Promise.resolve();
  const before = wentOn(userId);
  // Asked away from the server over more than one takeover, the earliest moment stands.
  const since = before?.to === from && !before.done && before.lacksSince ? Math.min(before.lacksSince, lacksSince || before.lacksSince) : lacksSince;
  const noted: WentOn = { from: [...(before?.to === from || before?.to === epoch ? before.from : []), from].slice(-16), to: epoch, lacksSince: since, done: false };
  noteWentOn(userId, noted);
  rememberDataEpoch(userId, epoch);
  // Yet another server took over while that went on: what is being sent now is asked to go to it, and it all goes once
  // more after (doGoOn), so it isn't waited for here, by one of those sent.
  return going ? Promise.resolve() : doGoOn(userId, noted);
}

function doGoOn(userId: string, noted: WentOn): Promise<void> {
  const work = (async () => {
    // With nothing here to send again yet, it is left to who comes (serverGoesOnUndone).
    const sends = [...goesOnWork.get(userId) ?? []];
    for (let now = noted; ;) {
      for (const send of sends) await send(now.lacksSince);
      const after = wentOn(userId) ?? now;
      if (after.to === now.to || after.done) break;
      now = after;
    }
    if (sends.length) noteWentOn(userId, { ...wentOn(userId) ?? noted, done: true });
  })().finally(() => {
    goingOn.delete(userId);
    for (const listener of [...wentOnListeners.get(userId) ?? []]) listener();
  });
  goingOn.set(userId, work);
  return work;
}

/** What goes again before anything else once a server goes on from the one before; the returned function stops it. */
export function onServerGoesOn(userId: string, send: (lacksSince: number) => Promise<void>): () => void {
  const own = goesOnWork.get(userId) ?? new Set();
  goesOnWork.set(userId, own);
  own.add(send);
  return () => { own.delete(send); };
}

/** While what the server may lack goes again, its end; null otherwise. */
export function dataGoingOn(userId: string): Promise<void> | null {
  return goingOn.get(userId)?.catch(() => undefined) ?? null;
}

/** Hears that the account's copies went on with the server's new epoch, which a live connection then names. */
export function onServerWentOn(userId: string, listener: () => void): () => void {
  const own = wentOnListeners.get(userId) ?? new Set();
  wentOnListeners.set(userId, own);
  own.add(listener);
  return () => { own.delete(listener); };
}

/** Goes on where a tab closed before all the server may lack went. */
export function serverGoesOnUndone(userId: string): void {
  const noted = wentOn(userId);
  if (noted && !noted.done && noted.to === dataEpochFor(userId) && !goingOn.has(userId)) void Promise.resolve().then(() => doGoOn(userId, noted)).catch(() => undefined);
}

// The epochs the server said its data goes on from, by its own, as its health answer tells them.
const goesOnFrom = new Map<string, ReadonlyMap<string, number>>();

/** The server's epoch, met with the one the account's copies here are from: the same, gone on from it, or another history. */
function meetServerEpoch(userId: string, epoch: string): void {
  const kept = dataEpochFor(userId);
  if (!kept || kept === epoch) return;
  const lacksSince = goesOnFrom.get(epoch)?.get(kept);
  if (lacksSince !== undefined) void serverGoesOn(userId, epoch, lacksSince).catch(() => undefined);
  else reportServerRestored(userId, epoch);
}

/** Whether the server is known to be in another history than an account's copies here. */
export function serverWasRestored(userId: string | null | undefined): boolean {
  return userId ? restored.has(userId) : false;
}

/** The server's epoch, once a restore was noticed for an account and it was told. */
export function restoredServerEpoch(userId: string): string | null {
  return restored.get(userId) ?? null;
}

/** Tells an account's listeners that the server's data is in another history than its copies. */
export function reportServerRestored(userId: string, epoch: string | null): void {
  const before = restored.get(userId) ?? null;
  const changed = !restored.has(userId) || (epoch !== null && epoch !== before);
  restored.set(userId, epoch ?? before);
  if (!changed) return;
  if (!unanswered.has(userId)) unanswered.set(userId, new Set());
  for (const listener of [...listeners.get(userId) ?? []]) listener(epoch ?? before);
}

/**
 * Brings back the question of what to do with an account's copies, once
 * its notice was put off ("나중에"), as the paused notice offers it.
 */
export function askAboutRestoredServer(userId: string): void {
  if (!restored.has(userId)) return;
  if (!unanswered.has(userId)) unanswered.set(userId, new Set());
  for (const listener of [...listeners.get(userId) ?? []]) listener(restored.get(userId) ?? null);
}

/** The question about an account's copies was put off ("나중에"): what waited behind it goes on. */
export function restoredQuestionPutOff(userId: string): void {
  const waiting = unanswered.get(userId);
  unanswered.delete(userId);
  for (const goOn of waiting ?? []) goOn();
}

/**
 * Resolves once no question about an account's copies comes first, for a
 * window the app opens by itself as the page starts (a link this browser
 * didn't use, App.tsx): the server is asked which history its data is in, as
 * the product may not have learned it yet, and where it moved on the question
 * shows now, alone. Put off, this resolves; the server's data taken anew, the
 * page opens afresh and asks again there.
 */
export async function afterRestoredQuestion(userId: string): Promise<void> {
  const kept = dataEpochFor(userId);
  if (kept && !restored.has(userId)) {
    const epoch = await askServerDataEpoch();
    if (epoch && dataEpochFor(userId) === kept) meetServerEpoch(userId, epoch);
  }
  const waiting = unanswered.get(userId);
  if (waiting) await new Promise<void>((resolve) => { waiting.add(resolve); });
}

// Whether the question about the copies is on screen: the paused notice
// waits behind it, so the same thing isn't said twice (2026-11-06), and
// shows once it is put off.
let questionShown = false;
const questionListeners = new Set<(shown: boolean) => void>();

export function setRestoredQuestionShown(shown: boolean): void {
  if (questionShown === shown) return;
  questionShown = shown;
  for (const listener of questionListeners) listener(shown);
}

export function restoredQuestionShown(): boolean {
  return questionShown;
}

export function onRestoredQuestionShown(listener: (shown: boolean) => void): () => void {
  questionListeners.add(listener);
  return () => {
    questionListeners.delete(listener);
  };
}

/** Listens for the server found in another history than an account's copies here. */
export function onServerRestored(userId: string, listener: Listener): () => void {
  const own = listeners.get(userId) ?? new Set<Listener>();
  listeners.set(userId, own);
  own.add(listener);
  return () => {
    own.delete(listener);
    if (own.size === 0 && listeners.get(userId) === own) listeners.delete(userId);
  };
}

/** Whether this page listens for an account's copies found from another history: its signed-in screen is up. */
export function listensForServerRestored(userId: string): boolean {
  return (listeners.get(userId)?.size ?? 0) > 0;
}

/**
 * What the server's start of a session says its epoch is: the first one an
 * account sees on this device is kept, another than the kept one means
 * the server was restored.
 */
export function observeServerDataEpoch(userId: string, epoch: string | undefined): void {
  if (!epoch) return;
  const kept = dataEpochFor(userId);
  if (!kept) {
    rememberDataEpoch(userId, epoch);
    return;
  }
  meetServerEpoch(userId, epoch);
}

/**
 * Asks the server which history its data is in, on a screen that reads none of
 * the pages: the server's settings, opened or connected again, ask here
 * about copies from before a restore at once, not at the first press the
 * server refuses (2026-12-30).
 */
export function askServerHistory(userId: string): void {
  void askServerDataEpoch().then((epoch) => observeServerDataEpoch(userId, epoch ?? undefined));
}

// The window that had the server restored (or the restore undone) — from
// Settings (restoredPlace.ts), or from a new server's first screen, signed in
// as it comes back (SetupRestore.tsx) — notes the epoch its copies are from
// and the one the server came back with, as the server answers again; on
// opening afresh there it takes the server's new
// data without asking, when this device holds nothing the server never got
// (ServerRestoredDialog). Any other window, or device, asks.
const RESTORE_CHOSEN_LASTS_MS = 10 * 60 * 1000;

function restoreChosenKey(userId: string): string {
  return serverScopedName(`leafen:v2:restore-chosen:${userId}`);
}

/** Notes that this window had the server restored, back as epoch now. */
export function noteRestoreChosenHere(userId: string, epoch: string | null): void {
  const from = dataEpochFor(userId);
  try {
    if (!from || !epoch || epoch === from) {
      window.localStorage.removeItem(restoreChosenKey(userId));
      return;
    }
    window.localStorage.setItem(restoreChosenKey(userId), JSON.stringify({ from, to: epoch, at: Date.now() }));
  } catch {
    // A window that can't note it asks, as any other.
  }
}

const restoreChosenTaken = new Set<string>();

/**
 * Whether this window had the server restored, from the copies this device
 * holds, to the epoch it is known to be in now (or not known yet). The note
 * is let go once read; what it said holds for the rest of this page's life.
 */
export function takeRestoreChosenHere(userId: string): boolean {
  if (restoreChosenTaken.has(userId)) return true;
  type Noted = { from?: unknown; to?: unknown; at?: unknown } | null;
  const noted = ((): Noted => {
    try {
      const raw = window.localStorage.getItem(restoreChosenKey(userId));
      if (raw === null) return null;
      window.localStorage.removeItem(restoreChosenKey(userId));
      return JSON.parse(raw) as Noted;
    } catch {
      return null;
    }
  })();
  // A refused write may tell of the restore before the server's epoch is
  // known here: the note's own epoch then stands for it.
  const restoredEpoch = restoredServerEpoch(userId);
  const chosen = noted?.from === dataEpochFor(userId) && (restoredEpoch === null || noted?.to === restoredEpoch)
    && typeof noted?.to === "string" && typeof noted?.at === "number" && Date.now() - noted.at < RESTORE_CHOSEN_LASTS_MS;
  if (chosen) restoreChosenTaken.add(userId);
  return chosen;
}

/** The server's epoch as its health answer tells it, or null. */
export async function readServerDataEpoch(signal?: AbortSignal): Promise<string | null> {
  const response = await fetch(serverPath(HEALTH_PATH), { cache: "no-store", signal });
  if (!response.ok) return null;
  const body = await response.json().catch(() => null) as { dataEpoch?: unknown; dataGoesOnFrom?: unknown } | null;
  const epoch = typeof body?.dataEpoch === "string" && body.dataEpoch ? body.dataEpoch : null;
  if (epoch && Array.isArray(body?.dataGoesOnFrom)) {
    goesOnFrom.set(epoch, new Map((body.dataGoesOnFrom as { epoch?: unknown; lacksSince?: unknown }[]).map((from) => [String(from?.epoch), Number(from?.lacksSince) || 0])));
  }
  return epoch;
}

/**
 * Asks the server's epoch when an account's live connection fails, as a
 * refused one tells nothing else: a server restored meanwhile refuses it
 * for good.
 */
export function checkServerDataEpochSoon(userId: string): void {
  const now = Date.now();
  const expected = dataEpochFor(userId);
  if (!expected || restored.has(userId) || now - lastCheck < CHECK_INTERVAL_MS) return;
  lastCheck = now;
  void readServerDataEpoch().then((epoch) => {
    if (epoch && dataEpochFor(userId) === expected) meetServerEpoch(userId, epoch);
  }).catch(() => undefined);
}

// A sign-in the server no longer takes may have ended with the server's data:
// a restore, or another server's data brought in, keeps only the sign-ins
// that data held. Then the sign-in screen says the server's data changed,
// not only that the login ended, and signing in again brings the question
// about this device's copies (ServerRestoredDialog), as for a sign-in the
// restore kept. The server is asked briefly; unanswered, the login ended.
const DATA_CHANGED_ASK_MS = 2_000;
const dataChangedAsked = new Map<string, Promise<boolean>>();

/** The server's epoch, or null when it doesn't tell it in a moment. */
function askServerDataEpoch(): Promise<string | null> {
  const controller = new AbortController();
  const timer = window.setTimeout(() => controller.abort(), DATA_CHANGED_ASK_MS);
  return readServerDataEpoch(controller.signal).catch(() => null).finally(() => window.clearTimeout(timer));
}

/** Whether the server's data is in another history than the copies this account keeps here. */
export function serverDataChangedFor(userId: string): Promise<boolean> {
  const kept = dataEpochFor(userId);
  if (!kept) return Promise.resolve(false);
  // The requests a sign-in's end refuses at once ask once.
  const asking = dataChangedAsked.get(userId);
  if (asking) return asking;
  const asked = askServerDataEpoch().then((epoch) => epoch !== null && epoch !== kept && !goesOnFrom.get(epoch)?.has(kept))
    .finally(() => dataChangedAsked.delete(userId));
  dataChangedAsked.set(userId, asked);
  return asked;
}
