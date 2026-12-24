// What plays at the corner of the window: a sound or a video held there by its
// ⋮ or its button, or left playing in its message as the reader went elsewhere
// (Preferences › Audio & video). It goes on from where it was; let go of, its
// message takes it back where the corner had it.
import { useSyncExternalStore } from "react";

import type { ShownFile } from "./MessageFiles";

/** Where and how a sound or a video plays: at which second, how fast, muted, playing or not. */
export type Playing = { at: number; speed: number; quiet: boolean; on: boolean };
/** The message a file is in, which the corner leads back to. */
export type HeldFrom = { channel: string; ts: string; thread?: string };
export type Held = Playing & { file: ShownFile; from: HeldFrom; onOpen?: () => void };

let held: Held | null = null;
const listeners = new Set<() => void>();
const back = new Map<string, Playing>();

const set = (next: Held | null) => {
  held = next;
  for (const heard of listeners) heard();
};
const listen = (heard: () => void) => {
  listeners.add(heard);
  return () => void listeners.delete(heard);
};

/** How an element plays now. */
export const playingOf = (one: HTMLMediaElement): Playing => ({ at: one.currentTime, speed: one.playbackRate, quiet: one.muted, on: !one.paused });
/** Has an element play as another did. */
export function playAs(one: HTMLMediaElement, how: Playing) {
  one.currentTime = how.at;
  one.playbackRate = how.speed;
  one.muted = how.quiet;
  if (how.on) void one.play().catch(() => undefined);
}

/** What is at the corner now, null for nothing. */
export const useCorner = () => useSyncExternalStore(listen, () => held);
export const holdAtCorner = (next: Held) => set(next);
/** Lets go of it, its message having it as it played there last. */
export function letGoOfCorner(how?: Playing) {
  if (held && how) back.set(held.file.id, how);
  set(null);
}
/** How the corner last had a file, told once. */
export function backFromCorner(id: string): Playing | undefined {
  const how = back.get(id);
  back.delete(id);
  return how;
}
