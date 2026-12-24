import { serverProfileId, validListKey } from "./profileRegistry";

// The list keys this page holds for other servers' accounts, a page a
// server serves: each account signed in on another server has its own,
// which that server's page gave as the person came from it, or another
// server's page handed on (switcherLists.ts). A server's profile keeps the
// key of the account its group shows (profileRegistry.ts); these are every
// account's there, read beside it (browserServerAccounts.ts). Every one is
// kept, however many: one let go would take its account out of the switcher
// with nothing said; a key leaves as its account signs out there.
//
// A page reads with the key given to itself, so taking back another page's
// leaves its list alone. The page a person comes from hands on its own
// server's key, given to this one, and those it holds of the others', given to
// it or to a third: such a one is taken where this page holds none for that
// account. Beside one it holds, it waits as its `spare` for the next read
// alone: read with where the one held turns out ended by then — the person
// logged out there, say, and in again since — and let go where that one reads,
// so a key taken back later isn't followed by another page's.

const HELD_KEY = "leafen:v2:server-account-keys";
const MAX_ID = 64;

export type AccountKeyEntry = { server: string; user: string; key: string };
/** One as this page keeps it. */
export type HeldKey = AccountKeyEntry & { spare?: string };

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
export function heldAccountKeys(): HeldKey[] {
  try {
    const kept = JSON.parse(store()?.getItem(HELD_KEY) ?? "[]") as Array<Partial<HeldKey> | null>;
    return accountKeysOf(kept).map((entry) => {
      const spare = kept.find((item) => item?.key === entry.key && item.user === entry.user)?.spare;
      return validListKey(spare) && spare !== entry.key ? { ...entry, spare } : entry;
    });
  } catch {
    return [];
  }
}

function save(entries: HeldKey[]): void {
  try {
    store()?.setItem(HELD_KEY, JSON.stringify(entries));
  } catch {
    // The switcher shows the accounts it knew.
  }
}

export function heldKeysOf(server: string): HeldKey[] {
  return heldAccountKeys().filter((entry) => entry.server === server);
}

export function heldKeyOf(server: string, user: string): string {
  return heldKeysFor(server, user)[0] ?? "";
}

/** The keys held for a server's account, the one read with first. */
export function heldKeysFor(server: string, user: string): string[] {
  const held = heldAccountKeys().find((entry) => entry.server === server && entry.user === user);
  return held ? [held.key, ...(held.spare ? [held.spare] : [])] : [];
}

/** Keeps keys handed over by the page of the server at `giver`: its own server's in place of those held, the others' beside them. */
export function keepHandedKeys(entries: AccountKeyEntry[], giver: string): void {
  const held = heldAccountKeys();
  keepHeldKeys(entries.map((entry): HeldKey => {
    const kept = entry.server === giver ? undefined : held.find((known) => known.server === entry.server && known.user === entry.user);
    return !kept ? entry : kept.key === entry.key ? kept : { ...kept, spare: entry.key };
  }));
}

/** Keeps the key a server's account was just read with, and lets go of any other. */
export function keepReadKey(server: string, user: string, key: string): void {
  const held = heldKeysFor(server, user);
  if (held.length !== 1 || held[0] !== key) keepHeldKeys([{ server, user, key }]);
}

/** Keeps these keys, each in place of the one held for its account before. */
export function keepHeldKeys(entries: HeldKey[]): void {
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
