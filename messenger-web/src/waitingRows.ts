// The messages on their way that no box waits for any more — those a page
// left behind it or the server couldn't take then (leftSends.ts) — as rows:
// every screen that shows a conversation or a thread draws them at its end,
// beside those just sent from it (outgoing.ts).
import { useSyncExternalStore } from "react";

import type { ShownMessage } from "./Message";

/** A message on its way: the ID it has here, where it goes, and its row. */
export type Waiting = { client: string; channel: string; thread: string; broadcast: boolean; message: ShownMessage };

// Rows by what keeps them: those kept on this device, and those with files.
const kept: Record<"left" | "files", Waiting[]> = { left: [], files: [] };
let rows: Waiting[] = [];
const listeners = new Set<() => void>();
const subscribe = (heard: () => void) => {
  listeners.add(heard);
  return () => void listeners.delete(heard);
};

/** Puts the rows one of them keeps, as they are now. */
export function setWaitingRows(by: keyof typeof kept, next: Waiting[]) {
  if (next.length === 0 && kept[by].length === 0) return;
  kept[by] = next;
  rows = [...kept.left, ...kept.files];
  for (const one of next) held.delete(one.channel);
  for (const heard of listeners) heard();
}

export const useWaitingRows = (): Waiting[] => useSyncExternalStore(subscribe, () => rows);

// Conversations where one was just left to wait, until its row is here.
const held = new Map<string, number>();
const HELD_MS = 3_000;
export const holdBack = (channel: string) => void held.set(channel, Date.now());

/** Whether one still waits to go to a conversation: what is written there after it goes after it. */
export const goesFirst = (channel: string): boolean => Date.now() - (held.get(channel) ?? 0) < HELD_MS || kept.left.some((one) => one.channel === channel && one.message.left === "waits");
