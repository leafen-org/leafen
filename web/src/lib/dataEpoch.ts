import { serverPath, serverScopedName } from "@/lib/serverOrigin";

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
const known = new Map<string, string | null>();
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

// Let go in one tab, an account's copies here are gone for all of them: the
// others start anew too, rather than each asking again (2026-11-05).
if (typeof window !== "undefined") {
  window.addEventListener("storage", ({ key, newValue }) => {
    const userId = key?.startsWith(EPOCH_KEY) ? key.slice(EPOCH_KEY.length).split("@")[0] : "";
    if (!userId || !newValue || !restored.has(userId)) return;
    const epoch = restored.get(userId) ?? null;
    if (epoch !== null && newValue !== epoch) return;
    window.setTimeout(() => window.location.reload(), Math.random() * 3000);
  });
}

/**
 * The epoch an account's copies here are from, as its writes and live
 * connections name it — kept even once the server is known to have moved
 * on, so the server goes on refusing them until the copies are let go.
 */
export function dataEpochFor(userId: string): string | null {
  if (!known.has(userId)) {
    let stored: string | null = null;
    try {
      stored = window.localStorage.getItem(storageKey(userId));
    } catch {
      stored = null;
    }
    known.set(userId, stored);
  }
  return known.get(userId) ?? null;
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
    if (epoch && epoch !== kept && dataEpochFor(userId) === kept) reportServerRestored(userId, epoch);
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
  if (kept !== epoch) reportServerRestored(userId, epoch);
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
  const body = await response.json().catch(() => null) as { dataEpoch?: unknown } | null;
  return typeof body?.dataEpoch === "string" && body.dataEpoch ? body.dataEpoch : null;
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
    if (epoch && dataEpochFor(userId) === expected && epoch !== expected) reportServerRestored(userId, epoch);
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
  const asked = askServerDataEpoch().then((epoch) => epoch !== null && epoch !== kept)
    .finally(() => dataChangedAsked.delete(userId));
  dataChangedAsked.set(userId, asked);
  return asked;
}
