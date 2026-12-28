// Offline on this device as the drive's and the office's screens see it:
// whether it is on, which files are here and which the person asked to be
// ("Available offline"), how far keeping them is, and whether the server is
// away. The drive's page keeps the files and says all of it
// (leafen-drive/drive-web/src/offline/offline.ts), a page of the office's those asked for
// (leafen-office/office-web/src/keepingAsked.ts); a screen that only shows it reads what
// is here (readOffline). Either asks for a file to be here, or no longer, the
// same way (ask), and the pages that keep the files are told, in this tab or
// another; and so is every page of what they keep (nowHere).
import { useSyncExternalStore } from "react";
import { canKeep, changedHere, changeList, letGoOf, madeHere, readList, type KeptList } from "./offlineKept";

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
  /** Those files, each with when it was last written in here, as the drive's page reads them. */
  unsent: Record<string, string>;
  /** The browser had no room for all of what belongs here, as it was last kept. */
  full: boolean;
};

let state: Offline = { possible: canKeep(), on: false, away: navigator.onLine === false, list: null, progress: null, waiting: 0, unsent: {}, full: false };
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
/** Whether a file here opens to read alone, though the person may change it (KeptFile.reads). */
export const onlyReadHere = (id: string): boolean => Boolean(state.list?.files.some((file) => file.id === id && file.reads));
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

/** Where the tabs of both apps tell each other that the files asked for changed, or (KEPT) those here. */
const KEPT = "kept";
const tabs = typeof BroadcastChannel === "undefined" ? null : new BroadcastChannel("leafen-offline-asked");
if (tabs) {
  tabs.onmessage = ({ data }: MessageEvent<unknown>) => {
    if (!state.on) return;
    void readList().then((list) => {
      if (!list || !state.on || list.owner !== state.list?.owner) return;
      setOffline({ list });
      if (data !== KEPT) heard();
    });
  };
}

/**
 * What is here as a page of this device keeps it, to this page and the others. The files asked for are the screen's own
 * to say: it hears of one as it is asked.
 */
export function nowHere(list: KeptList, progress: Progress | null): void {
  setOffline({ progress, list: { ...list, asked: state.list?.asked ?? list.asked } });
  tabs?.postMessage(KEPT);
}

/** How many files' being turned off is remembered: more than are ever here for having been used lately. */
const TURNED_OFF_MOST = 500;

/**
 * Asks for files to be here, or no longer, by name. One turned off goes at once, and stays away though it was used
 * lately, till it is asked for again; with something changed in it here, it goes once that is in the drive.
 */
export async function ask(ids: string[], here: boolean): Promise<void> {
  const waiting = here || !state.list ? [] : await changedHere(state.list.owner);
  const goes = here ? [] : ids.filter((id) => !waiting.includes(id));
  const list = await changeList((held) => {
    const others = (of: string[] = []) => of.filter((id) => !ids.includes(id));
    if (here) return { ...held, asked: [...others(held.asked), ...ids], turnedOff: others(held.turnedOff) };
    return {
      ...held, asked: others(held.asked), turnedOff: [...others(held.turnedOff), ...ids].slice(-TURNED_OFF_MOST),
      files: held.files.filter((file) => !goes.includes(file.id)),
    };
  });
  if (!list) return;
  await letGoOf(goes);
  setOffline({ list });
  heard();
  tabs?.postMessage("asked");
}
