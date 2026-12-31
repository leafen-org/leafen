// The sign-ins this browser holds on a server, one store every app the server
// serves reads — the documents, the messenger, the drive: an app's page signs
// in nowhere else, and each takes the same sign-in, its renewals and its end.
import type { Session } from "./authWire.generated";
import { changeKeptSignIn, followKeptSignIn } from "./keptSignIns";
import { serverScopedName } from "./serverOrigin";
import { forgetServicesLeft } from "./keptByServices";
import { followPassingOver, passedOver } from "./passedOver";
import { publishSessionGenerationReset } from "./sessionGeneration";
import { OTHER_SESSIONS_KEY, SESSION_KEY } from "./sessionsOfProfiles";
import { sessionWriteDatabase, writeInTurn } from "./sessionWriteDatabase";
import { keptInstead, settleSignInsNotKept, standsIn, watchSignInsNotKept } from "./signInsNotKept";
import { sameSessionSignIn, sameSignIn, sessionFromStored, tokenGeneration } from "./signInTokens";
import { goesToArrivingSignIns } from "./signInsArriving";
import { endSignInsLeftOpen } from "./signInsEnding";
import { signInsFromDisk, signInsOffDisk, signInsToDisk, signInsUnread } from "./signInsOnDisk";
import { pageSignsInWith } from "./serverHere";

export { signInsUnread } from "./signInsOnDisk";
export { forgetSessionOf, OTHER_SESSIONS_KEY, SESSION_KEY, storedSessionOf } from "./sessionsOfProfiles";
export { sameSessionSignIn, sessionFromStored, tokenSessionId } from "./signInTokens";

// The active server's sign-in, and the other accounts signed in on that server
// beside it, the one used last at the end (the documents' lib/serverAccounts.ts).
const sessionKey = () => serverScopedName(SESSION_KEY);
const otherSessionsKey = () => serverScopedName(OTHER_SESSIONS_KEY);

// Where sign-ins are kept: the origin's storage, or a packaged client's window memory, which its shell signs in again
// on every start or which the app keeps in the platform's secret storage, so that no credential of it stays in the
// page's storage. There `kept` names the profile the window's sign-ins are kept for and what the window last read or
// wrote there.
let memory: Map<string, string> | null = null;
let kept: KeptFor | null = null;
/** `known`: undefined until what is kept there could be read. */
type KeptFor = { profile: string; known: string | undefined };

/** The other accounts a sign-in the app kept holds beside it. */
export function otherSessionsIn(kept: Session | null): Session[] {
  const others = (kept as { otherSessions?: unknown } | null)?.otherSessions;
  return Array.isArray(others) ? others.flatMap((other) => sessionFromStored(JSON.stringify(other)) ?? []) : [];
}

/** The sign-ins a value the app keeps holds: those beside the first, then the first. */
function keptIn(value: string | null | undefined) {
  const held = sessionFromStored(value ?? null);
  return held ? [...otherSessionsIn(held), { ...held, otherSessions: undefined }] : [];
}

/**
 * Keeps the active server's sign-in in this window's memory only, starting from one the app kept, and, given the
 * profile the app keeps it for (with what it read there, none where it couldn't), each change goes back there
 * (keptSignIns.ts) and the window takes the accounts its other windows sign in or out beside its own. It starts in the one used last.
 */
export function keepSessionsInMemory(options: { initial?: Session | null; profile?: string; kept?: string } = {}): void {
  if (memory) return;
  memory = new Map();
  if (options.initial) {
    const first = { ...options.initial, otherSessions: undefined };
    const others = otherSessionsIn(options.initial);
    memory.set(sessionKey(), JSON.stringify(first));
    if (others.length) memory.set(otherSessionsKey(), JSON.stringify(others));
  }
  kept = options.profile ? { profile: options.profile, known: options.kept } : null;
  if (kept) followKeptChanges(kept);
  try {
    localStorage.removeItem(sessionKey());
  } catch {
    // Nothing kept there to remove.
  }
  void signInsOffDisk(sessionKey());
}

/** Every sign-in held on the active server now, the one in use first. */
const held = () => [storedSession(), ...otherSessions()].flatMap((one) => one ?? []);

let fromDisk: Promise<void> | null = null;
/**
 * The sign-ins this page starts with, taken from the disk where its storage lost them (signInsOnDisk.ts): once a page,
 * before the first is read. A disk that keeps it waiting is waited for a moment; with `whole`, till it answers. Then
 * the sign-outs here whose end the server didn't hear go to it (signInsEnding.ts), and what one left here goes (leavingAccounts.ts), whoever the disk has signed in known.
 * Sign-ins still on their way from the server's earlier address come first: the page goes to where they come in, and is drawn once it is back (signInsArriving.ts).
 */
export function signInsRead(whole = false): Promise<void> {
  if (!memory && !fromDisk && goesToArrivingSignIns()) fromDisk = new Promise(() => undefined);
  fromDisk ??= (memory ? Promise.resolve() : signInsFromDisk(sessionKey(), otherSessionsKey())).finally(() => {
    void endSignInsLeftOpen(held);
    void Promise.resolve(signInsUnread()).then(() => signInsUnread() ?? forgetServicesLeft(held().map(({ user }) => user.id)));
  });
  return whole ? fromDisk.then(() => signInsUnread() ?? undefined) : fromDisk;
}

const storedValue = (): string | null => (memory ? memory.get(sessionKey()) ?? null : localStorage.getItem(sessionKey()));

function storeNamed(name: string, value: string | null): void {
  if (memory) {
    if (value === null) memory.delete(name);
    else memory.set(name, value);
  } else if (value === null) localStorage.removeItem(name);
  else localStorage.setItem(name, value);
}

const storeValue = (value: string | null): void => storeNamed(sessionKey(), value);

/** The other accounts signed in on the active server, the one used last at the end. */
export function otherSessions(): Session[] {
  try {
    const value = memory ? memory.get(otherSessionsKey()) : localStorage.getItem(otherSessionsKey());
    return value ? otherSessionsIn({ otherSessions: JSON.parse(value) } as unknown as Session) : [];
  } catch {
    return [];
  }
}

const storeOthers = (others: Session[]): void => storeNamed(otherSessionsKey(), others.length ? JSON.stringify(others) : null);

// What the app keeps of this window's sign-ins: the account used last, with the others in it, the one used before it at
// their end. That is this window's own (one used last stands in for an active one signed out), or the one given, where a
// change is no switch: a window whose sign-in is only renewed leaves whose the server is, for the next start, as it was.
// One standing in for its account's sign-in kept in `now` leaves that one there (signInsNotKept.ts).
function keptValue(usedLast?: string, now?: string): string | null {
  const active = storedSession();
  const all = [...otherSessions(), ...(active ? [active] : [])].map((one) => (standsIn(one) && keptIn(now).find(({ user }) => user.id === one.user.id)) || one);
  const first = all.find(({ user }) => user.id === usedLast) ?? all.at(-1);
  if (!first) return null;
  const beside = all.filter((one) => one !== first);
  return JSON.stringify(beside.length ? { ...first, otherSessions: beside } : first);
}

// What the app keeps changed elsewhere — in another of its tabs, or by an agent's sign-in: this window goes on in its
// own account, with every account kept there beside it. Read for the `first` time only now, the accounts this window was
// signed in to meanwhile stay beside those too: it says whether there are any, which aren't kept yet.
// Signed out of its account in another window and in again there, it goes on in the sign-in kept since, as a browser's tabs
// do: held on to, the ended one took the new one with it, here and on the server, as this window learned of its end.
function takeKept(now: string, first: boolean): boolean {
  const all = keptIn(now);
  const own = loadSession();
  const instead = own && !first ? keptInstead(own, all) : undefined;
  if (instead) {
    storeValue(JSON.stringify(instead));
    queueMicrotask(() => { for (const take of [...insteadWatchers]) take(); });
  }
  const active = instead ?? own;
  const meanwhile = first ? otherSessions().filter((other) => !all.some(({ user }) => user.id === other.user.id)) : [];
  storeOthers([...all, ...meanwhile].filter((other) => other.user.id !== active?.user.id));
  // Its own sign-in renewed in another window takes the newer token, as a browser's tabs do (followSessionRenewals):
  // the server stops taking the older one a short while after the newer one is used.
  const renewed = active && all.find((other) => sameSignIn(other, active) && tokenGeneration(other.token) > tokenGeneration(active.token));
  if (active && renewed) {
    storeValue(JSON.stringify({ ...active, token: renewed.token }));
    window.dispatchEvent(new CustomEvent<Session>(SESSION_RENEWED_EVENT, { detail: { ...active, token: renewed.token } }));
  }
  return meanwhile.length > 0 || (first && active !== null && !all.some(({ user }) => user.id === active.user.id));
}

const insteadWatchers = new Set<() => void>(), othersWatchers = new Set<() => void>();

/** Calls `change` when the accounts beside this window's change from another tab or window of the app; returns the way to stop. */
export function followOtherSessions(change: () => void): () => void {
  othersWatchers.add(change);
  return () => { othersWatchers.delete(change); };
}

const usedWatchers = new Set<(userId: string) => void>();

/** Calls `used` with the account another tab or window of the app switched to or added, where it isn't this window's own; returns the way to stop. */
export function followAccountUsed(used: (userId: string) => void): () => void {
  usedWatchers.add(used);
  return () => { usedWatchers.delete(used); };
}

// Another tab or window of the app changed what it keeps: this window takes the accounts kept beside its own, read in
// turn with its own changes, and the menu shows them when they are others than it showed.
function followKeptChanges(into: KeptFor): void {
  watchSignInsNotKept({ profile: into.profile, held, known: () => into.known, signInsIn: keptIn });
  followKeptSignIn(into.profile, () => {
    const before = otherSessions().map((other) => other.user.id).join(" ");
    let used = "";
    let read: string | undefined;
    void changeKeptSignIn(into.profile, (now) => {
      if (kept !== into || now === undefined || now === into.known) return undefined;
      const first = sessionFromStored(now)?.user.id ?? "";
      if (into.known !== undefined && first !== sessionFromStored(into.known)?.user.id) used = first;
      const more = takeKept(now, into.known === undefined);
      into.known = read = now;
      return more ? keptValue(undefined, now) : undefined;
    }).then((after) => {
      if (kept === into && after !== undefined) into.known = after;
      settleSignInsNotKept(read, after);
      if (used && used !== loadSession()?.user.id) for (const take of [...usedWatchers]) take(used);
      if (otherSessions().map((other) => other.user.id).join(" ") === before) return;
      for (const change of [...othersWatchers]) change();
    }, () => undefined);
  });
}

// In the app a change of the window's sign-ins starts from what the app keeps now and goes back there in one write,
// after the changes before it (keptSignIns.ts). One whose write fails, or that couldn't read what is there, stays in the
// window, and its next change writes it again; one that must be kept rejects instead.
async function writeKept(apply: () => boolean, mustKeep = false): Promise<boolean> {
  const into = kept;
  if (!into) return apply();
  let applied = false;
  let failed = false;
  let read: string | undefined;
  let after: string | undefined;
  try {
    after = await changeKeptSignIn(into.profile, (now) => {
      read = now;
      if (now !== undefined && now !== into.known) takeKept(now, into.known === undefined);
      const own = loadSession()?.user.id;
      try {
        applied = apply();
      } catch (error) {
        failed = true;
        throw error;
      }
      return applied ? keptValue(now && own === loadSession()?.user.id ? sessionFromStored(now)?.user.id : undefined, now) : undefined;
    });
    if (after !== undefined) into.known = after;
  } catch (error) {
    if (failed || mustKeep) throw error;
  } finally {
    settleSignInsNotKept(read, after);
  }
  return applied;
}

/** The sign-in kept for the active server, whether this page goes by it or not. */
function storedSession(): Session | null {
  try {
    return sessionFromStored(storedValue());
  } catch {
    return null;
  }
}

/** The sign-in this page goes by: the one kept for the active server, but an ended one it goes on without (passedOver.ts). */
export function loadSession(): Session | null {
  const session = storedSession();
  return session && passedOver(session) ? null : session;
}

// What the page reads with no sign-in is its server's for that one too (serverHere.ts).
pageSignsInWith(() => loadSession()?.token ?? "");

function saveSessionValue(signedIn: Session | null): void {
  const previous = storedSession();
  // An account signed out goes on in the one used before it, so the person stays signed in somewhere.
  const others = otherSessions();
  const session = signedIn ?? others.at(-1) ?? null;
  if (!signedIn && session) storeOthers(others.slice(0, -1));
  if (
    previous?.token !== session?.token
    || previous?.user.id !== session?.user.id
  ) publishSessionGenerationReset();
  storeValue(session ? JSON.stringify(session) : null);
}

async function withSessionWrite(write: () => boolean): Promise<boolean> {
  const scope = sessionKey();
  const applied = () => sessionKey() === scope && write();
  if (memory) return writeKept(applied);
  // Answered once on the disk, which localStorage may not be for a minute; told what was held before (signInsOnDisk.ts).
  const toDisk = (before: Session[]) => signInsToDisk(scope, otherSessionsKey(), before);
  const apply = async (before = held()) => applied() && (await toDisk(before), true);
  // Holders run without pausing, so the lock comes quickly; one that doesn't within the wait (a tab frozen holding
  // it) doesn't hold sign-in up: the write goes ahead (2026-10-17).
  if (window.navigator.locks) {
    const signal = typeof AbortSignal.timeout === "function" ? AbortSignal.timeout(3_000) : undefined;
    return window.navigator.locks.request(scope, signal ? { signal } : {}, () => apply())
      .catch((error: unknown) => {
        if (error instanceof DOMException && error.name === "TimeoutError") return apply();
        throw error;
      });
  }
  const database = await sessionWriteDatabase(), before = held();
  if (!database) return apply();
  return await writeInTurn(database, scope, applied) && (await toDisk(before), true);
}

export function saveSession(session: Session | null, isCurrent: () => boolean = () => true): Promise<boolean> {
  return withSessionWrite(() => {
    if (!isCurrent()) return false;
    saveSessionValue(session);
    return true;
  });
}

// A sign-in becomes the active one, with the accounts held here beside it; it
// answers the earlier sign-ins of the same account it takes the place of.
function takeAsActive(next: Session): Session[] {
  const current = loadSession();
  const held = [...otherSessions(), ...(current ? [current] : [])];
  storeOthers(held.filter((other) => other.user.id !== next.user.id));
  saveSessionValue(next);
  return held.filter((other) => other.user.id === next.user.id && !sameSessionSignIn(other, next));
}

/** Signs in as another account, keeping the one signed in now beside it. */
export function addSession(next: Session, isCurrent: () => boolean = () => true): Promise<boolean> {
  return withSessionWrite(() => {
    if (!isCurrent()) return false;
    takeAsActive(next);
    return true;
  });
}

/**
 * Keeps a sign-in as a server profile's active one in the app, with the
 * accounts kept there beside it (an agent's sign-in, the documents' lib/agentCodeSignIn.ts):
 * through this window's sign-ins when they are that profile's, so that
 * nothing the window writes after goes back over it. It answers the earlier
 * sign-ins of the same account it took the place of, and rejects when the
 * app couldn't keep it.
 */
export async function keepSignInFor(profile: string, next: Session): Promise<Session[]> {
  let replaced: Session[] = [];
  if (memory && kept?.profile === profile) {
    await writeKept(() => { replaced = takeAsActive(next); return true; }, true);
    return replaced;
  }
  await changeKeptSignIn(profile, (now) => {
    if (now === undefined) throw new Error("What the app keeps couldn't be read.");
    const all = keptIn(now);
    const others = all.filter((other) => other.user.id !== next.user.id);
    replaced = all.filter((other) => other.user.id === next.user.id && !sameSessionSignIn(other, next));
    return JSON.stringify(others.length ? { ...next, otherSessions: others } : next);
  });
  return replaced;
}

/** Writes this window's sign-ins to what the app keeps; it rejects when the app couldn't keep them. */
export async function keepSessionInApp(): Promise<void> {
  if (!memory || !kept) throw new Error("The app keeps no logins for this window.");
  await writeKept(() => true, true);
}

/**
 * Makes another account signed in on this server the active one, keeping this one beside it; `here`, in this window of
 * the app alone, whose page goes on in it at once (followStoredSession): the app still keeps the one it did as used last.
 */
export async function switchToOtherSession(userId: string, here = false): Promise<boolean> {
  const switches = () => {
    const others = otherSessions();
    const target = others.find((other) => other.user.id === userId);
    if (!target) return false;
    const current = loadSession();
    storeOthers([...others.filter((other) => other !== target), ...(current ? [current] : [])]);
    saveSessionValue(target);
    return true;
  };
  if (!here || !memory) return withSessionWrite(switches);
  const switched = switches();
  if (switched) for (const take of [...insteadWatchers]) take();
  return switched;
}

/**
 * Another tab of the app set the server up, signed in as `userId`, while
 * this one showed the setup screen with no sign-in of its own: this tab
 * takes that sign-in, kept beside its own by then, as its own and answers
 * it. Null where this tab has one, where it isn't kept, and in a browser,
 * whose tabs share the stored sign-in and follow it (followStoredSession).
 */
export async function takeSignInMadeElsewhere(userId: string): Promise<Session | null> {
  if (!memory || loadSession()) return null;
  return await switchToOtherSession(userId) && loadSession()?.user.id === userId ? loadSession() : null;
}

/** Forgets another account's sign-in here, but not one that account made since. */
export function dropOtherSession(session: Session): Promise<boolean> {
  return withSessionWrite(() => {
    storeOthers(otherSessions().filter((other) => !sameSessionSignIn(other, session)));
    return true;
  });
}

/** Whether the account of a sign-in that ended has another held here by now, what the app keeps read again. */
export async function signedInAgain(session: Session): Promise<boolean> {
  if (memory) await writeKept(() => false);
  return [loadSession(), ...otherSessions()].some((held) => held?.user.id === session.user.id && !sameSessionSignIn(held, session));
}

const SESSION_RENEWED_EVENT = "leafen:session-renewed";

/**
 * The sign-in held now for one read earlier — itself, renewed, or as one of
 * the other accounts here — or null once it has ended: work sent later than
 * it was asked for goes with what is held then, never a signed-out token.
 */
export function heldSignIn(session: Session): Session | null {
  return [loadSession(), ...otherSessions()].find((held) => sameSessionSignIn(held, session)) ?? null;
}

/** An older request or sign-out cannot erase a replacement sign-in. */
export function clearSessionIfCurrent(session: Session, exactToken = false): Promise<boolean> {
  return saveSession(null, () => {
    const current = loadSession();
    return sameSessionSignIn(current, session) && (!exactToken || current?.token === session.token);
  });
}

/** Account metadata and credential replies also belong to their admission. */
export function saveSessionIfCurrent(previous: Session, next: Session | null): Promise<boolean> {
  return saveSession(next, () => sameSessionSignIn(loadSession(), previous));
}

/**
 * Tabs on this server share one stored sign-in. A new login or sign-out
 * changes that authority; renewals keep their existing request generation.
 * Read the current value, since a queued event can describe an older write.
 * A page the browser kept whole and shows again, by Back, heard nothing while
 * it was away, so it reads it too: signed out from that screen since, it
 * doesn't show the account's things again.
 * The app's window keeps its own instead, but one another window signed in
 * again (takeKept), with the accounts beside it following the others'
 * (followOtherSessions).
 */
export function followStoredSession(
  heldSession: () => Session | null,
  onChange: (next: Session | null) => void,
): () => void {
  const takeCurrent = () => {
    const session = heldSession();
    const next = loadSession();
    if (!next && !session) return;
    if (sameSessionSignIn(next, session)) {
      if (next && session) {
        if (JSON.stringify(next.user) !== JSON.stringify(session.user)) onChange(next);
        else if (next.token !== session.token) void renewSessionToken(session, next.token);
      }
      return;
    }
    publishSessionGenerationReset();
    onChange(next);
  };
  const stop = followPassingOver(takeCurrent);
  if (memory) {
    insteadWatchers.add(takeCurrent);
    return () => { insteadWatchers.delete(takeCurrent); stop(); };
  }
  const onStorage = (event: StorageEvent) => {
    if (event.key === null || event.key === sessionKey()) takeCurrent();
  };
  const onShown = (event: PageTransitionEvent) => {
    if (event.persisted) takeCurrent();
  };
  window.addEventListener("storage", onStorage);
  window.addEventListener("pageshow", onShown);
  takeCurrent();
  return () => {
    stop();
    window.removeEventListener("storage", onStorage);
    window.removeEventListener("pageshow", onShown);
  };
}

/**
 * A renewed sign-in's token, as the server hands it on a request: the
 * session the request came with takes it at once, and so do the stored one
 * and the app's own when they are the same sign-in, without starting the app
 * over as a new sign-in would.
 */
export async function renewSessionToken(session: Session, token: string): Promise<void> {
  if (!token || token === session.token || !sameSignIn({ token, user: session.user }, session)) return;
  session.token = token;
  window.dispatchEvent(new CustomEvent<Session>(SESSION_RENEWED_EVENT, { detail: { ...session } }));
  try {
    await withSessionWrite(() => {
      const stored = loadSession();
      if (!stored || !sameSignIn(stored, session)) return false;
      storeValue(JSON.stringify({ ...stored, token }));
      return true;
    });
  } catch {
    // The stored token stays; it works until its own end.
  }
}

/** Keeps another account's renewed token, as a request with it handed it back. */
export function renewOtherSession(session: Session, token: string): Promise<boolean> {
  return withSessionWrite(() => {
    if (!sameSignIn({ token, user: session.user }, session)) return false;
    storeOthers(otherSessions().map((other) => sameSessionSignIn(other, session) ? { ...other, token } : other));
    return true;
  });
}

/** Keeps a session in step with the same sign-in renewed in this tab or another. */
export function followSessionRenewals(session: Session): () => void {
  const take = (next: Partial<Session> | null) => {
    if (next?.token && next.token !== session.token && sameSignIn(next, session)) session.token = next.token;
  };
  const onStorage = (event: StorageEvent) => {
    if (event.key !== sessionKey() || !event.newValue) return;
    try {
      take(JSON.parse(event.newValue) as Session);
    } catch {
      // Not a session.
    }
  };
  const onRenewed = (event: Event) => take((event as CustomEvent<Session>).detail);
  window.addEventListener("storage", onStorage);
  window.addEventListener(SESSION_RENEWED_EVENT, onRenewed);
  return () => {
    window.removeEventListener("storage", onStorage);
    window.removeEventListener(SESSION_RENEWED_EVENT, onRenewed);
  };
}
