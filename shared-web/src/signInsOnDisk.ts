// The sign-ins a browser holds on a server, kept on the disk as well as in the page's storage. localStorage is where
// every page reads them at once and hears another tab's change; but Chrome writes it to the disk a while after it is
// set — a minute and more once a page has set it a few times — and a browser killed meanwhile came back with what it
// had before: signed out just after signing in, or with the token before its renewal, which the server stops taking a
// short while after the newer one is used. Each change is written to IndexedDB too (writtenHere.ts), the sign-in's
// change answered once it is there; and a page starts by taking from there what its storage lost — a sign-in it hasn't,
// or a renewed token of the same sign-in — and nothing else: a sign-in the storage has stands, so one made by a tab of
// an earlier version, which wrote it nowhere else, isn't taken back from an older copy.
// The page waits for that a moment only. Read in a few milliseconds, the disk kept a page waiting for seconds where the
// page before it was left, or loaded again, while the browser was making the database, and nothing was drawn meanwhile:
// past the moment the page goes on with what its storage has, and takes what the disk has once it comes, as a change
// another tab made.
// A sign-in that ended here — signed out of, refused by the server, put aside — is never taken back from the disk. Its
// end goes to the disk as any change does, but a browser that answered no opening of the database kept the change from
// landing, and the page that asked closed first: the disk still had the sign-in, and the next page took it back — a
// sign-in the server had ended, or one whose end never reached it, signed in again. So each sign-in that ends is named,
// by its server sign-in and never by its token, in the page's storage, which every page of the address reads at once,
// the moment the storage lets go of it; what the disk has of one so named goes from the disk instead of coming back.
import type { Session } from "./authWire.generated";
import { sameSignIn, sessionFromStored, tokenGeneration, tokenSessionId } from "./signInTokens";
import { changeKept, diskWaitsFor, readKeptAnswered } from "./writtenHere";

type OnDisk = { session?: string; others?: string };

const stored = (name: string): string | null => {
  try {
    return localStorage.getItem(name);
  } catch {
    return null;
  }
};

// The sign-ins changed since the page began, by their storage name: what the disk had when it was asked is older.
const changed = new Set<string>();

// How long a page starting waits for the disk — and one this tab goes on to from a page the disk kept waiting, as a
// service sends to the sign-in screen —, and how long a sign-in made does. What goes by the disk's word waits what is
// left of the page's while for the disk (writtenHere.ts diskWaitsFor): no more once that ran out, on this page or on
// the one before it.
const START_WAITS_MS = 400;
const WAITED_ALREADY_MS = 60;
const SIGN_IN_WAITS_MS = 3_000;
const after = (ms: number) => new Promise<void>((done) => setTimeout(done, ms));

// The sign-ins that ended here, by their server sign-in: the last few, newest last.
export const SIGN_INS_ENDED = "leafen:v2:sign-ins-ended";
export const SIGN_INS_ENDED_KEPT = 32;
const signInOf = (one: Session) => tokenSessionId(one.token) || one.sessionId || "";

function endedHere(): string[] {
  try {
    const named: unknown = JSON.parse(localStorage.getItem(SIGN_INS_ENDED) ?? "[]");
    return Array.isArray(named) ? named.filter((one): one is string => typeof one === "string") : [];
  } catch {
    return [];
  }
}

/** The sign-ins a server's storage names hold now: the active one, then those beside it. */
function heldIn(sessionKey: string, othersKey: string): Session[] {
  const active = sessionFromStored(stored(sessionKey));
  return [...(active ? [active] : []), ...othersIn(stored(othersKey))];
}

function othersIn(text: string | null | undefined): Session[] {
  try {
    const all: unknown = JSON.parse(text ?? "null");
    return Array.isArray(all) ? all.flatMap((one) => sessionFromStored(JSON.stringify(one)) ?? []) : [];
  } catch {
    return [];
  }
}

/**
 * Writes what the page's storage holds now of a server's sign-ins to the disk, as it is when written: whether it is
 * there. A disk that keeps a page waiting doesn't keep someone from signing in: past a while the sign-in goes on in
 * the storage, its write going on, and the next page puts it on the disk where that was cut off (signInsFromDisk). Of
 * those held `before`, each the storage no longer holds has ended here, and is named so at once. Where an account's
 * sign-in ended the write is waited for as long as anything waits for the disk (writtenHere.ts); a disk that answers no
 * longer keeps the sign-out from being done, the write landing once it does, and the next page not taking it back.
 */
export function signInsToDisk(sessionKey: string, othersKey: string, before: Session[]): Promise<boolean> {
  changed.add(sessionKey);
  const now = heldIn(sessionKey, othersKey);
  const gone = before.map(signInOf).filter((signIn) => signIn && !now.some((one) => signInOf(one) === signIn));
  if (gone.length) {
    try {
      localStorage.setItem(SIGN_INS_ENDED, JSON.stringify([...endedHere().filter((one) => !gone.includes(one)), ...gone].slice(-SIGN_INS_ENDED_KEPT)));
    } catch {
      // A storage that takes nothing kept no sign-in either.
    }
  }
  const written = write(sessionKey, othersKey);
  const ended = before.some(({ user }) => !now.some((one) => one.user.id === user.id));
  return ended ? written : Promise.race([written, after(SIGN_IN_WAITS_MS).then(() => false)]);
}

/** What the disk has of a server's sign-ins but those that ended here. */
function notEnded(disk: OnDisk): OnDisk {
  const ended = endedHere();
  if (!ended.length) return disk;
  const active = sessionFromStored(disk.session);
  const others = othersIn(disk.others);
  const beside = others.filter((one) => !ended.includes(signInOf(one)));
  return {
    ...(disk.session && !(active && ended.includes(signInOf(active))) ? { session: disk.session } : {}),
    ...(disk.others && beside.length === others.length ? { others: disk.others } : beside.length ? { others: JSON.stringify(beside) } : {}),
  };
}

function write(sessionKey: string, othersKey: string): Promise<boolean> {
  return changeKept<string>("leafen-sign-ins", sessionKey, (entries: OnDisk) => {
    const session = stored(sessionKey), others = stored(othersKey);
    if (session === null) delete entries.session;
    else entries.session = session;
    if (others === null) delete entries.others;
    else entries.others = others;
  });
}

/** Forgets a server's sign-ins on the disk: the page's storage no longer holds them. */
export function signInsOffDisk(sessionKey: string): Promise<boolean> {
  changed.add(sessionKey);
  return changeKept<string>("leafen-sign-ins", sessionKey, (entries: OnDisk) => {
    delete entries.session;
    delete entries.others;
  });
}

/** The newer of a sign-in the storage holds and the disk's: the disk's only where the storage has none, or has the same sign-in renewed fewer times. */
function newer(here: string | null, disk: string | undefined): string | null {
  if (here === null || !disk) return here ?? disk ?? null;
  const [held, kept] = [sessionFromStored(here), sessionFromStored(disk)];
  return held && kept && sameSignIn(kept, held) && tokenGeneration(kept.token) > tokenGeneration(held.token) ? disk : here;
}

/** The accounts signed in beside, each renewed as the disk has it where it has it renewed more. */
function newerOthers(here: string | null, disk: string | undefined): string | null {
  if (here === null || !disk) return here ?? disk ?? null;
  try {
    const [held, kept] = [JSON.parse(here) as Session[], JSON.parse(disk) as Session[]];
    if (!Array.isArray(held) || !Array.isArray(kept)) return here;
    let renewed = false;
    const now = held.map((one) => {
      const newerOne = kept.find((other) => sameSignIn(other, one) && tokenGeneration(other.token) > tokenGeneration(one.token));
      renewed ||= Boolean(newerOne);
      return newerOne ?? one;
    });
    return renewed ? JSON.stringify(now) : here;
  } catch {
    return here;
  }
}

let unread: Promise<void> | null = null;

// Whether the disk keeps this tab's pages waiting, kept for the page after: when it last did, for a short while.
const KEEPS_WAITING = "leafen:v2:disk-keeps-waiting";
const KEPT_FOR_MS = 10_000;
function keepsWaiting(now?: boolean): boolean {
  try {
    if (now) sessionStorage.setItem(KEEPS_WAITING, `${Date.now()}`);
    else if (now === false) sessionStorage.removeItem(KEEPS_WAITING);
    return Math.abs(Date.now() - Number(sessionStorage.getItem(KEEPS_WAITING) ?? 0)) < KEPT_FOR_MS;
  } catch {
    return false;
  }
}

/**
 * What ends a sign-in — the server's refusal of its token, a sign-out asked for — hears the disk out first: it may have
 * that sign-in renewed, or one the storage lost. Null once the disk is read; a disk that never answers is given up on.
 */
export function signInsUnread(): Promise<void> | null {
  return unread && Promise.race([unread, after(diskWaitsFor())]);
}

/**
 * Takes from the disk what the page's storage lost of a server's sign-ins, and puts on the disk what only the storage
 * has: done once that is done, or a moment on, the page starting without it. What comes later is told to what follows
 * the storage (authSessionStore.ts followStoredSession), as another tab's change is — but not over a sign-in changed
 * here or in another tab meanwhile, nor over what the person is writing on the screen drawn signed out, which would go
 * with that screen: the disk keeps it for the next page.
 */
export function signInsFromDisk(sessionKey: string, othersKey: string): Promise<void> {
  const names = [sessionKey, othersKey], began = names.map(stored);
  let late = false, writing = false;
  const onStorage = (event: StorageEvent) => {
    if (event.key === null || names.includes(event.key)) changed.add(sessionKey);
  };
  const onInput = () => {
    writing = true;
  };
  window.addEventListener("storage", onStorage);
  window.addEventListener("input", onInput, true);
  const take = async () => {
    // Taken whenever it comes: the page has gone on without it, and what it has is taken then. What ended here isn't,
    // and goes from the disk with the write below.
    const read: OnDisk = (await readKeptAnswered<string>("leafen-sign-ins", sessionKey, true)) ?? {};
    const disk = notEnded(read);
    const here = names.map(stored);
    if (changed.has(sessionKey) || here.some((value, at) => value !== began[at])) return;
    const now = [newer(here[0], disk.session), newerOthers(here[1], disk.others)];
    if (late && here[0] === null && now[0] !== null && (writing || document.activeElement instanceof HTMLIFrameElement)) return;
    const taken = names.filter((_, at) => now[at] !== here[at]);
    try {
      for (const name of taken) localStorage.setItem(name, now[names.indexOf(name)]!);
    } catch {
      // A storage that takes nothing goes on as it is.
    }
    if (now[0] !== (read.session ?? null) || now[1] !== (read.others ?? null)) void write(sessionKey, othersKey);
    window.removeEventListener("storage", onStorage);
    if (late) for (const key of taken) window.dispatchEvent(new StorageEvent("storage", { key, newValue: stored(key), storageArea: localStorage }));
  };
  const waits = keepsWaiting() ? WAITED_ALREADY_MS : START_WAITS_MS;
  const reading = take().catch(() => undefined).finally(() => {
    unread = null;
    keepsWaiting(false);
    window.removeEventListener("storage", onStorage);
    window.removeEventListener("input", onInput, true);
  });
  unread = reading;
  return Promise.race([reading, after(waits).then(() => {
    late = true;
    if (unread) keepsWaiting(true);
  })]);
}
