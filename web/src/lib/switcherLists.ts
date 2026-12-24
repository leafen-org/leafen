import { request } from "@/apiTransport";
import type { SwitcherKeyIssued, SwitcherList } from "@/authWire.generated";
import type { Session } from "@/types";
import { followAddressChange } from "./addressChangeFollow";
import { carriedLanguage, carryLanguage } from "./firstRunLanguage";
import { sessionFromStored, storedSessionOf } from "./authSessionStore";
import { isPackagedClient } from "./packagedClient";
import { packagedCredentials } from "./packagedCredentials";
import {
  alignProfileOrder,
  applyProfileList,
  listProfiles,
  LOCAL_PROFILE_ID,
  markProfileList,
  profileOrder,
  reachedAt,
  serverProfileId,
  setProfileListKey,
  validListKey,
  type ServerProfile,
} from "./profileRegistry";
import { requestWorkspaceCreate, requestWorkspaceOpen } from "./startAsks";
import { refreshAccountsOn } from "./otherServerAccounts";
import {
  absorbAccountKeys, absorbListKey, accountKeysFor, dropShownKey, keepShownKey, keyRefused, leaveAccountOn, otherShownKeys, refreshHeldAccountsOn,
  signedInHere, type SignedInThere,
} from "./browserServerAccounts";
import { giveListKeys, giveListKeysTo, givenKeyOut, keepGivenKey, keyAsking } from "./givenListKeys";
import { accountKeysOf, type AccountKeyEntry } from "./heldAccountKeys";
import { aliasesToHand, keepHandedAliases } from "./knownServerAliases";
import { beginAddingAccount, noteHandedAccount, refreshOtherAccountLists } from "./serverAccounts";
import { serverIdentity } from "./serverOrigin";
import { keepForTrip, takeFromTrip } from "./tripRecord";
import { answerIsNotLeafen } from "./addressNotLeafen";
import { noteServerAnsweredAt, noteServerAwayAt } from "./serverAwayMemory";

// Other servers' workspace lists in the switcher. A page a server serves
// holds a list key
// for each other server: it reads the person's workspaces and apps there and
// nothing else. Keys come by a hop to the other server, which asks the person
// first, and move along when the person goes from one server's page to
// another's, in the address's fragment — never sent to a server — so every
// server's page lists the same; with them go a key of each account signed in
// on the server the person leaves (browserServerAccounts.ts). Every key
// goes, however many servers: one left behind leaves that server out of the
// next page's switcher. A page reads with the key given to itself where it has
// one, so what the person takes back ends that page's list alone
// (heldAccountKeys.ts). A packaged client asks with the sign-in it keeps for
// each server instead.

const HAND_OFF = "leafen-switch";
// The hop's way back, kept under its state (tripRecord.ts).
const CONNECT_TRIP = "switcher-connect";
const CONNECT_REQUEST = "leafen:v2:switcher-request";
const ASK_EVERY_MS = 30_000;
// A server that hasn't answered its list in this long is taken as not answering.
const LIST_WAIT_MS = 15_000;
// How long another server's request to see this list waits for its sign-in
// here: one left unanswered isn't asked at a sign-in much later (2026-11-06:
// a request left in a tab came up half an hour on, at a sign-in for nothing
// of the kind).
const CONNECT_REQUEST_MS = 15 * 60_000;

export type ListKeyEntry = { server: string; key: string };

/**
 * A server's page asking this one for its list (the hop's first half), with its accounts' keys, which are signed in
 * there and when it added each account; `then`, a link of this server the person gave to add it by (an invitation's, a
 * page's), opened here first.
 */
export type ConnectRequest = { from: string; state: string; keys: ListKeyEntry[]; accounts?: AccountKeyEntry[];
  here?: SignedInThere; order?: unknown; at?: number; then?: string };

// An account being added on another server reads its screens in the language the person reads now, carried in the
// address as the hop goes there (a tab's own carried language, lib/firstRunLanguage.ts, stays with its server).
const LANGUAGE_TAG = /^[A-Za-z]{2,3}(?:-[A-Za-z0-9]{2,8})*$/u;

/** A path of this server to go to, from another server's page: one starting with a single "/", else "". */
function ownPath(value: unknown): string {
  return typeof value === "string" && value.startsWith("/") && !value.startsWith("//") && !value.startsWith("/\\") ? value : "";
}

function encode(value: unknown): string {
  const bytes = new TextEncoder().encode(JSON.stringify(value));
  let binary = "";
  for (const byte of bytes) binary += String.fromCharCode(byte);
  return btoa(binary).replace(/\+/gu, "-").replace(/\//gu, "_").replace(/=+$/u, "");
}

function decode(raw: string): unknown {
  try {
    const binary = atob(raw.replace(/-/gu, "+").replace(/_/gu, "/"));
    return JSON.parse(new TextDecoder().decode(Uint8Array.from(binary, (char) => char.charCodeAt(0))));
  } catch {
    return null;
  }
}

function keysOf(value: unknown): ListKeyEntry[] {
  if (!Array.isArray(value)) return [];
  const seen = new Set<string>();
  const keys: ListKeyEntry[] = [];
  for (const item of value) {
    const server = serverProfileId(typeof item?.server === "string" ? item.server : "");
    if (!server || seen.has(server) || !validListKey(item?.key)) continue;
    seen.add(server);
    keys.push({ server, key: item.key });
  }
  return keys;
}

function session(): Storage | null {
  try {
    return globalThis.sessionStorage ?? null;
  } catch {
    return null;
  }
}

function randomState(): string {
  const bytes = crypto.getRandomValues(new Uint8Array(18));
  return Array.from(bytes, (byte) => byte.toString(16).padStart(2, "0")).join("");
}

/** The list keys this page knows, except the one for the server at `except`. */
function knownListKeys(except = ""): ListKeyEntry[] {
  return listProfiles()
    .filter((profile) => profile.listKey && profile.id !== except && reachedAt(profile) !== except && profile.id !== serverIdentity())
    .map((profile) => ({ server: profile.id, key: profile.listKey }));
}

/** Keeps keys the page of the server at `giver` handed over, but none for this server itself. */
function absorbKeys(keys: ListKeyEntry[], giver: string): void {
  const self = serverIdentity();
  for (const entry of keys) if (entry.server !== self) absorbListKey(entry.server, entry.key, giver);
  announce();
}

/**
 * A list key of this server for a page at `holder`, or "" when it gives none;
 * kept as given, so going there later hands it over again. Asked there first
 * (not `allowed` yet), the one this browser gave that page before goes again
 * while it reads: a new one would end it, and that page would list this
 * server no longer where the person then says no. The other accounts signed
 * in here give theirs beside it (givenListKeys.ts).
 */
function issueListKeys(signedIn: Session, holder: string, allowed: boolean): Promise<string> {
  return giveListKeysTo(holder, allowed, async () => (allowed ? "" : await givenKeyOut(signedIn, holder)) || issueListKey(signedIn, holder));
}

async function issueListKey(signedIn: Session, holder: string): Promise<string> {
  try {
    const issued = await request<SwitcherKeyIssued>("/account/switcher-keys", {
      method: "POST", body: keyAsking(signedIn.user.id, holder),
    }, signedIn);
    if (!validListKey(issued.key)) return "";
    keepGivenKey(signedIn, holder, issued);
    return issued.key;
  } catch {
    return "";
  }
}

/**
 * Adds another server: hands it this server's key and the others this page
 * knows, with its accounts' as a switch does (handOffUrl), and goes there, where the person signs in and allows this page to
 * see their list; that server sends its own key back to /connect/return. A
 * link of that server the person added it by — an invitation's, a page's —
 * goes along (`then`): that server opens it first, so its invitation is the
 * way in, and once allowed the person comes back to where it led there, not
 * here (2026-12-02: an invitation link given to "다른 서버의 계정 추가" lost
 * its invitation for the other server's sign-in, and the allowing came back
 * to this server's home). The language the person reads in goes too, and the
 * `account` they connect again, which that server asks in where it is signed
 * in there: a key taken back is given again only by its own account.
 */
export async function startServerConnect(signedIn: Session, target: string, then = "", account = ""): Promise<void> {
  const self = serverIdentity();
  const own = await issueListKeys(signedIn, target, false);
  const state = randomState();
  const link = ownPath(then);
  keepForTrip(CONNECT_TRIP, state, {
    target, returnPath: `${window.location.pathname}${window.location.search}`, ...(link ? { then: true } : {}),
  });
  const url = new URL("/connect", target);
  url.searchParams.set("from", self);
  url.searchParams.set("state", state);
  const language = carriedLanguage();
  const aliases = aliasesToHand(target);
  url.hash = `offer=${encode([...(own ? [{ server: self, key: own }] : []), ...knownListKeys(target)])}&accounts=${encode(accountKeysFor(target))}&here=${
    encode(signedInHere())}&order=${encode(profileOrder())}${
    link ? `&then=${encode(link)}` : ""}${LANGUAGE_TAG.test(language) ? `&lang=${encode(language)}` : ""}${
    aliases.length ? `&aliases=${encode(aliases)}` : ""}${account ? `&account=${encode(account)}` : ""}`;
  window.location.assign(url.toString());
}

/**
 * The address that goes to another server's page with the keys this page
 * knows, its accounts' keys and which are signed in here, whether it starts
 * a new workspace or signs in another account there, and the account there
 * it opens in (`account`, one signed in there; else the one used there).
 */
export function handOffUrl(target: string, path: string, workspaceId = "", create = false, addAccount = false, account = ""): string {
  const url = new URL(path || "/", target);
  // What the page's own address carries after "#" (a setup link's code) stays beside it.
  const kept = url.hash.replace(/^#/u, "");
  const language = carriedLanguage();
  const aliases = aliasesToHand(target);
  url.hash = `${kept ? `${kept}&` :
    ""}${HAND_OFF}=${encode({ workspace: workspaceId, keys: knownListKeys(target), order: profileOrder(),
      accounts: accountKeysFor(target), here: signedInHere(), ...(account ? { account } : {}),
      ...(create ? { create: true } : {}), ...(addAccount ? { addAccount: true } : {}),
      ...(LANGUAGE_TAG.test(language) ? { lang: language } : {}), ...(aliases.length ? { aliases } : {}) })}`;
  return url.toString();
}

/**
 * At a page's start: takes keys handed over in the address — a switch from
 * another server's page, another server's answer at /connect/return, or a
 * request at /connect — and leaves the address clean.
 */
export function absorbSwitcherAddress(): void {
  if (typeof window === "undefined" || isPackagedClient()) return;
  const { pathname, search, hash } = window.location;
  const fragment = new URLSearchParams(hash.replace(/^#/u, ""));
  const query = new URLSearchParams(search);
  if (pathname === "/connect" && query.get("from") && query.get("state")) {
    const from = serverProfileId(query.get("from") ?? "");
    const then = ownPath(decode(fragment.get("then") ?? ""));
    const request: ConnectRequest = { from, state: (query.get("state") ?? "").slice(0, 64), keys: keysOf(decode(fragment.get("offer") ?? "")),
      accounts: accountKeysOf(decode(fragment.get("accounts") ?? "")), here: decode(fragment.get("here") ?? "") as SignedInThere,
      order: decode(fragment.get("order") ?? ""), at: Date.now(), ...(then ? { then } : {}) };
    if (from && from !== serverIdentity()) session()?.setItem(CONNECT_REQUEST, JSON.stringify(request));
    const language = decode(fragment.get("lang") ?? "");
    if (typeof language === "string" && LANGUAGE_TAG.test(language)) carryLanguage(language);
    keepHandedAliases(decode(fragment.get("aliases") ?? ""));
    const account = decode(fragment.get("account") ?? "");
    if (typeof account === "string") noteHandedAccount(account);
    // The link the person added this server by opens here, the request waiting for their sign-in through it.
    window.history.replaceState(null, "", then || "/");
    return;
  }
  if (pathname === "/connect/return") {
    const pending = takeFromTrip<{ target?: string; returnPath?: string; then?: boolean }>(CONNECT_TRIP, query.get("state")) ?? {};
    const target = serverProfileId(typeof pending.target === "string" ? pending.target : "");
    if (target) {
      const answer = decode(fragment.get("answer") ?? "") as { key?: unknown; keys?: unknown; accounts?: unknown; here?: unknown } | null;
      if (answer && validListKey(answer.key)) setProfileListKey(target, answer.key);
      if (query.get("error") === "off") markProfileList(target, "off");
      absorbKeys(keysOf(answer?.keys), target);
      absorbAccountKeys(answer?.accounts, answer?.here, target);
      alignProfileOrder(answer && (answer as { order?: unknown }).order);
      // Added by a link of its own, the person goes back to where it led there.
      const landed = ownPath(decode(fragment.get("at") ?? ""));
      if (pending.then && landed) {
        window.location.assign(handOffUrl(target, landed));
        return;
      }
    }
    const back = typeof pending.returnPath === "string" && pending.returnPath.startsWith("/") && !pending.returnPath.startsWith("/connect")
      ? pending.returnPath : "/";
    window.history.replaceState(null, "", back);
    return;
  }
  if (fragment.has(HAND_OFF)) {
    const handed = decode(fragment.get(HAND_OFF) ?? "") as { workspace?: unknown; keys?: unknown; create?: unknown;
      addAccount?: unknown; lang?: unknown; accounts?: unknown; here?: unknown; account?: unknown; aliases?: unknown } | null;
    // The page they come from names its server beside its accounts there.
    const from = (handed?.here as Partial<SignedInThere> | undefined)?.server;
    const giver = serverProfileId(typeof from === "string" ? from : "");
    absorbKeys(keysOf(handed?.keys), giver);
    absorbAccountKeys(handed?.accounts, handed?.here, giver);
    if (typeof handed?.account === "string") noteHandedAccount(handed.account);
    if (typeof handed?.lang === "string" && LANGUAGE_TAG.test(handed.lang)) carryLanguage(handed.lang);
    // The servers the person came from are known here, for a server set up here not to be called as one of them.
    keepHandedAliases(handed?.aliases);
    if (typeof handed?.workspace === "string" && handed.workspace) requestWorkspaceOpen(handed.workspace, "here");
    if (handed?.create === true) requestWorkspaceCreate("here");
    if (handed?.addAccount === true) beginAddingAccount();
    alignProfileOrder((handed as { order?: unknown } | null)?.order);
    // What else the address carries after "#" — an invitation, a setup link's code — stays for the page.
    fragment.delete(HAND_OFF);
    const kept = fragment.toString();
    window.history.replaceState(null, "", `${pathname}${search}${kept ? `#${kept}` : ""}`);
  }
}

/** A request from another server's page to see this one's list, until answered or left too long. */
export function pendingConnectRequest(): ConnectRequest | null {
  try {
    const stored = JSON.parse(session()?.getItem(CONNECT_REQUEST) ?? "null") as ConnectRequest | null;
    if (!stored?.from || !stored.state) return null;
    if (typeof stored.at !== "number" || Date.now() - stored.at > CONNECT_REQUEST_MS) {
      session()?.removeItem(CONNECT_REQUEST);
      return null;
    }
    const then = ownPath(stored.then);
    return { from: stored.from, state: stored.state, keys: keysOf(stored.keys), accounts: accountKeysOf(stored.accounts),
      here: stored.here, order: stored.order, at: stored.at, ...(then ? { then } : {}) };
  } catch {
    return null;
  }
}

/**
 * Answers the request: allowed, this server's key goes back with the keys
 * this page knows and one of each account signed in here, so the page they
 * come back to lists every account at once, not only after a switch from here.
 */
export async function answerConnectRequest(signedIn: Session, connect: ConnectRequest, allow: boolean): Promise<void> {
  session()?.removeItem(CONNECT_REQUEST);
  const url = new URL("/connect/return", connect.from);
  url.searchParams.set("state", connect.state);
  // Asked with a link of this server, the person comes back here, to where it led (startServerConnect).
  const at = connect.then ? `&at=${encode(`${window.location.pathname}${window.location.search}`)}` : "";
  if (!allow) {
    url.searchParams.set("error", "denied");
    if (at) url.hash = at.slice(1);
  } else {
    const key = await issueListKeys(signedIn, connect.from, true);
    absorbKeys(connect.keys, connect.from);
    absorbAccountKeys(connect.accounts, connect.here, connect.from);
    alignProfileOrder(connect.order);
    if (key) url.hash = `answer=${encode({ key, keys: knownListKeys(connect.from), accounts: accountKeysFor(connect.from),
      here: signedInHere(), order: profileOrder() })}${at}`;
    else {
      url.searchParams.set("error", "off");
      if (at) url.hash = at.slice(1);
    }
  }
  window.location.assign(url.toString());
}

const listeners = new Set<() => void>();
let lastAsked = 0;

function announce(): void {
  for (const listener of listeners) listener();
}

export function subscribeServerLists(listener: () => void): () => void {
  listeners.add(listener);
  return () => { listeners.delete(listener); };
}

/** The sign-in the app keeps for a server, with the other accounts signed in there beside it (authSessionStore.ts). */
export async function signInKeptFor(profileId: string): Promise<Session | null> {
  const credentials = await packagedCredentials();
  const kept = credentials ? await credentials.load(profileId).catch(() => "") : "";
  return sessionFromStored(kept) ?? storedSessionOf(profileId);
}

/**
 * Reads a server's list where it is reached. A server whose address changed
 * answers the old one with a redirect, which a request carrying a key can't
 * follow across origins (its preflight is refused): the profile then follows
 * the server to its new address, as the app's active one does, and the list
 * is read there (2026-11-15).
 */
async function readSwitcherList(profile: ServerProfile, bearer: string): Promise<Response> {
  const read = (at: string) => fetch(new URL("/api/leafen/v1/switcher/list", at), {
    headers: { authorization: `Bearer ${bearer}` }, cache: "no-store", signal: AbortSignal.timeout(LIST_WAIT_MS),
  });
  const at = reachedAt(profile);
  try {
    return await read(at);
  } catch (failure) {
    const moved = await followAddressChange(profile.id, at);
    if (moved === at) throw failure;
    return read(moved);
  }
}

/**
 * Whether a list's answer says its server isn't there to answer: a proxy in
 * front of it saying it is away, or something other than Leafen answering at
 * its address (a tunnel's own page) — as the app's own requests take them
 * (apiTransport.ts).
 */
function answerSaysAway(response: Response, body: string): boolean {
  if (response.status === 502 || response.status === 503 || response.status === 504) {
    return !/json/iu.test(response.headers.get("content-type") ?? "");
  }
  return answerIsNotLeafen(response.status, body);
}

/**
 * Asks each other server for the person's list, at most every 30 seconds
 * unless forced; what each answers updates its group in the menu, and a
 * server that fails keeps what it showed. A server that doesn't answer, or
 * isn't there to, is noted so (serverAwayMemory.ts): its group and its row in
 * the server accounts say so, and opening it says so at once.
 */
export async function refreshServerLists(force = false): Promise<void> {
  const packaged = isPackagedClient();
  // A browser gives the other servers' pages a key of each account signed in
  // here they hold none of, at once for an account just added (givenListKeys.ts).
  if (!packaged) void giveListKeys();
  const now = Date.now();
  if (!force && now - lastAsked < ASK_EVERY_MS) return;
  lastAsked = now;
  // The app asks with the sign-in it keeps for each server in the keychain, a
  // browser with the list key each server gave it.
  const self = serverIdentity();
  await Promise.all(listProfiles().filter((profile) => profile.id !== self && profile.id !== LOCAL_PROFILE_ID).map(async (profile) => {
    const held = packaged ? await signInKeptFor(profile.id) : null;
    const bearer = packaged ? held?.token ?? "" : profile.listKey;
    if (!bearer) {
      // The key of the account its group shows ended there; the other accounts' there still read.
      if (!packaged && profile.listState === "unknown") await refreshHeldAccountsOn(profile, null);
      return;
    }
    let response: Response;
    let key = bearer;
    try {
      response = await readSwitcherList(profile, key);
      // Refused, a browser's key gives way to the next one held for that account; what the last is told stands.
      for (const next of packaged ? [] : otherShownKeys(profile)) {
        if (response.status !== 401) break;
        key = next;
        response = await readSwitcherList(profile, key);
      }
    } catch {
      // No answer, or none in time.
      noteServerAwayAt(profile.id);
      markProfileList(profile.id, "failed");
      return;
    }
    try {
      const body = response.ok ? "" : await response.text().catch(() => "");
      if (!response.ok && answerSaysAway(response, body)) {
        noteServerAwayAt(profile.id);
        markProfileList(profile.id, "failed");
        return;
      }
      noteServerAnsweredAt(profile.id);
      if (response.ok) {
        const list = await response.json() as SwitcherList;
        if (!packaged) keepShownKey(profile, list, key);
        applyProfileList(profile.id, {
          server: { name: list.serverName ?? "", alias: list.serverAlias ?? "" },
          account: list.account,
          workspaces: list.workspaces.map(({ id, name, icon, guest, unread }) => ({
            id, name, ...(icon ? { icon } : {}), ...(guest ? { guest: true } : {}), ...(unread ? { unread: true } : {}),
          })),
          apps: list.apps.map(({ slug, name }) => ({ slug, name })),
        });
        // Every account signed in there is read beside it: the app's with the sign-ins it keeps, a browser's with their keys.
        if (packaged) await refreshAccountsOn(profile, held, list);
        else await refreshHeldAccountsOn(profile, list);
      } else if (!packaged && keyRefused(response.status, body) === "gone") {
        // The account logged out of that server's page, which took its keys back, or is closed: it leaves this menu as
        // a log out from here takes it, the group going on with another account known there or leaving with it.
        // A key the person withdrew there offers to connect again.
        leaveAccountOn(profile.id);
      } else {
        const ended = response.status === 401 && !packaged;
        markProfileList(profile.id, ended ? "unknown" : response.status === 403 ? "off" : "failed");
        if (ended) {
          dropShownKey(profile);
          await refreshHeldAccountsOn(profile, null);
        }
      }
    } catch {
      markProfileList(profile.id, "failed");
    }
  }));
  await refreshOtherAccountLists();
  announce();
}
