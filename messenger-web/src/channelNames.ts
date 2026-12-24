// What the channels named in messages are called, by their IDs: the ones the
// workspace's reading brought, kept as they change; one it did not bring —
// made since, another workspace's — is asked for once as it comes up. One
// the reader may not see has no name here, and reads as a private channel
// wherever it is named, never by its ID.
import { useEffect, useSyncExternalStore } from "react";

import { callMethod } from "./api";
import type { RawChannel } from "./raw";
import { words } from "./words";

// null is one the server said isn't the reader's to see.
let names: Record<string, string | null> = {};
const asked = new Set<string>();
const heard = new Set<() => void>();

function put(next: Record<string, string | null>) {
  if (Object.entries(next).every(([id, name]) => names[id] === name)) return;
  names = { ...names, ...next };
  for (const tell of heard) tell();
}

// Those of the workspace's last reading, so one gone from it is known to be.
let here = new Set<string>();

// The private channels of the workspace's last reading: their names are
// marked with a lock wherever they show (channelMark.tsx).
let locked = new Set<string>();

/** Keeps what the workspace's channels are called and which are private, as
 * they are read and as they change; one that is no longer the reader's to
 * see loses its name. */
export function keepChannelNames(channels: Pick<RawChannel, "id" | "name" | "is_private" | "is_im" | "is_mpim">[]) {
  const now = new Set(channels.map((one) => one.id));
  const next: Record<string, string | null> = {};
  for (const id of here) if (!now.has(id)) next[id] = null;
  for (const one of channels) if (one.name) next[one.id] = one.name;
  here = now;
  const closed = new Set(channels.filter((one) => one.is_private && !one.is_im && !one.is_mpim).map((one) => one.id));
  if (closed.size !== locked.size || [...closed].some((id) => !locked.has(id))) {
    locked = closed;
    for (const tell of heard) tell();
  }
  put(next);
}

/** Whether a channel is private and what it is called, as the workspace's
 * last reading has them, where no hook runs (a window asking first). */
export const channelLockedNow = (id: string) => locked.has(id);
export const channelNameNow = (id: string): string | undefined => names[id] ?? undefined;

/** Whether a channel is private, drawn again as that changes: as the
 * workspace's reading has it, else as the caller knows it (one just made). */
export function useChannelLocked(id: string, known = false): boolean {
  const kept = useSyncExternalStore(hear, () => (here.has(id) ? locked.has(id) : undefined));
  return kept ?? known;
}

function ask(id: string) {
  if (asked.has(id) || names[id] !== undefined) return;
  asked.add(id);
  void callMethod("conversations.info", { channel: id }).then((answer) => {
    if (answer.ok) put({ [id]: answer.channel.name || null });
    else if (answer.error === "channel_not_found") put({ [id]: null });
    // Not read: asked again as it next comes up.
    else asked.delete(id);
  });
}

const hear = (tell: () => void) => (heard.add(tell), () => void heard.delete(tell));

/** Draws again as any of them changes. */
export const useChannelNames = () => useSyncExternalStore(hear, () => names);

/** What a channel is called: its name, null for one the reader doesn't see,
 * undefined until it is known. */
export function useChannelName(id: string): string | null | undefined {
  useEffect(() => ask(id), [id]);
  return useSyncExternalStore(hear, () => names[id]);
}

/** A channel as plain words name it, where no hook runs: "#name", the name
 * the message kept until its own is known, or a private channel. */
export function channelWords(id: string, kept?: string): string {
  ask(id);
  const name = names[id] === undefined ? kept : names[id];
  return name ? `#${name}` : names[id] === null ? words()("privateChannelMark") : "#";
}
