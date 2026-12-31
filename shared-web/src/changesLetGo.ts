// Whoever signs out while something waits here that no server has is asked
// first, and may let go of it: it is taken off this device then. A store that
// doesn't answer keeps it all the same, and would hand it to the server once
// the same person signed in again. So what they let go of is named here as they
// say so, by the account's ID, the store and the moment, before any of it goes:
// each store takes off what an account had there up to that moment as it
// opens, before anything else is asked of it, and the name goes with it.
// What was written since stays, and another account's: nothing is named but
// by that press.
import { serverScopedName } from "./serverOrigin";

const LET_GO = "leafen:v2:changes-let-go";

/**
 * The stores on this device that keep what a server doesn't have yet: the
 * pages' changes, what is typed in a field, the pages' text, the changes from
 * before there was the first of these, the files put in the pages (web
 * filesToSendStore.ts), what the services write (writtenHere.ts), the files
 * changed offline (keptByServices.ts) and what installed apps' screens haven't
 * sent (appDataKept.ts).
 */
export const changeStores = ["changes", "typed", "text", "older", "files", "written", "offline", "apps"] as const;
export type ChangeStore = (typeof changeStores)[number];
/** What an account let go of in a store: all it had there up to that moment (ms); `scope` tells the servers one page of the Leafen app's works with apart (serverOrigin.ts serverScopedName). */
export type LetGo = { user: string; store: ChangeStore; upTo: number; scope: string };

function named(): LetGo[] {
  try {
    const all: unknown = JSON.parse(localStorage.getItem(LET_GO) ?? "[]");
    return Array.isArray(all) ? all.filter((one): one is LetGo => typeof one?.user === "string" && typeof one?.store === "string" && Number.isFinite(one?.upTo) && typeof one?.scope === "string") : [];
  } catch {
    return [];
  }
}

function name(change: (all: LetGo[]) => LetGo[]): void {
  try {
    const was = named(), now = change(was);
    if (now.length) localStorage.setItem(LET_GO, JSON.stringify(now));
    else if (was.length) localStorage.removeItem(LET_GO);
  } catch {
    // A storage that keeps nothing kept nothing of the account either.
  }
}

/** Names what an account let go of just now, in every store, as the person answered that they do. */
export function letGoOfChanges(user: string): void {
  const upTo = Date.now(), scope = serverScopedName("");
  name((all) => [...all.filter((one) => one.user !== user), ...changeStores.map((store) => ({ user, store, upTo, scope }))]);
}

/** What is still to go from a store, of every account or of one. */
export const changesLetGo = (store: ChangeStore, user?: string): LetGo[] => named().filter((one) => one.store === store && (user === undefined || one.user === user));

/** Says that what an account let go of up to then has gone from a store. */
export function changesWent(store: ChangeStore, user: string, upTo = Date.now()): void {
  name((all) => all.filter((one) => one.store !== store || one.user !== user || one.upTo > upTo));
}

/** Takes off what is still to go from a store as it opens, before anything is read there; it throws where that fails, the store then not to be used. */
export async function letGoFirst(store: ChangeStore, takeOff: (gone: LetGo) => Promise<void>, user?: string): Promise<void> {
  for (const gone of changesLetGo(store, user)) {
    await takeOff(gone);
    changesWent(store, gone.user, gone.upTo);
  }
}
