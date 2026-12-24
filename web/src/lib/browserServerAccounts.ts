import { authErrorCodes, type SwitcherList } from "@/authWire.generated";
import { loadSession, otherSessions } from "./authSessionStore";
import { givenKeysFor } from "./givenListKeys";
import {
  accountKeysOf, dropHeldKeys, heldAccountKeys, heldKeyOf, heldKeysFor, heldKeysOf, keepHandedKeys, keepHeldKeys, keepReadKey, type AccountKeyEntry,
  type HeldKey,
} from "./heldAccountKeys";
import { ownAccountOn } from "./otherServerAccounts";
import {
  appOf,
  applyProfileList,
  forgetProfile,
  listProfiles,
  markProfileList,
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
    ...heldAccountKeys().filter((entry) => !ids.has(entry.server) && entry.server !== self).map(({ server, user, key }) => ({ server, user, key })),
  ];
}

// A server's group now shows another of its accounts: its profile reads that one's list, as last read; one whose key
// was taken back (no `key`) offers to connect again there.
function showAccount(server: string, user: string, key: string): void {
  if (key) setProfileListKey(server, key);
  const account = serverAccountsOf(server).find((known) => known.userId === user);
  if (!account) return;
  applyProfileList(server, {
    account: { name: account.name, email: account.email, avatar: "" },
    workspaces: account.workspaces.map((item) => ({ ...item, ...(account.unread.includes(item.id) ? { unread: true } : {}) })),
    apps: account.apps,
  });
  if (!key) markProfileList(server, "unknown");
}

/**
 * Takes a server's list key the page of the server at `giver` handed over:
 * its own server's, given to this page, is read with from then on; another's
 * where this page holds none (heldAccountKeys.ts).
 */
export function absorbListKey(server: string, key: string, giver: string): void {
  const profile = listProfiles().find((known) => known.id === server);
  if (profile?.listKey && server !== giver) return;
  // The key its group read with ended; one an earlier build left held for its account ended with it.
  if (profile?.listState === "unknown") dropShownKey(profile);
  setProfileListKey(server, key);
}

/** Forgets the key of the account a server's group shows, as it reads nothing more. */
export function dropShownKey(profile: ServerProfile): void {
  const shown = ownAccountOn(profile)?.userId;
  if (shown) dropHeldKeys(profile.id, (user) => user !== shown);
}

/** The keys to read the account a server's group shows with, once its profile's reads nothing more. */
export function otherShownKeys(profile: ServerProfile): string[] {
  const shown = ownAccountOn(profile)?.userId;
  return shown ? heldKeysFor(profile.id, shown).filter((key) => key !== profile.listKey) : [];
}

/** Keeps the key a server's list was just read with for its group and its account. */
export function keepShownKey(profile: ServerProfile, list: SwitcherList, key: string): void {
  if (key !== profile.listKey) setProfileListKey(profile.id, key);
  if (list.account.id) keepReadKey(profile.id, list.account.id, key);
}

/**
 * Takes the account keys the page of the server at `giver` handed over, and which
 * accounts are signed in on that server now: those signed out there leave
 * this page's switcher, and a server whose group showed one shows the
 * account used there instead. A list that may leave some out (an earlier
 * build's, cut) tells no sign-out: an account signed out there leaves as its
 * key is refused (refreshHeldAccountsOn). The key that server gives now for
 * the account its group shows is the one read with from then on: the one
 * before may have ended there, as a sign-in ended from another device ends
 * its keys, and the group is taken up again without asking.
 */
export function absorbAccountKeys(entries: unknown, signedIn: unknown, giver: string): void {
  const self = serverIdentity();
  // Only servers this page lists: one the person took out of it stays out.
  const listed = new Set(listProfiles().map((profile) => profile.id));
  const taken = accountKeysOf(entries).filter((entry) => entry.server !== self && listed.has(entry.server));
  keepHandedKeys(taken, giver);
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
  // A group whose list was never read shows the account used there.
  const own = !shown ? there.active : stays(shown.userId) ? shown.userId : "";
  const given = own ? taken.find((entry) => entry.server === there.server && entry.user === own)?.key : "";
  if (profile && given && given !== profile.listKey) setProfileListKey(there.server, given);
  if (given || (profile?.listKey && (!shown || stays(shown.userId)))) return;
  const next = [there.active, ...there.users].find((user) => heldKeyOf(there.server, user));
  if (next) showAccount(there.server, next, heldKeyOf(there.server, next));
}

/**
 * What a list key a server refused says of its account: "gone", signed out
 * of that server's own page or closed there, so it leaves every page's
 * switcher; or "ended", its key taken back otherwise — the person withdrew
 * it, its login was ended from elsewhere, an administrator turned the account
 * off — so its group stays and offers to connect again. An account is told
 * so whether its server's group shows it or it stands beside that one. None
 * for an answer that is no refusal of the key.
 */
export function keyRefused(status: number, body: string): "gone" | "ended" | null {
  if (status !== 401) return null;
  try {
    return (JSON.parse(body) as { error?: { code?: unknown } }).error?.code === authErrorCodes.switcherKeySignedOut ? "gone" : "ended";
  } catch {
    return "ended";
  }
}

type ListRead = SwitcherList | "gone" | "ended" | null;

async function readWith(profile: ServerProfile, key: string): Promise<ListRead> {
  try {
    const response = await fetch(new URL("/api/leafen/v1/switcher/list", reachedAt(profile)), {
      headers: { authorization: `Bearer ${key}` }, cache: "no-store", signal: AbortSignal.timeout(LIST_WAIT_MS),
    });
    if (response.status === 401) return keyRefused(response.status, await response.text().catch(() => ""));
    return response.ok ? await response.json() as SwitcherList : null;
  } catch {
    return null;
  }
}

// Reads an account's list with the key held for it, or with its spare where that one reads nothing more.
async function readHeld(profile: ServerProfile, entry: HeldKey): Promise<ListRead> {
  let key = entry.key;
  let read = await readWith(profile, key);
  if (entry.spare && (read === "gone" || read === "ended")) {
    key = entry.spare;
    read = await readWith(profile, key);
  }
  if (read && read !== "gone" && read !== "ended") keepReadKey(profile.id, entry.user, key);
  return read;
}

function accountFrom(before: ServerAccount | undefined, userId: string, list: SwitcherList, addedAt: number): ServerAccount {
  return {
    lastPath: before?.lastPath ?? "", addedAt: before?.addedAt ?? addedAt,
    userId, email: list.account.email, name: list.account.name,
    workspaces: list.workspaces.flatMap((item) => workspaceOf(item) ?? []),
    apps: list.apps.flatMap((app) => appOf(app) ?? []),
    unread: list.workspaces.filter((item) => item.unread).map((item) => item.id),
  };
}

/**
 * Brings what this page keeps of another server's accounts up to date: the
 * one its profile's key read (`list`, null where that key reads nothing any
 * more, its group staying as it was), and each other one this page holds a
 * key of, as its list answers now. One whose list isn't read keeps what it
 * showed, and so does one whose key was taken back, offering to connect
 * again (keyRefused); one signed out or closed there leaves the switcher.
 */
export async function refreshHeldAccountsOn(profile: ServerProfile, list: SwitcherList | null): Promise<void> {
  const own = (list ? list.account.id : ownAccountOn(profile)?.userId) ?? "";
  const known = serverAccountsOf(profile.id);
  const held = heldKeysOf(profile.id).filter((entry) => entry.user !== own && entry.key !== profile.listKey);
  const lists = await Promise.all(held.map((entry) => readHeld(profile, entry)));
  const next: ServerAccount[] = [];
  const before = known.find((account) => account.userId === own);
  if (own && list) next.push(accountFrom(before, own, list, known.length ? Date.now() : profile.addedAt));
  else if (before) next.push(before);
  held.forEach((entry, index) => {
    const read = lists[index];
    const before = known.find((account) => account.userId === entry.user);
    if (read === "gone" || read === "ended") {
      dropHeldKeys(profile.id, (user) => user !== entry.user);
      if (before && read === "ended") next.push({ ...before, listEnded: true });
    } else if (read) next.push(accountFrom(before, entry.user, read, Date.now() + index + 1));
    else if (before) next.push(before);
  });
  // One whose key was taken back before stays too, until it is connected again, signed out there or taken off the list.
  next.push(...known.filter((account) => account.listEnded && !next.some((kept) => kept.userId === account.userId)
    && !held.some((entry) => entry.user === account.userId)));
  next.sort((left, right) => left.addedAt - right.addedAt);
  if (JSON.stringify(next) !== JSON.stringify(known)) keepServerAccountsOf(profile.id, next);
  // The key ended before its account was ever read: the group shows one that reads.
  const first = list || own ? undefined : next.find((account) => heldKeyOf(profile.id, account.userId));
  if (first) showAccount(profile.id, first.userId, heldKeyOf(profile.id, first.userId));
}

/** The keys a sign-out there may go with, in turn: the account's own, and the profile's where it is the account its group shows. */
export function signOutKeysOf(server: string, user = ""): string[] {
  const profile = listProfiles().find((known) => known.id === server);
  const shown = profile ? ownAccountOn(profile)?.userId ?? "" : "";
  const group = profile?.listKey && (!user || user === shown) ? [profile.listKey] : [];
  const held = heldKeysFor(server, user || shown);
  return [...new Set(user ? [...held, ...group] : [...group, ...held])];
}

/** What a sign-out took from this page's switcher, put back if that server refuses it. */
export type LeftAccount = { server: string; profile?: ServerProfile; accounts: ServerAccount[]; held: HeldKey[] };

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
  const next = leaving ? rest.find((account) => heldKeyOf(server, account.userId)) ?? rest.find((account) => account.listEnded) : undefined;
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
