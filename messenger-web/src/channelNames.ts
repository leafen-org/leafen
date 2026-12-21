// What the channels named in messages are called, by their IDs: the ones the
// workspace's reading brought, kept as they change; one it did not bring —
// made since, another workspace's — is asked for once as it comes up. One
// the reader may not see has no name here, and reads as Slack's private
// channel wherever it is named, never by its ID.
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

/** Keeps what the workspace's channels are called, as they are read and as
 * they change; one that is no longer the reader's to see loses its name. */
export function keepChannelNames(channels: Pick<RawChannel, "id" | "name">[]) {
  const now = new Set(channels.map((one) => one.id));
  const next: Record<string, string | null> = {};
  for (const id of here) if (!now.has(id)) next[id] = null;
  for (const one of channels) if (one.name) next[one.id] = one.name;
  here = now;
  put(next);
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
 * the message kept until its own is known, or Slack's private channel. */
export function channelWords(id: string, kept?: string): string {
  ask(id);
  const name = names[id] === undefined ? kept : names[id];
  return name ? `#${name}` : names[id] === null ? words()("privateChannelMark") : "#";
}
