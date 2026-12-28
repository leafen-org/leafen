// A page of the app — its window's own, a tab of its documents — holds its sign-ins in its memory and keeps them in the
// app's secret storage (authSessionStore.ts). One it holds that isn't kept there has only the page to end it: signed in
// while what is kept couldn't be read (the keychain locked, its prompt refused, the start screen signing its owner back
// in then), or one whose write failed. A device's sign-in lasts on its server for good, so such a one ends there as the
// page lets it go or goes itself, and so does a kept one the page's own change takes out of what is kept. One of an
// account kept there with another sign-in stands in for that one, which stays kept for the next start (standsIn). One that
// was kept, and has another of its account in its place there, was let go in another window: the page goes on in that one (keptInstead).
// While a page holds ones not kept it notes their ids — never a token — beside the page: one gone without going (the
// app ended with the computer, its process stopped) has them ended by a later page holding a sign-in of their account.

import type { Session } from "./authWire.generated";
import { randomUUID } from "./browserCrypto";
import { changeKeptSignIn, holdPageGoingFor } from "./keptSignIns";
import { serverPath, serverScopedName } from "./serverOrigin";
import { tokenSessionId } from "./signInTokens";

type Noted = { user: string; id: string };
type Watched = {
  profile: string;
  /** The page's sign-ins now. */
  held(): Session[];
  /** What is kept for the profile as the page last read or wrote it; undefined while it couldn't be read. */
  known(): string | undefined;
  /** The sign-ins a value kept holds. */
  signInsIn(value: string | undefined): Session[];
};

// Each page notes under a name of its own, so pages going at once never write over each other's notes.
const NOTED = "leafen:v2:sign-ins-not-kept:";
const NOTED_MOST = 64;
const LIVES = "leafen:page-holds-sign-ins:";
const PAGE = randomUUID();

let watched: Watched | null = null;
// The page's lock, held while it lives: what it notes then is never taken for a gone page's.
let locks: LockManager | undefined;
let living = false;
let holding = new Map<string, Session>();
const standing = new Set<string>();
// Those the page has seen kept.
const seenKept = new Set<string>();
// Let go of and not ended yet: tried again at the next look.
const ending = new Map<string, Session>();
const asked = new Set<string>();

const idOf = (one: Session) => one.sessionId || tokenSessionId(one.token);
const idsIn = (value: string | undefined) => (watched && value !== undefined ? new Set(watched.signInsIn(value).map(idOf)) : undefined);

function notedBy(): Map<string, Noted[]> {
  const scope = serverScopedName("");
  const all = new Map<string, Noted[]>();
  try {
    for (let at = 0; at < localStorage.length; at += 1) {
      const key = localStorage.key(at) ?? "";
      const page = key.startsWith(NOTED) && key.endsWith(scope) ? key.slice(NOTED.length, key.length - scope.length) : "";
      const value: unknown = page && !page.includes("@") ? JSON.parse(localStorage.getItem(key) ?? "[]") : null;
      if (Array.isArray(value)) all.set(page, value.filter((one): one is Noted => typeof one?.user === "string" && typeof one?.id === "string"));
    }
  } catch {
    // Read as far as it could be.
  }
  return all;
}

function note(page: string, list: Noted[]): void {
  try {
    const key = serverScopedName(NOTED + page);
    const value = JSON.stringify(list.slice(-NOTED_MOST));
    if (localStorage.getItem(key) === (list.length ? value : null)) return;
    if (list.length) localStorage.setItem(key, value);
    else localStorage.removeItem(key);
  } catch {
    // Noted nowhere: what the page lets go of still ends as it does.
  }
}

const unnote = (page: string, id: string) => note(page, (notedBy().get(page) ?? []).filter((one) => one.id !== id));

/** Ends a sign-in on its server, with its own token or another of its account's; answers whether it is over. */
async function end(id: string, token: string, own: boolean): Promise<boolean> {
  try {
    const { ok, status } = await fetch(serverPath(`/api/leafen/v1/account/sessions/${encodeURIComponent(id)}`), {
      method: "DELETE", headers: { authorization: `Bearer ${token}` }, keepalive: true,
    });
    return ok || status === 404 || (own && status === 401);
  } catch {
    return false;
  }
}

function endLetGo(): Promise<unknown> {
  return Promise.all([...ending].filter(([id]) => !asked.has(id)).map(async ([id, one]) => {
    asked.add(id);
    if (await end(id, one.token, true)) {
      ending.delete(id);
      unnote(PAGE, id);
    }
    asked.delete(id);
  }));
}

// What pages gone without going noted: each ends with a sign-in of its account this page holds, unless it is kept.
async function endGonePagesNoted(): Promise<void> {
  if (!watched || !locks?.query) return;
  const live = new Set((await locks.query()).held?.flatMap(({ name }) => name?.startsWith(LIVES) ? [name.slice(LIVES.length)] : []));
  const held = watched.held();
  const kept = idsIn(watched.known());
  for (const [page, list] of notedBy()) {
    if (page === PAGE || live.has(page)) continue;
    for (const one of list) {
      if (held.some((mine) => idOf(mine) === one.id)) continue;
      const same = held.find(({ user }) => user.id === one.user);
      if (kept?.has(one.id) || (same && await end(one.id, same.token, false))) unnote(page, one.id);
    }
  }
}

/**
 * Looks at the page's sign-ins after a change of them, or of what is kept (`before` it, `after`): one the page let go
 * of that isn't kept ends, as does a kept one its own change took out of what is kept, and those not kept are noted.
 */
export function settleSignInsNotKept(before?: string, after?: string): void {
  if (!watched) return;
  const held = watched.held();
  const kept = idsIn(watched.known());
  const now = new Map(held.map((one) => [idOf(one), one]));
  const left = after === undefined || before === undefined || after === before ? [] : watched.signInsIn(before);
  const stays = idsIn(after);
  for (const id of kept ?? []) seenKept.add(id);
  for (const one of [...holding.values(), ...left]) {
    if (!now.has(idOf(one)) && !kept?.has(idOf(one)) && !stays?.has(idOf(one))) ending.set(idOf(one), one);
  }
  for (const id of now.keys()) if (!holding.has(id) && !kept) standing.add(id);
  for (const id of standing) if (!now.has(id) || kept?.has(id)) standing.delete(id);
  holding = now;
  if (living) {
    const mine = [...held.filter((one) => !kept?.has(idOf(one))), ...ending.values()];
    note(PAGE, mine.map((one) => ({ user: one.user.id, id: idOf(one) })));
    void endGonePagesNoted();
  }
  void endLetGo();
}

/** The sign-in of its account kept (`now`) in the place of one the page holds, which was kept before. */
export function keptInstead(one: Session, now: Session[]): Session | undefined {
  return seenKept.has(idOf(one)) ? now.find((other) => other.user.id === one.user.id && idOf(other) !== idOf(one)) : undefined;
}

/** Whether a sign-in the page holds stands in for its account's kept one, which is kept in its place. */
export function standsIn(one: Session): boolean {
  return standing.has(idOf(one));
}

/**
 * Follows the page's sign-ins (settleSignInsNotKept), from now on: as the page goes, those not kept then end, once the
 * changes asked before have been kept. Once a page.
 */
export function watchSignInsNotKept(watch: Watched): void {
  if (watched || typeof window === "undefined") return;
  watched = watch;
  settleSignInsNotKept();
  locks = typeof navigator === "undefined" ? undefined : navigator.locks;
  void locks?.request(LIVES + PAGE, () => {
    living = true;
    settleSignInsNotKept();
    return new Promise<void>(() => undefined);
  });
  let gone = false;
  window.addEventListener("pagehide", (event) => {
    if (gone || event.persisted) return;
    gone = true;
    // What couldn't be read now is as the page last knew it: not read since the page began, all it holds stands in.
    holdPageGoingFor(changeKeptSignIn(watch.profile, () => undefined).then((now) => now ?? watch.known(), () => watch.known()).then((now) => {
      const kept = idsIn(now);
      for (const one of watch.held()) if (!kept?.has(idOf(one))) ending.set(idOf(one), one);
      return endLetGo();
    }));
  });
}
