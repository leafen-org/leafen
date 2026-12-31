import { request as apiRequest } from "@/apiTransport";
import type { SwitcherKeyList, SwitcherList } from "@/authWire.generated";
import type { Session } from "@/types";
import { isSignOutAddress } from "../../../shared-web/src/commonSignIn";
import { loadSession, otherSessions, switchToOtherSession } from "./authSessionStore";
import { leaveAccountOn, putBackAccountOn, signOutKeysOf, type LeftAccount } from "./browserServerAccounts";
import { givenKeyIds } from "./givenListKeys";
import { isPackagedClient } from "./packagedClient";
import { PAGES_PATH } from "./pagesEntrance";
import { keepPlaceThroughLeave, putBackKeptPlace } from "./reloadKeepingPlace";
import { listProfiles, LOCAL_PROFILE_ID, profileAddress, serverProfileId, validListKey } from "./profileRegistry";
import { serverIdentity, serverOrigin } from "./serverOrigin";
import { forgetStillSignedIn, noteStillSignedIn, tellStillSignedIn } from "./stillSignedIn";
import { keepForTrip, takeFromTrip } from "./tripRecord";

// Signing out of another server's account from a page a server serves.
// This page goes to that
// server's page with the list key that server gave it for that account;
// there the request is taken as real only when the key still reads that
// server's list and the asking server is one it knows, and the account the
// key reads — the one its list names, made the one used there first when
// another is — signs out as its menu's "로그아웃" ends it, and with it the
// list keys it gave this page, so no copy of them reads that server's list
// any more; the others signed in there stay. Then it comes back here. The
// account leaves this menu as the person goes, coming back only when that
// server refused: a way back that lands elsewhere or never comes leaves no
// signed-out account listed. What it needs back from the trip waits under
// the trip's state, which the way back carries (tripRecord.ts).
// "모든 계정에서 로그아웃" visits each in turn, passes over one it cannot
// reach, and signs out here last; it then names those it left signed in, not
// reached or kept there by the person (stillSignedIn.ts). The key still reads lists and nothing more
//: it rides in the address's fragment and goes to no server but in
// its own list's request.

const TRIP = "remote-sign-out";
const INCOMING = "leafen:v2:remote-sign-out-request";
const HERE = "leafen:v2:sign-out-here";
const REQUEST_PATH = "/sign-out-request";
const RETURN_PATH = "/sign-out-request/return";
const REACH_MS = 5_000;

/** Fired when this page should sign out, its other accounts done. */
export const SIGN_OUT_HERE_EVENT = "leafen:sign-out-here";

/**
 * An account on another server to sign out of: `user`, or the one its group
 * shows, which a log out of all names by `name` where it stays signed in. One `removed` (Settings' "제거") leaves this page's list even where
 * that server isn't reached, as the app forgets a server it can't sign out
 * on; another is passed over then and stays listed.
 */
export type SignOutTarget = { server: string; user?: string; name?: string; removed?: boolean };
type Outgoing = {
  state: string; current?: SignOutTarget; kept?: LeftAccount; place?: Record<string, unknown> | null;
  queue: SignOutTarget[]; here: boolean; returnPath: string;
};
type Incoming = { from: string; state: string; key: string };

function store(): Storage | null {
  try {
    return globalThis.sessionStorage ?? null;
  } catch {
    return null;
  }
}

function read<T>(name: string): T | null {
  try {
    return JSON.parse(store()?.getItem(name) ?? "null") as T | null;
  } catch {
    return null;
  }
}

function listUrl(server: string): URL {
  return new URL("/api/leafen/v1/switcher/list", server);
}

function randomState(): string {
  return Array.from(crypto.getRandomValues(new Uint8Array(18)), (byte) => byte.toString(16).padStart(2, "0")).join("");
}

/**
 * What this page is to sign out of as it comes up: the account it opens
 * ("one", another account on this server signing out through its own page,
 * lib/serverAccounts.ts — `from` the account it came from, which it goes back
 * to when the person keeps the account) or every account on this server, one
 * after another ("all").
 */
export type SignOutHere = "one" | "all";
export type SignOutHereAsked = { which: SignOutHere; from: string };

export function markSignOutHere(which: SignOutHere, from = ""): void {
  store()?.setItem(HERE, JSON.stringify({ which, from }));
}

/** Asks this page to sign out of every account here once it is up, or now if it is. */
export function signOutHere(): void {
  markSignOutHere("all");
  window.dispatchEvent(new Event(SIGN_OUT_HERE_EVENT));
}

/** What this page was asked to sign out of; asking once. */
export function takeSignOutHere(): SignOutHereAsked | null {
  const asked = read<Partial<SignOutHereAsked>>(HERE);
  store()?.removeItem(HERE);
  if (asked?.which !== "one" && asked?.which !== "all") return null;
  return { which: asked.which, from: typeof asked.from === "string" ? asked.from.slice(0, 64) : "" };
}

/**
 * Signs out of these other servers' accounts — a server's ID for the one its
 * group shows — then here too when `here`; settles when none is left to
 * visit (the page has gone otherwise).
 */
export function startRemoteSignOut(targets: Array<string | SignOutTarget>, here: boolean): Promise<void> {
  const queue = targets.map((target) => typeof target === "string" ? { server: target } : target);
  forgetStillSignedIn();
  return continueRemoteSignOut({ state: randomState(), queue, here, returnPath: `${window.location.pathname}${window.location.search}` });
}

/** How a server answers a list key, 0 where it isn't reached. */
async function listStatus(server: string, key: string): Promise<number> {
  try {
    return (await fetch(listUrl(profileAddress(server)), { headers: { authorization: `Bearer ${key}` },
      cache: "no-store", signal: AbortSignal.timeout(REACH_MS) })).status;
  } catch {
    return 0;
  }
}

/** Goes to the next server to sign out of, passing over one it cannot reach. */
async function continueRemoteSignOut(pending: Outgoing): Promise<void> {
  for (let next = pending.queue.shift(); next; next = pending.queue.shift()) {
    const keys = signOutKeysOf(next.server, next.user);
    // Without a key this page holds no sign-in there to end.
    if (!keys.length) {
      leaveAccountOn(next.server, next.user);
      continue;
    }
    let status = 0;
    let key = "";
    for (key of keys) {
      status = await listStatus(next.server, key);
      if (status !== 401) break;
    }
    // A key it no longer reads with leaves nothing to end from here.
    if (status === 401 || status === 403) {
      leaveAccountOn(next.server, next.user);
      continue;
    }
    if (status < 200 || status >= 300) {
      if (next.removed) leaveAccountOn(next.server, next.user);
      else if (next.name) noteStillSignedIn({ stays: [next.name] });
      continue;
    }
    const kept = leaveAccountOn(next.server, next.user);
    // What is open over this page comes back with it: the settings window
    // whose "제거" this is opens again; from the menu, only the page does.
    const place = keepPlaceThroughLeave();
    keepForTrip(TRIP, pending.state, { ...pending, current: next, kept, place } satisfies Outgoing);
    const url = new URL(REQUEST_PATH, profileAddress(next.server));
    url.searchParams.set("from", serverIdentity());
    url.searchParams.set("state", pending.state);
    url.hash = `key=${encodeURIComponent(key)}`;
    window.location.assign(url.toString());
    return;
  }
  if (pending.here) signOutHere();
  else tellStillSignedIn();
}

function outgoingOf(value: Partial<Outgoing> | null): Outgoing | null {
  if (!value || typeof value.state !== "string" || !Array.isArray(value.queue)) return null;
  return { ...value, state: value.state, queue: value.queue, here: value.here === true,
    returnPath: typeof value.returnPath === "string" && value.returnPath.startsWith("/") ? value.returnPath : "/" };
}

/**
 * At a page's start: another server's request to sign out here, kept to be
 * checked, or a server's answer to this page's request, which drops it from
 * the menu and goes on to the next.
 */
export function absorbRemoteSignOutAddress(): void {
  if (typeof window === "undefined" || isPackagedClient()) return;
  const { pathname, search, hash } = window.location;
  const query = new URLSearchParams(search);
  if (pathname === REQUEST_PATH) {
    const key = new URLSearchParams(hash.replace(/^#/u, "")).get("key") ?? "";
    const request: Incoming = { from: query.get("from") ?? "", state: (query.get("state") ?? "").slice(0, 64), key };
    if (request.from && request.state) store()?.setItem(INCOMING, JSON.stringify(request));
    // The pages answer it (useProductSignOut.ts): at their entrance, not the root's chooser.
    window.history.replaceState(null, "", PAGES_PATH);
    return;
  }
  if (pathname !== RETURN_PATH) return;
  const pending = outgoingOf(takeFromTrip<Partial<Outgoing>>(TRIP, query.get("state")));
  if (!pending) {
    window.history.replaceState(null, "", "/");
    return;
  }
  // Refused there, or kept by the person there, the account is still signed
  // in there: it comes back to the menu.
  if (pending.current && query.get("error") && pending.kept?.server === pending.current.server) {
    putBackAccountOn(pending.kept);
    if (pending.here && pending.current.name) noteStillSignedIn({ stays: [pending.current.name] });
  }
  putBackKeptPlace(pending.place);
  window.history.replaceState(null, "", pending.returnPath);
  void continueRemoteSignOut({ ...pending, current: undefined, kept: undefined, place: undefined });
}

/** Whether this page comes up to sign out: at the sign-out's own address, or for another server's request. */
export function signOutAhead(): boolean {
  return isSignOutAddress(window.location.pathname) || read<Incoming>(INCOMING) !== null;
}

/** Another server's request to sign out here, as checked: where to go back to, the asking server, and whether to sign out. */
export type RemoteSignOutRequest = { back: string; from: string; real: boolean };

let checked: Promise<RemoteSignOutRequest | null> | null = null;

/**
 * Checks another server's request to sign out here as the page starts, once:
 * it is real when its key reads this server's list, and the account that
 * list names is the one to sign out — made the one used here first, when
 * it is another signed in here. One not signed in here has nothing to end,
 * and the way back says so as done. A request from a server this page
 * doesn't know goes nowhere.
 */
export function checkRemoteSignOutRequest(): Promise<RemoteSignOutRequest | null> {
  checked ??= (async () => {
    const request = read<Incoming>(INCOMING);
    store()?.removeItem(INCOMING);
    if (!request) return null;
    const from = serverProfileId(request.from);
    if (!from || from === serverIdentity() || !listProfiles().some((profile) => profile.id === from)) return null;
    let list: SwitcherList | null = null;
    if (validListKey(request.key)) {
      try {
        const response = await fetch(listUrl(serverOrigin()), { headers: { authorization: `Bearer ${request.key}` }, cache: "no-store" });
        list = response.ok ? await response.json() as SwitcherList : null;
      } catch {
        list = null;
      }
    }
    const account = list?.account.id ?? "";
    const active = loadSession()?.user.id ?? "";
    const there = !account || account === active || otherSessions().some((session) => session.user.id === account);
    const real = Boolean(list) && there && (account === active || !account || await switchToOtherSession(account));
    const back = new URL(RETURN_PATH, profileAddress(from));
    back.searchParams.set("state", request.state);
    if (!list) back.searchParams.set("error", "refused");
    return { back: back.toString(), from, real };
  })().catch(() => null);
  return checked;
}

/**
 * The way back of a request the person answered by keeping the account: the
 * asking server puts it back in its menu, as one refused there.
 */
export function keptRemoteSignOutBack(request: RemoteSignOutRequest): string {
  const back = new URL(request.back);
  back.searchParams.set("error", "kept");
  return back.toString();
}

/** The checked request (checkRemoteSignOutRequest), taken once. */
export async function takeRemoteSignOutRequest(): Promise<RemoteSignOutRequest | null> {
  const request = await checkRemoteSignOutRequest();
  checked = Promise.resolve(null);
  return request;
}

/**
 * Takes back the list keys an account signing out here gave the other
 * servers' pages in this browser, however it signs out: a key they hold, or
 * handed on to another page, reads nothing more, and their menus drop the
 * account, the key saying it ended with a log out (a key withdrawn in
 * Settings › Server accounts offers to connect again). Its server ends them
 * with the sign-in too, however that ends; here they end first, with those
 * this browser gave before keys had a sign-in — by what it kept of them, or,
 * where it kept none, the one the page whose request this sign-out answers
 * (`requester`) can hold. The keys of the person's other computers stay.
 */
export async function endListKeysGivenHere(session: Session, requester = ""): Promise<void> {
  const given = givenKeyIds(session.user.id);
  const asking = serverProfileId(requester);
  if (!given.size && !asking && !listProfiles().some((profile) => profile.id !== serverIdentity() && profile.id !== LOCAL_PROFILE_ID)) return;
  const { keys } = await apiRequest<SwitcherKeyList>("/account/switcher-keys", {}, session);
  const mine = keys.filter((key) => key.here || given.has(key.id));
  const ending = mine.some((key) => serverProfileId(key.holder) === asking) ? mine
    : [...mine, ...keys.filter((key) => asking && !key.userAgent && serverProfileId(key.holder) === asking)];
  await Promise.all(ending.map((key) => (
    apiRequest(`/account/switcher-keys/${encodeURIComponent(key.id)}?reason=signed-out`, { method: "DELETE" }, session).catch(() => undefined)
  )));
}
