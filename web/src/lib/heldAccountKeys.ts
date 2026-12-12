import { serverProfileId, validListKey } from "./profileRegistry";

// The list keys this page holds for other servers' accounts, a page a
// server serves: each account signed in on another server has its own,
// which that server's page gave as the person came from it, or another
// server's page handed on (switcherLists.ts). A server's profile keeps the
// key of the account its group shows (profileRegistry.ts); these are every
// account's there, read beside it (browserServerAccounts.ts). Every one is
// kept, however many: one let go would take its account out of the switcher
// with nothing said; a key leaves as its account signs out there.

const HELD_KEY = "leafen:v2:server-account-keys";
const MAX_ID = 64;

export type AccountKeyEntry = { server: string; user: string; key: string };

function store(): Storage | null {
  try {
    return globalThis.localStorage ?? null;
  } catch {
    return null;
  }
}

/** The entries a value names, each a server's account once, the first kept. */
export function accountKeysOf(value: unknown): AccountKeyEntry[] {
  if (!Array.isArray(value)) return [];
  const seen = new Set<string>();
  return value.flatMap((item: Partial<AccountKeyEntry> | null) => {
    const server = serverProfileId(typeof item?.server === "string" ? item.server : "");
    const user = typeof item?.user === "string" && item.user.length <= MAX_ID ? item.user : "";
    if (!server || !user || !validListKey(item?.key) || seen.has(`${server} ${user}`)) return [];
    seen.add(`${server} ${user}`);
    return [{ server, user, key: item.key }];
  });
}

/** Every key held here for other servers' accounts. */
export function heldAccountKeys(): AccountKeyEntry[] {
  try {
    return accountKeysOf(JSON.parse(store()?.getItem(HELD_KEY) ?? "[]"));
  } catch {
    return [];
  }
}

function save(entries: AccountKeyEntry[]): void {
  try {
    store()?.setItem(HELD_KEY, JSON.stringify(entries));
  } catch {
    // The switcher shows the accounts it knew.
  }
}

export function heldKeysOf(server: string): AccountKeyEntry[] {
  return heldAccountKeys().filter((entry) => entry.server === server);
}

export function heldKeyOf(server: string, user: string): string {
  return heldAccountKeys().find((entry) => entry.server === server && entry.user === user)?.key ?? "";
}

/** Keeps keys handed over, each in place of the one held for its account before. */
export function keepHeldKeys(entries: AccountKeyEntry[]): void {
  if (!entries.length) return;
  const held = heldAccountKeys();
  const next = [...held.filter((entry) => !entries.some((taken) => taken.server === entry.server && taken.user === entry.user)), ...entries];
  if (JSON.stringify(next) !== JSON.stringify(held)) save(next);
}

/** Forgets the keys of a server's accounts that `keep` doesn't name, or of every one there. */
export function dropHeldKeys(server: string, keep: (user: string) => boolean = () => false): void {
  const held = heldAccountKeys();
  const next = held.filter((entry) => entry.server !== server || keep(entry.user));
  if (next.length !== held.length) save(next);
}
