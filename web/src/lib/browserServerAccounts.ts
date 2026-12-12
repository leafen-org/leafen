import type { SwitcherList } from "@/authWire.generated";
import { loadSession, otherSessions } from "./authSessionStore";
import { givenKeysFor } from "./givenListKeys";
import { accountKeysOf, dropHeldKeys, heldAccountKeys, heldKeyOf, heldKeysOf, keepHeldKeys, type AccountKeyEntry } from "./heldAccountKeys";
import { ownAccountOn } from "./otherServerAccounts";
import {
  appOf,
  applyProfileList,
  forgetProfile,
  listProfiles,
  profileAt,
  reachedAt,
  restoreProfile,
  serverProfileId,
  setProfileListKey,
  workspaceOf,
  type ServerProfile,
} from "./profileRegistry";
import { keepServerAccountsOf, serverAccountsOf, type ServerAccount } from "./serverAccounts";
import { serverIdentity } from "./serverOrigin";

// Another server's accounts in a page a server serves, as the app shows
// them from the sign-ins it keeps (otherServerAccounts.ts): every account
// signed in on that server, each read with its own list key, kept here as
// that server's accounts are (serverAccounts.ts keepServerAccountsOf). As
// the person goes from one server's page to another's, the page hands over
// a key of its own server's for each account signed in there, every key it
// holds of other servers' accounts, and which accounts are signed in on its
// server now; the account a server's group shows is the one its profile's
// key reads. Each list goes whole, however many accounts a person signs in:
// an account left out of the list of those signed in there would read as
// signed out there and leave this page's switcher.

const LIST_WAIT_MS = 15_000;
// A page of an earlier build sent at most this many of the accounts signed in on its server, and didn't say whether
// it left some out: a list that long from one may be cut, and tells no account signed out.
const EARLIER_PAGE_MOST_ACCOUNTS = 16;

/**
 * The accounts signed in on a server's page now, the one used there among them; `complete` where the list holds
 * every one of them, so an account it doesn't name signed out there.
 */
export type SignedInThere = { server: string; users: string[]; active: string; complete: boolean };

/** The accounts signed in on this server's page, every one, for another server's page to go by. */
export function signedInHere(): SignedInThere {
  const active = loadSession();
  return {
    server: serverIdentity(),
    users: [...(active ? [active] : []), ...otherSessions()].map((session) => session.user.id),
    active: active?.user.id ?? "",
    complete: true,
  };
}

function signedInOf(value: unknown): SignedInThere | null {
  const item = value as Partial<SignedInThere> | null;
  const server = serverProfileId(typeof item?.server === "string" ? item.server : "");
  if (!server || !Array.isArray(item?.users)) return null;
  const users = item.users.filter((user): user is string => typeof user === "string" && user.length > 0 && user.length <= 64);
  const complete = item.complete === true || (item.complete === undefined && item.users.length < EARLIER_PAGE_MOST_ACCOUNTS);
  return { server, users, active: typeof item.active === "string" && users.includes(item.active) ? item.active : users[0] ?? "", complete };
}

/**
 * The account keys to hand the page at `target`: those this server gave it
 * for the accounts signed in here, and those this page holds of other
 * servers' accounts — none of the target's own.
 */
export function accountKeysFor(target: string): AccountKeyEntry[] {
  const self = serverIdentity();
  const there = profileAt(target);
  const ids = new Set([serverProfileId(target), there?.id ?? "", there ? reachedAt(there) : ""].filter(Boolean));
  return [
    ...givenKeysFor(there?.id ?? target).map(({ user, key }) => ({ server: self, user, key })),
    ...heldAccountKeys().filter((entry) => !ids.has(entry.server) && entry.server !== self),
  ];
}

// A server's group now shows another of its accounts: its profile reads that one's list, as last read.
function showAccount(server: string, user: string, key: string): void {
  setProfileListKey(server, key);
  const account = serverAccountsOf(server).find((known) => known.userId === user);
  if (!account) return;
  applyProfileList(server, {
    account: { name: account.name, email: account.email, avatar: "" },
    workspaces: account.workspaces.map((item) => ({ ...item, ...(account.unread.includes(item.id) ? { unread: true } : {}) })),
    apps: account.apps,
  });
}

/**
 * Takes the account keys another server's page handed over, and which
 * accounts are signed in on that server now: those signed out there leave
 * this page's switcher, and a server whose group showed one shows the
 * account used there instead. A list that may leave some out (an earlier
 * build's, cut) tells no sign-out: an account signed out there leaves as its
 * key is refused (refreshHeldAccountsOn).
 */
export function absorbAccountKeys(entries: unknown, signedIn: unknown): void {
  const self = serverIdentity();
  // Only servers this page lists: one the person took out of it stays out.
  const listed = new Set(listProfiles().map((profile) => profile.id));
  keepHeldKeys(accountKeysOf(entries).filter((entry) => entry.server !== self && listed.has(entry.server)));
  const there = signedInOf(signedIn);
  if (!there || there.server === self || !listed.has(there.server)) return;
  const users = new Set(there.users);
  const stays = (user: string) => !there.complete || users.has(user);
  const profile = listProfiles().find((known) => known.id === there.server);
  const shown = profile ? ownAccountOn(profile) : undefined;
  dropHeldKeys(there.server, stays);
  const accounts = serverAccountsOf(there.server);
  if (accounts.some((account) => !stays(account.userId))) {
    keepServerAccountsOf(there.server, accounts.filter((account) => stays(account.userId)));
  }
  if (profile?.listKey && (!shown || stays(shown.userId))) return;
  const next = [there.active, ...there.users].find((user) => heldKeyOf(there.server, user));
  if (next) showAccount(there.server, next, heldKeyOf(there.server, next));
}

type ListRead = SwitcherList | "gone" | null;

async function readWith(profile: ServerProfile, key: string): Promise<ListRead> {
  try {
    const response = await fetch(new URL("/api/leafen/v1/switcher/list", reachedAt(profile)), {
      headers: { authorization: `Bearer ${key}` }, cache: "no-store", signal: AbortSignal.timeout(LIST_WAIT_MS),
    });
    if (response.status === 401) return "gone";
    return response.ok ? await response.json() as SwitcherList : null;
  } catch {
    return null;
  }
}

function accountFrom(before: ServerAccount | undefined, userId: string, list: SwitcherList, addedAt: number): ServerAccount {
  return {
    ...(before ?? { lastPath: "", addedAt }),
    userId, email: list.account.email, name: list.account.name,
    workspaces: list.workspaces.flatMap((item) => workspaceOf(item) ?? []),
    apps: list.apps.flatMap((app) => appOf(app) ?? []),
    unread: list.workspaces.filter((item) => item.unread).map((item) => item.id),
  };
}

/**
 * Brings what this page keeps of another server's accounts up to date: the
 * one its profile's key read (`list`), and each other one this page holds a
 * key of, as its list answers now. One whose list isn't read keeps what it
 * showed; one whose key is taken back leaves the switcher.
 */
export async function refreshHeldAccountsOn(profile: ServerProfile, list: SwitcherList): Promise<void> {
  const own = list.account.id ?? "";
  const known = serverAccountsOf(profile.id);
  const held = heldKeysOf(profile.id).filter((entry) => entry.user !== own && entry.key !== profile.listKey);
  const lists = await Promise.all(held.map((entry) => readWith(profile, entry.key)));
  const next: ServerAccount[] = [];
  if (own) next.push(accountFrom(known.find((account) => account.userId === own), own, list, known.length ? Date.now() : profile.addedAt));
  held.forEach((entry, index) => {
    const read = lists[index];
    const before = known.find((account) => account.userId === entry.user);
    if (read === "gone") dropHeldKeys(profile.id, (user) => user !== entry.user);
    else if (read) next.push(accountFrom(before, entry.user, read, Date.now() + index + 1));
    else if (before) next.push(before);
  });
  next.sort((left, right) => left.addedAt - right.addedAt);
  if (JSON.stringify(next) !== JSON.stringify(known)) keepServerAccountsOf(profile.id, next);
}

/** The key a sign-out there goes with: the account's own, or the profile's where it is the account its group shows. */
export function signOutKeyOf(server: string, user = ""): string {
  const profile = listProfiles().find((known) => known.id === server);
  if (!user) return profile?.listKey ?? "";
  const own = profile ? ownAccountOn(profile) : undefined;
  return heldKeyOf(server, user) || (own?.userId === user ? profile?.listKey ?? "" : "");
}

/** What a sign-out took from this page's switcher, put back if that server refuses it. */
export type LeftAccount = { server: string; profile?: ServerProfile; accounts: ServerAccount[]; held: AccountKeyEntry[] };

/**
 * Takes an account of another server out of this page's switcher as the
 * person signs out of it there: the server's group goes on with another
 * account of it this page holds a key of, and leaves with the last. Without
 * an account, the one its group shows.
 */
export function leaveAccountOn(server: string, user = ""): LeftAccount {
  const profile = listProfiles().find((known) => known.id === server);
  const left: LeftAccount = { server, profile, accounts: serverAccountsOf(server), held: heldKeysOf(server) };
  const shown = profile ? ownAccountOn(profile) : undefined;
  const leaving = user || shown?.userId || "";
  const rest = left.accounts.filter((account) => account.userId !== leaving);
  if (leaving) {
    dropHeldKeys(server, (held) => held !== leaving);
    keepServerAccountsOf(server, rest);
  }
  // Another account leaves its own group; the group's own gives way to the next, or the server leaves with it.
  if (user && shown?.userId !== user) return left;
  const next = leaving ? rest.find((account) => heldKeyOf(server, account.userId)) : undefined;
  if (next) showAccount(server, next.userId, heldKeyOf(server, next.userId));
  else {
    dropHeldKeys(server);
    keepServerAccountsOf(server, []);
    forgetProfile(server);
  }
  return left;
}

/** Puts back what a sign-out took (leaveAccountOn) where that server refused it. */
export function putBackAccountOn(left: LeftAccount): void {
  if (left.profile) {
    forgetProfile(left.server);
    restoreProfile(left.profile);
  }
  keepServerAccountsOf(left.server, left.accounts);
  keepHeldKeys(left.held);
}
