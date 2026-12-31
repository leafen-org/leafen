import { useSyncExternalStore } from "react";

/*
 * The rows' pages this device sent to the trash, at the press, until they are
 * taken out of it or the server refuses. A list that names rows apart from
 * their database — the pages shared with the reader, their favorites, the
 * library's — reads each once, and leaves these out meanwhile: a row shared by
 * itself, sent to the trash from its page, stood on in the list its reader
 * went to.
 *
 * Whether one is back is the server's to say once it has answered for the
 * trash ("answered"; "going" till then): another person may have restored it,
 * or it was refused as what the device kept went at last. A list naming it
 * asks then (useLibraryPages), and the row the server gives back is noted out
 * of the trash. Taken out only by this window's own restore, it stayed gone
 * from its reader's lists, all they were given, till the window was loaded
 * again (2026-12-30).
 */
type RowTrash = { state: "going" | "answered"; press: symbol };
export type RowsTrashedHere = ReadonlyMap<string, RowTrash>;
let trashed: RowsTrashedHere = new Map();
const listeners = new Set<() => void>();

function change(rowIds: readonly string[], to: (now: RowTrash | undefined, id: string) => RowTrash | undefined) {
  const next = new Map(trashed);
  let changed = false;
  for (const id of rowIds) {
    const now = trashed.get(id), then = to(now, id);
    if (now === then) continue;
    changed = true;
    if (then) next.set(id, then); else next.delete(id);
  }
  if (!changed) return;
  trashed = next;
  for (const listener of listeners) listener();
}

/** Notes rows sent to the trash here; the answer tells that the server answered for them, unless they went anew since. */
export function noteRowsTrashedHere(rowIds: readonly string[]): () => void {
  const press = Symbol("trash");
  change(rowIds, () => ({ state: "going", press }));
  return () => change(rowIds, (now) => now?.press === press ? { state: "answered", press } : now);
}

/** Notes rows out of the trash, or never taken there; found so by the server, only those noted still as they were when it was `asked`. */
export function noteRowsBackHere(rowIds: readonly string[], asked?: RowsTrashedHere) {
  change(rowIds, (now, id) => asked && asked.get(id) !== now ? now : undefined);
}

const subscribe = (listener: () => void) => { listeners.add(listener); return () => { listeners.delete(listener); }; };

/** The rows sent to the trash here and not known back, each with whether the server has answered for it. */
export function useRowsTrashedHere() {
  return useSyncExternalStore(subscribe, () => trashed);
}
