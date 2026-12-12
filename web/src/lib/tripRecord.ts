// What a page keeps for its way back from another site — another server's
// page asked to sign out there, or to let this page see its list — waits in
// this browser's local storage under the trip's own state, which goes there
// in the address and comes back in it, not in the tab's session storage.
// Leafen's pages keep Cross-Origin-Opener-Policy: same-origin, so each trip
// to another site moves the tab to a new browsing context group, and Chrome
// then opened the page coming back with its session storage as another of
// the tab's pages had last seen it — the record written for the trip was
// not there, and the account the other server refused or the person kept
// there dropped from the menu (2026-12-11, two servers on two sites: at two
// returns of seven; at none of four with the header left off). Local storage read as
// last written on every return. A record is taken once; one whose way back
// never came is dropped after an hour.

// public/theme-init.js reads a provider sign-in's record back by this name and life (providerTabStorage.ts).
const PREFIX = "leafen:v2:trip:";
const LIFE_MS = 60 * 60_000;

type Kept = { at: number; value: unknown };

function store(): Storage | null {
  try {
    return globalThis.localStorage ?? null;
  } catch {
    return null;
  }
}

function nameOf(kind: string, state: string): string {
  return `${PREFIX}${kind}:${state}`;
}

function readKept(storage: Storage, name: string): Kept | null {
  try {
    const kept = JSON.parse(storage.getItem(name) ?? "null") as Kept | null;
    return kept && typeof kept.at === "number" ? kept : null;
  } catch {
    return null;
  }
}

// Records whose way back never came, an hour on.
function dropOld(storage: Storage): void {
  const now = Date.now();
  for (let index = storage.length - 1; index >= 0; index -= 1) {
    const name = storage.key(index);
    if (!name?.startsWith(PREFIX)) continue;
    const kept = readKept(storage, name);
    if (!kept || now - kept.at > LIFE_MS) storage.removeItem(name);
  }
}

/** Keeps what the page needs back from a trip, under the state the trip's address carries. */
export function keepForTrip(kind: string, state: string, value: unknown): void {
  const storage = store();
  if (!storage || !state) return;
  try {
    dropOld(storage);
    storage.setItem(nameOf(kind, state), JSON.stringify({ at: Date.now(), value } satisfies Kept));
  } catch {
    // Kept nowhere, the trip comes back to nothing, as one that never comes.
  }
}

/** What was kept for the trip with this state, taken once; null when none is (or it is an hour old). */
export function takeFromTrip<T>(kind: string, state: string | null): T | null {
  const storage = store();
  if (!storage || !state) return null;
  const name = nameOf(kind, state);
  const kept = readKept(storage, name);
  try {
    storage.removeItem(name);
    dropOld(storage);
  } catch {
    // Left in place, it goes with the next trip's keeping.
  }
  return kept && Date.now() - kept.at <= LIFE_MS ? kept.value as T : null;
}
