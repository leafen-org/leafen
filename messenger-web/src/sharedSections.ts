// Sections of the sidebar others shared, as this reader is told of each
// (users.channelSections.shared): the channels they read, and how many others
// it holds. Read for many cards at once, and again as what the reader reads
// changes — a channel joined, left, made private or deleted.
import { useEffect, useState } from "react";

import { linkOrigin } from "@leafen/shared-web/serverOrigin";

import { callMethod } from "./api";
import { listen } from "./liveBus";
import type { SharedSection } from "./sectionsWire.generated";

export type { SharedSection };

/** A shared section's link. */
export const sharedSectionLink = (id: string) => `${linkOrigin()}/messenger/channel-section/${encodeURIComponent(id)}`;

/** The shared section a message's card is of. */
export function sharedSectionOf(attachments: unknown): string | undefined {
  const card = Array.isArray(attachments) ? (attachments as Record<string, unknown>[]).find((one) => typeof one?.shared_section === "string") : undefined;
  return card && String(card.shared_section);
}

const known = new Map<string, SharedSection | null>();
const stale = new Set<string>();
const waiting = new Set<string>();
const listeners = new Set<() => void>();
let timer = 0;

/** Reads those waiting, as many at a time as one call asks about. */
async function readWaiting() {
  timer = 0;
  const ids = [...waiting].slice(0, 50);
  ids.forEach((id) => waiting.delete(id));
  if (waiting.size > 0) timer = window.setTimeout(() => void readWaiting(), 0);
  const answer = await callMethod("users.channelSections.shared", { shared_section_ids: ids.join(",") });
  // quiet: one that couldn't be read is asked about again as its card next shows.
  if (!answer.ok) return;
  for (const id of ids) {
    known.set(id, answer.shared_sections.find((one) => one.shared_section_id === id) ?? null);
    stale.delete(id);
  }
  listeners.forEach((listener) => listener());
}

function ask(id: string) {
  if (waiting.has(id)) return;
  waiting.add(id);
  if (!timer) timer = window.setTimeout(() => void readWaiting(), 30);
}

// What changes which channels the reader reads, or what they are called.
const CHANGES = /^(channel|group)_(joined|left|archive|unarchive|deleted|rename|created|shared|unshared|convert_to_private|convert_to_public)$|^channel_sections_changed$/;
listen((event) => {
  if (known.size === 0 || !CHANGES.test(event.type)) return;
  for (const id of known.keys()) stale.add(id);
  listeners.forEach((listener) => listener());
});

/** A shared section as the reader is told of it now: null where there is none,
 * undefined until it is read. */
export function useSharedSection(id: string): SharedSection | null | undefined {
  const [, redraw] = useState(0);
  useEffect(() => {
    const listener = () => redraw((now) => now + 1);
    listeners.add(listener);
    return () => void listeners.delete(listener);
  }, []);
  useEffect(() => {
    if (id && (!known.has(id) || stale.has(id))) ask(id);
  });
  return known.get(id);
}

/** One read now, for a window opened on it: null where there is none, or it couldn't be read. */
export async function readShared(id: string): Promise<SharedSection | null> {
  const answer = await callMethod("users.channelSections.shared", { shared_section_ids: id });
  const read = answer.ok ? (answer.shared_sections[0] ?? null) : null;
  if (answer.ok) known.set(id, read);
  listeners.forEach((listener) => listener());
  return read;
}
