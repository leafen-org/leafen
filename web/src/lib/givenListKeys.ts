import type { SwitcherKeyIssued, SwitcherKeyIssueInput, SwitcherKeyList } from "@/authWire.generated";
import type { Session } from "@/types";
import { namedSending } from "../../../shared-web/src/signedInRequests";
import { loadSession, otherSessions, renewOtherSession, renewSessionToken, sameSessionSignIn } from "./authSessionStore";
import { isPackagedClient } from "./packagedClient";
import { listProfiles, LOCAL_PROFILE_ID, serverProfileId, validListKey } from "./profileRegistry";
import { serverIdentity, serverOrigin } from "./serverOrigin";

// The list keys this server gave other servers' pages for the accounts
// signed in on this page, a page a server serves: one for each of its
// accounts and each other server it knows, kept here so that going to that
// server's page hands over every account's (switcherLists.ts), and that
// server's switcher lists each account signed in here. A key is this
// browser's sign-in's, on its server too: the person's other computers have
// their own for the same two servers, and giving or taking back one here
// leaves theirs. One is given only where this browser has none out for that
// account and that server's pages, as giving it again ends the one they
// hold, and every copy of it. One taken back while its account stays signed
// in here — in Settings > Server accounts — is not given again; the person
// allows it again by adding this server there anew, in that account. As the
// two servers are connected, every account's goes at once (giveListKeysTo),
// so the page the person comes back to lists them all. The app asks each
// server with the sign-ins it keeps instead. Every key given is kept,
// however many accounts and servers: one let go would be given again, the
// one those pages hold ending with it.

const GIVEN_KEY = "leafen:v2:given-list-keys";
// What was last asked for and when, so a page loaded again soon after asks nothing.
const ASKED_KEY = "leafen:v2:given-list-keys-asked";
// Asked again at most this often unless the accounts or the servers changed.
const ASK_EVERY_MS = 5 * 60_000;
const ASK_WAIT_MS = 15_000;

// A key is kept here the moment its answer comes, and the asking is marked
// before it goes: a page that leaves meanwhile — to another server, closed or
// loaded again — keeps what was given before it, and the next page gives
// again the one whose answer it missed, which no page holds.

/**
 * A key given, or one taken back since (`withheld`, its key gone), which isn't
 * given again; or one asked for at `asked` whose answer was not kept yet.
 * `login` is the sign-in it belongs to, "" for one kept before keys had one.
 */
type Given = { user: string; holder: string; key: string; id: string; login: string; withheld?: true; asked?: number };

function store(): Storage | null {
  try {
    return globalThis.localStorage ?? null;
  } catch {
    return null;
  }
}

function stored(): Given[] {
  try {
    const parsed = JSON.parse(store()?.getItem(GIVEN_KEY) ?? "[]") as unknown;
    if (!Array.isArray(parsed)) return [];
    return parsed.flatMap((item: Partial<Given> | null): Given[] => {
      if (typeof item?.user !== "string" || !item.user || typeof item.id !== "string") return [];
      if (serverProfileId(typeof item.holder === "string" ? item.holder : "") !== item.holder) return [];
      const given = { user: item.user, holder: item.holder, key: "", id: item.id, login: typeof item.login === "string" ? item.login : "" };
      if (item.withheld === true) return [{ ...given, withheld: true }];
      if (typeof item.asked === "number") return [{ ...given, asked: item.asked }];
      return validListKey(item.key) ? [{ ...given, key: item.key }] : [];
    });
  } catch {
    return [];
  }
}

function save(given: Given[]): void {
  try {
    store()?.setItem(GIVEN_KEY, JSON.stringify(given));
  } catch {
    // Given again where none is kept: none is out then, or the one out stays.
  }
}

/** Keeps a key this server gave the pages at `holder` for an account signed in here, in place of one given them before. */
export function keepGivenKey(session: Session, holder: string, issued: SwitcherKeyIssued): void {
  const server = serverProfileId(holder);
  const user = session.user.id;
  if (!server || !user || !validListKey(issued.key)) return;
  save([...stored().filter((given) => given.user !== user || given.holder !== server),
    { user, holder: server, key: issued.key, id: issued.entry.id, login: session.sessionId ?? "" }]);
}

/** What asks for a key for the pages at `holder`, naming the one this browser gave them before, which it takes the place of. */
export function keyAsking(user: string, holder: string): string {
  const server = serverProfileId(holder);
  const before = stored().find((given) => given.user === user && given.holder === server && given.key);
  return JSON.stringify({ holder, ...(before ? { replaces: before.id } : {}) } satisfies SwitcherKeyIssueInput);
}

/** The IDs of the keys this browser gave for an account signed in here. */
export function givenKeyIds(user: string): Set<string> {
  return new Set(stored().filter((given) => given.user === user && given.key).map((given) => given.id));
}

// Marks a key asked for before the asking goes, so a page that leaves before its answer leaves a mark (above).
function markAsked(user: string, holder: string): void {
  save([...stored().filter((given) => given.user !== user || given.holder !== holder || !given.asked),
    { user, holder, key: "", id: `asked:${user}:${holder}`, login: "", asked: Date.now() }]);
}

/** Forgets the keys given for an account as it signs out here: signed in again, it is given anew. */
export function forgetGivenKeysOf(user: string): void {
  const given = stored();
  if (given.some((entry) => entry.user === user)) save(given.filter((entry) => entry.user !== user));
  try {
    store()?.removeItem(ASKED_KEY);
  } catch {
    // Asked again when the accounts here change.
  }
}

/** The keys this server gave the pages at `holder` for the accounts signed in here now. */
export function givenKeysFor(holder: string): Array<{ user: string; key: string }> {
  const server = serverProfileId(holder);
  const here = new Set(signedIn().map((session) => session.user.id));
  return stored().filter((given) => given.holder === server && given.key && here.has(given.user)).map(({ user, key }) => ({ user, key }));
}

function signedIn(): Session[] {
  const active = loadSession();
  return [...(active ? [active] : []), ...otherSessions()];
}

// A request of this server as one of the accounts here, its renewed token kept as the menu's own reads keep it.
async function askAs(session: Session, path: string, init: RequestInit = {}): Promise<Response> {
  const response = await fetch(new URL(`/api/leafen/v1${path}`, serverOrigin()), namedSending({
    ...init, cache: "no-store", signal: AbortSignal.timeout(ASK_WAIT_MS),
    headers: { ...(init.body ? { "content-type": "application/json" } : {}), authorization: `Bearer ${session.token}` },
  }));
  const renewed = response.headers.get("x-leafen-session-token");
  if (renewed) {
    if (sameSessionSignIn(loadSession(), session)) await renewSessionToken(session, renewed);
    else await renewOtherSession(session, renewed);
  }
  return response;
}

async function keysOut(session: Session): Promise<SwitcherKeyList | null> {
  try {
    const response = await askAs(session, "/account/switcher-keys");
    return response.ok ? await response.json() as SwitcherKeyList : null;
  } catch {
    return null;
  }
}

// The key given; "refused" where the server answered without one; null where no answer came.
async function give(session: Session, holder: string): Promise<SwitcherKeyIssued | "refused" | null> {
  try {
    const response = await askAs(session, "/account/switcher-keys", { method: "POST", body: keyAsking(session.user.id, holder) });
    if (!response.ok) return "refused";
    const issued = await response.json() as SwitcherKeyIssued | null;
    return issued && validListKey(issued.key) ? issued : "refused";
  } catch {
    return null;
  }
}

/** Whether this server gives other servers' pages lists at all, as far as it answers: its administrator can turn them off. */
export async function listsSharedHere(): Promise<boolean> {
  const active = loadSession();
  return !active || (await keysOut(active))?.enabled !== false;
}

type Listed = SwitcherKeyList["keys"];

/** The key this sign-in gave the pages at `holder`, among those out. */
function outHere(keys: Listed, holder: string): Listed[number] | undefined {
  return keys.find((key) => key.here && serverProfileId(key.holder) === holder);
}

/**
 * How a key kept here stands among those its account has out: "here", with
 * the sign-in here; "ours", out with none or an earlier sign-in of this
 * browser; "withheld", taken back by the person as the sign-in that gave it
 * goes on; or "gone" with the sign-in that gave it, ended from elsewhere —
 * or, kept before keys had a sign-in, given anew in its place by another
 * browser then.
 */
function standing(entry: Given, keys: Listed, session: Session): "here" | "ours" | "withheld" | "gone" {
  const out = keys.find((key) => key.id === entry.id);
  if (out) return out.here ? "here" : "ours";
  const taken = entry.login ? entry.login === session.sessionId : !keys.some((key) => serverProfileId(key.holder) === entry.holder);
  return taken ? "withheld" : "gone";
}

// Puts an account's sign-in here on a key this browser gave before it. Whether the server took it.
async function putLoginOn(session: Session, entry: Given): Promise<boolean> {
  try {
    if (!(await askAs(session, `/account/switcher-keys/${encodeURIComponent(entry.id)}`, { method: "PUT" })).ok) return false;
  } catch {
    return false;
  }
  save(stored().map((given) => given.id === entry.id ? { ...given, login: session.sessionId ?? "" } : given));
  return true;
}

/** The key this browser gave the pages at `holder` for an account signed in here, where it still reads; else "". */
export async function givenKeyOut(session: Session, holder: string): Promise<string> {
  const server = serverProfileId(holder);
  const kept = stored().find((given) => given.user === session.user.id && given.holder === server && given.key);
  if (!kept) return "";
  const out = await keysOut(session);
  return out?.enabled && out.keys.some((key) => key.id === kept.id) ? kept.key : "";
}

/**
 * Hands the keys this browser gave for an account on to its new sign-in here,
 * before the one it takes the place of ends, its keys with it.
 */
export async function handGivenKeysOn(session: Session): Promise<void> {
  await Promise.all(stored().filter((given) => given.user === session.user.id && given.key && given.login !== session.sessionId)
    .map((given) => putLoginOn(session, given)));
}

// Gives an account's key for the pages at `holder`, kept as it comes, so a page that leaves before the round ends
// keeps it; with no answer, the mark asks again. Answers whether the server refused.
async function giveAndKeep(session: Session, holder: string): Promise<boolean> {
  markAsked(session.user.id, holder);
  const issued = await give(session, holder);
  if (issued && issued !== "refused") keepGivenKey(session, holder, issued);
  return issued === "refused";
}

/**
 * The accounts signed in here whose lists the pages at `holder` get as the
 * person connects the two servers: the one used now first, and each other
 * whose key for them the person hasn't taken back.
 */
export function accountsToGive(holder: string): Session[] {
  const server = serverProfileId(holder);
  const withheld = new Set(stored().filter((given) => given.holder === server && given.withheld).map((given) => given.user));
  const active = loadSession();
  return signedIn().filter((session) => session.user.id === active?.user.id || !withheld.has(session.user.id));
}

/**
 * As the person connects this server and the one at `holder`: `own` gives
 * the key of the account they use, and beside it each other account signed
 * in here gives its own where this browser gave the pages there none — or,
 * `allowed` by the person just now, where it doesn't know the one it gave. A
 * key the person took back is not given again. Answers what `own` did.
 */
export async function giveListKeysTo(holder: string, allowed: boolean, own: () => Promise<string>): Promise<string> {
  const server = serverProfileId(holder);
  const active = loadSession()?.user.id;
  let given = "";
  const others = accountsToGive(holder).filter((session) => session.user.id !== active);
  await oneTabAtATime(async () => {
    const [key] = await Promise.all([own(), ...others.map(async (session) => {
      const out = await keysOut(session);
      if (!out?.enabled) return;
      const user = session.user.id;
      const kept = stored().find((entry) => entry.user === user && entry.holder === server);
      if (kept?.withheld || (kept?.key && standing(kept, out.keys, session) !== "gone")) return;
      if (!allowed && !kept?.asked && outHere(out.keys, server)) return;
      await giveAndKeep(session, server);
    })]);
    given = key;
  });
  return given;
}

let settling: Promise<void> | null = null;

function lastAsked(): { for: string; at: number } {
  try {
    const parsed = JSON.parse(store()?.getItem(ASKED_KEY) ?? "null") as { for?: unknown; at?: unknown } | null;
    return { for: typeof parsed?.for === "string" ? parsed.for : "", at: typeof parsed?.at === "number" ? parsed.at : 0 };
  } catch {
    return { for: "", at: 0 };
  }
}

// A round runs in one tab of this browser at a time, so a mark of asking it meets is one a page left behind, and
// two tabs don't give the same key in turn, each taking back the other's.
async function oneTabAtATime(round: () => Promise<void>): Promise<void> {
  const locks = typeof navigator === "undefined" ? undefined : navigator.locks;
  if (locks) await locks.request("leafen:given-list-keys", round);
  else await round();
}

/** Keys being given now, which a switch to another server waits for a moment. */
export function givenKeysSettling(): Promise<void> | null {
  return settling;
}

/**
 * Gives the other servers' pages this page knows a key for each account
 * signed in here that this browser gave them none of yet, puts the sign-in
 * here on those given before it, and forgets those given for accounts signed
 * out here, or since taken back or ended.
 */
export function giveListKeys(force = false): Promise<void> {
  if (typeof window === "undefined" || isPackagedClient()) return Promise.resolve();
  if (settling) return settling;
  const self = serverIdentity();
  const accounts = signedIn();
  const servers = listProfiles().map((profile) => profile.id).filter((id) => id !== self && id !== LOCAL_PROFILE_ID);
  const asking = `${accounts.map((session) => `${session.user.id}:${session.sessionId ?? ""}`).sort().join(" ")}|${servers.sort().join(" ")}`;
  const before = lastAsked();
  // An answer missed asks again at once.
  const missed = stored().some((given) => given.asked);
  if (!force && !missed && asking === before.for && Date.now() - before.at < ASK_EVERY_MS && Date.now() >= before.at) return Promise.resolve();
  try {
    store()?.setItem(ASKED_KEY, JSON.stringify({ for: asking, at: Date.now() }));
  } catch {
    // Asked again next time.
  }
  settling = oneTabAtATime(async () => {
    const users = new Set(accounts.map((session) => session.user.id));
    const before = stored();
    // Accounts signed out here leave nothing behind: one signed in again is given anew. Nor do servers no longer
    // listed, but for a key still out: connected again, it goes along — given anew it would take that one's place.
    const dropped = new Set(before.filter((entry) => !users.has(entry.user) || (!entry.key && !servers.includes(entry.holder)))
      .map((entry) => entry.id));
    const withheld = new Set<string>();
    for (const session of accounts) {
      const out = await keysOut(session);
      // Not read, what is kept for it stands.
      if (!out) continue;
      const user = session.user.id;
      for (const entry of before) {
        if (entry.user !== user || dropped.has(entry.id)) continue;
        const stands = entry.key ? standing(entry, out.keys, session) : "here";
        if (stands === "ours") await putLoginOn(session, entry);
        else if (stands === "withheld" && servers.includes(entry.holder)) withheld.add(entry.id);
        else if (stands !== "here") dropped.add(entry.id);
      }
      if (!out.enabled) {
        for (const entry of before) if (entry.user === user && entry.asked) dropped.add(entry.id);
        continue;
      }
      for (const holder of servers) {
        const kept = before.find((entry) => entry.user === user && entry.holder === holder && !dropped.has(entry.id));
        if (kept && !kept.asked) continue;
        // This sign-in gave one already, by a page that kept none of it: it is left where it is — but the one this
        // browser asked for and missed the answer of is given again, taking that one's place.
        if (!kept?.asked && outHere(out.keys, holder)) continue;
        if (await giveAndKeep(session, holder)) dropped.add(`asked:${user}:${holder}`);
      }
    }
    // What a connection kept meanwhile (keepGivenKey) stays beside these.
    save(stored().filter((entry) => !dropped.has(entry.id))
      .map((entry): Given => withheld.has(entry.id) ? { ...entry, key: "", withheld: true } : entry));
  }).catch(() => undefined).finally(() => { settling = null; });
  return settling;
}
