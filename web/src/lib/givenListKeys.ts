import type { SwitcherKeyIssued, SwitcherKeyList } from "@/authWire.generated";
import type { Session } from "@/types";
import { loadSession, otherSessions, renewOtherSession, renewSessionToken, sameSessionSignIn } from "./authSessionStore";
import { isPackagedClient } from "./packagedClient";
import { listProfiles, LOCAL_PROFILE_ID, serverProfileId, validListKey } from "./profileRegistry";
import { serverIdentity, serverOrigin } from "./serverOrigin";

// The list keys this server gave other servers' pages for the accounts
// signed in on this page, a page a server serves: one for each of its
// accounts and each other server it knows, kept here so that going to that
// server's page hands over every account's (switcherLists.ts), and that
// server's switcher lists each account signed in here. A key is given only
// where none is out for that account and that server's pages: giving one
// again takes back the one they hold, and every copy of it. One taken back
// while its account stays signed in here — in Settings > Server accounts —
// is not given again; the person allows it again by adding this server
// there anew. The app asks each server with the sign-ins it keeps instead.
// Every key given is kept, however many accounts and servers: one let go
// would read as none out, and that server's pages would never get that
// account's key again (one is out already).

const GIVEN_KEY = "leafen:v2:given-list-keys";
// What was last asked for and when, so a page loaded again soon after asks nothing.
const ASKED_KEY = "leafen:v2:given-list-keys-asked";
// Asked again at most this often unless the accounts or the servers changed.
const ASK_EVERY_MS = 5 * 60_000;
const ASK_WAIT_MS = 15_000;

// A key is kept here the moment its answer comes, and the asking is marked
// before it goes: a page that leaves meanwhile — to another server, closed or
// loaded again — keeps what was given before it, and the next page gives
// again the one whose answer it missed, which the server holds for no page.
const CLOCK_SLACK_MS = 60_000;

/**
 * A key given, or one taken back since (`withheld`, its key gone), which isn't
 * given again; or one asked for at `asked` whose answer was not kept yet.
 */
type Given = { user: string; holder: string; key: string; id: string; withheld?: true; asked?: number };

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
      if (item.withheld === true) return [{ user: item.user, holder: item.holder, key: "", id: item.id, withheld: true }];
      if (typeof item.asked === "number") return [{ user: item.user, holder: item.holder, key: "", id: item.id, asked: item.asked }];
      return validListKey(item.key) ? [{ user: item.user, holder: item.holder, key: item.key, id: item.id }] : [];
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

/** Keeps a key this server gave the pages at `holder` for an account here, in place of one given them before. */
export function keepGivenKey(user: string, holder: string, issued: SwitcherKeyIssued): void {
  const server = serverProfileId(holder);
  if (!server || !user || !validListKey(issued.key)) return;
  save([...stored().filter((given) => given.user !== user || given.holder !== server),
    { user, holder: server, key: issued.key, id: issued.entry.id }]);
}

// Marks a key asked for before the asking goes, so a page that leaves before its answer leaves a mark (above).
function markAsked(user: string, holder: string): void {
  save([...stored().filter((given) => given.user !== user || given.holder !== holder || !given.asked),
    { user, holder, key: "", id: `asked:${user}:${holder}`, asked: Date.now() }]);
}

// Whether the key out for a holder is the one asked for at `asked` whose answer was missed: made from the asking
// until the asking gave up, give or take the two clocks' difference. Made at another time, it is another browser's.
function answerMissed(asked: number, made: number): boolean {
  return made >= asked - CLOCK_SLACK_MS && made <= asked + ASK_WAIT_MS + CLOCK_SLACK_MS;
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
  const response = await fetch(new URL(`/api/leafen/v1${path}`, serverOrigin()), {
    ...init, cache: "no-store", signal: AbortSignal.timeout(ASK_WAIT_MS),
    headers: { ...(init.body ? { "content-type": "application/json" } : {}), authorization: `Bearer ${session.token}` },
  });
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
    const response = await askAs(session, "/account/switcher-keys", { method: "POST", body: JSON.stringify({ holder }) });
    if (!response.ok) return "refused";
    const issued = await response.json() as SwitcherKeyIssued | null;
    return issued && validListKey(issued.key) ? issued : "refused";
  } catch {
    return null;
  }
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
 * signed in here that they hold none of yet, and forgets those given for
 * accounts signed out here or servers no longer listed, or since taken back.
 */
export function giveListKeys(force = false): Promise<void> {
  if (typeof window === "undefined" || isPackagedClient()) return Promise.resolve();
  if (settling) return settling;
  const self = serverIdentity();
  const accounts = signedIn();
  const servers = listProfiles().map((profile) => profile.id).filter((id) => id !== self && id !== LOCAL_PROFILE_ID);
  const asking = `${accounts.map((session) => session.user.id).sort().join(" ")}|${servers.sort().join(" ")}`;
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
    // Accounts signed out here and servers no longer listed leave nothing behind: one signed in again is given anew.
    const dropped = new Set(before.filter((entry) => !users.has(entry.user) || !servers.includes(entry.holder)).map((entry) => entry.id));
    const withheld = new Set<string>();
    for (const session of accounts) {
      const out = await keysOut(session);
      // Not read, what is kept for it stands.
      if (!out) continue;
      const user = session.user.id;
      for (const entry of before) {
        if (entry.user === user && entry.key && !dropped.has(entry.id) && !out.keys.some((key) => key.id === entry.id)) withheld.add(entry.id);
      }
      if (!out.enabled) {
        for (const entry of before) if (entry.user === user && entry.asked) dropped.add(entry.id);
        continue;
      }
      for (const holder of servers) {
        const kept = before.find((entry) => entry.user === user && entry.holder === holder && !dropped.has(entry.id));
        if (kept && !kept.asked) continue;
        // One is out already, given in another browser or before keys were kept here: it is left where it is —
        // but the one this browser asked for and missed the answer of is given again, taking that one back.
        const held = out.keys.find((key) => serverProfileId(key.holder) === holder);
        if (held && !(kept?.asked && answerMissed(kept.asked, held.createdAt))) {
          if (kept) dropped.add(kept.id);
          continue;
        }
        markAsked(user, holder);
        const issued = await give(session, holder);
        // Kept as it comes, so a page that leaves before the round ends keeps it; with no answer, the mark asks again.
        if (issued === "refused") dropped.add(`asked:${user}:${holder}`);
        else if (issued) keepGivenKey(user, holder, issued);
      }
    }
    // What a connection kept meanwhile (keepGivenKey) stays beside these.
    save(stored().filter((entry) => !dropped.has(entry.id))
      .map((entry): Given => withheld.has(entry.id) ? { user: entry.user, holder: entry.holder, key: "", id: entry.id, withheld: true } : entry));
  }).catch(() => undefined).finally(() => { settling = null; });
  return settling;
}
