import { useSyncExternalStore } from "react";

/**
 * The databases a page asked its server for as a formula or rollup saved on
 * it began to read them, until the page's read brings them. A page's graph
 * carries the databases its properties read, so a property that begins to
 * read another has nothing of it till the page is read again: worked out
 * without it, a formula over another database's rollup stood at 0 on every
 * row, as a true value does, till the page's next check minutes or seconds
 * later. The cells, cards and previews that read one show their wait mark
 * meanwhile (computedWaits in components/database/computedReach.ts).
 */
const asked = new Map<string, Set<string>>();
const NONE: ReadonlySet<string> = new Set();
const listeners = new Set<() => void>();
let coming = NONE;

function tell() {
  const ids = [...asked.values()].flatMap((databases) => [...databases]);
  coming = ids.length ? new Set(ids) : NONE;
  for (const listener of [...listeners]) listener();
}

/** `databases` are to come with the next read of `pageId` begun from now on. */
export function databasesAsked(pageId: string, databases: readonly string[]) {
  if (!databases.length) return;
  const waited = asked.get(pageId) ?? new Set<string>();
  for (const id of databases) waited.add(id);
  asked.set(pageId, waited);
  tell();
}

/** Those asked for on `pageId` as a read of it begins, which that read brings, or shows not to be there. */
export const databasesAskedOn = (pageId: string): readonly string[] => [...asked.get(pageId) ?? NONE];

/** A read of `pageId` came that began when `databases` were asked for; with none named, the page is left. */
export function databasesCame(pageId: string, databases?: readonly string[]) {
  const waited = asked.get(pageId);
  if (!waited || databases && !databases.length) return;
  for (const id of databases ?? [...waited]) waited.delete(id);
  if (!waited.size) asked.delete(pageId);
  tell();
}

const subscribe = (listener: () => void) => { listeners.add(listener); return () => { listeners.delete(listener); }; };

export const useDatabasesComing = () => useSyncExternalStore(subscribe, () => coming, () => NONE);
