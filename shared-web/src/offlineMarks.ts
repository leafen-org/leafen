// Offline on this device as the drive's and the office's screens see it:
// whether it is on, which files are here and which the person asked to be
// ("Available offline"), how far keeping them is, and whether the server is
// away. The drive's page keeps the files and says all of it
// (drive-web/src/offline/offline.ts); a screen that only shows it reads what
// is here (readOffline). Either asks for a file to be here, or no longer, the
// same way (ask), and the drive's page that keeps the files is told, in this
// tab or another.
import { useSyncExternalStore } from "react";
import { canKeep, changeList, madeHere, readList, type KeptList } from "./offlineKept";

/** How far keeping is: files here of those to be here. */
export type Progress = { done: number; of: number };

export type Offline = {
  /** Whether this browser could keep files. */
  possible: boolean;
  on: boolean;
  /** The server doesn't answer. */
  away: boolean;
  list: KeptList | null;
  progress: Progress | null;
  /** How many files made or changed here wait for the server. */
  waiting: number;
};

let state: Offline = { possible: canKeep(), on: false, away: navigator.onLine === false, list: null, progress: null, waiting: 0 };
const listeners = new Set<() => void>();

export function setOffline(patch: Partial<Offline>): void {
  state = { ...state, ...patch };
  for (const listener of listeners) listener();
}
export const subscribeOffline = (listener: () => void) => (listeners.add(listener), () => void listeners.delete(listener));

export const useOffline = (): Offline => useSyncExternalStore(subscribeOffline, () => state);
export const offlineNow = (): Offline => state;

/** Whether a file opens without the server. */
export const isHere = (id: string): boolean => madeHere(id) || Boolean(state.list?.files.some((file) => file.id === id));
/** Whether the person asked for the file to be here by name. */
export const isAsked = (id: string): boolean => Boolean(state.list?.asked.includes(id));

/**
 * Reads what this device keeps for the person, for a screen that shows it
 * without keeping files itself: on only where what is kept is theirs.
 */
export async function readOffline(userId: string): Promise<void> {
  const list = userId ? await readList() : null;
  setOffline(list?.owner === userId ? { on: true, list } : { on: false, list: null });
}

const asking = new Set<() => void>();
/** Told when files were asked for, or no longer, in this tab or another: the page that keeps them looks again. */
export const onAsked = (listener: () => void): (() => void) => (asking.add(listener), () => void asking.delete(listener));
const heard = () => {
  for (const listener of asking) listener();
};

/** Where the tabs of both apps tell each other that the files asked for changed. */
const tabs = typeof BroadcastChannel === "undefined" ? null : new BroadcastChannel("leafen-offline-asked");
if (tabs) {
  tabs.onmessage = () => {
    if (!state.on) return;
    void readList().then((list) => {
      if (!list || !state.on || list.owner !== state.list?.owner) return;
      setOffline({ list });
      heard();
    });
  };
}

/** Asks for files to be here, or no longer, by name. */
export async function ask(ids: string[], here: boolean): Promise<void> {
  const list = await changeList((held) => ({
    ...held, asked: here ? [...new Set([...held.asked, ...ids])] : held.asked.filter((id) => !ids.includes(id)),
  }));
  if (!list) return;
  setOffline({ list });
  heard();
  tabs?.postMessage("asked");
}
