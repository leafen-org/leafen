// Messages by their links: which a text names, and each as its reader reads it
// where it is now — whose it is, where, what it says; or that there is none
// for them, one they may not read and one that is gone alike —, read for many
// links at once (chat.infos), kept a minute and read again as it changes.
// Nothing of a message is kept with its link.
import { useEffect, useState } from "react";

import { ownAddress } from "./address";
import { callMethod } from "./api";
import type { ChatInfo } from "./chatWire.generated";
import { listen } from "./liveBus";
import type { SharedOriginal } from "./Message";
import { shownOf, type RawMessage } from "./raw";
import { linksIn } from "./serviceLinks";

export type MessageAt = { key: string; channel: string; ts: string; url: string };

/** The message a link names, null for a link to anything else. */
export function messageAt(url: string): MessageAt | null {
  const at = ownAddress(url);
  return at.kind === "message" ? { key: `${at.channel} ${at.ts}`, channel: at.channel, ts: at.ts, url } : null;
}

/** The links in rich text whose card their writer took away (card: false). */
function cardless(blocks: unknown, found = new Set<string>()): Set<string> {
  if (Array.isArray(blocks)) blocks.forEach((one) => cardless(one, found));
  else if (blocks && typeof blocks === "object") {
    const { type, url, card, elements } = blocks as { type?: string; url?: string; card?: boolean; elements?: unknown };
    if (type === "link" && url && card === false) found.add(url);
    cardless(elements, found);
  }
  return found;
}

/** The messages a message links to that have a card under it, each once. */
export function messagesIn(text: string, blocks: unknown): MessageAt[] {
  const without = cardless(blocks), found: MessageAt[] = [];
  for (const url of linksIn(text, blocks)) {
    const at = without.has(url) ? null : messageAt(url);
    if (at && !found.some((one) => one.key === at.key)) found.push(at);
  }
  return found;
}

// What was read of each message, and when.
const known = new Map<string, { info: ChatInfo; at: number }>();
const KEEP_MS = 60_000;
const waiting = new Map<string, MessageAt>();
const listeners = new Set<() => void>();
let timer = 0;
// A server from before has no such call: its links stay links.
let none = false;

const fresh = (key: string) => Date.now() - (known.get(key)?.at ?? 0) < KEEP_MS;

async function readWaiting() {
  timer = 0;
  const asked = [...waiting.values()].slice(0, 100);
  asked.forEach((one) => waiting.delete(one.key));
  if (waiting.size > 0) timer = window.setTimeout(() => void readWaiting(), 0);
  const answer = await callMethod("chat.infos", { messages: JSON.stringify(asked.map(({ channel, ts }) => ({ channel, ts }))) });
  if (!answer.ok) return void (none ||= answer.error === "unknown_method");
  const at = Date.now();
  for (const info of answer.messages) known.set(`${info.channel} ${info.ts}`, { info, at });
  listeners.forEach((listener) => listener());
}

function ask(at: MessageAt) {
  if (none || fresh(at.key) || waiting.has(at.key)) return;
  waiting.set(at.key, at);
  if (!timer) timer = window.setTimeout(() => void readWaiting(), 20);
}

// Edited, or gone: read again where it shows, then and there.
listen((event) => {
  if (event.type !== "message" || (event.subtype !== "message_changed" && event.subtype !== "message_deleted")) return;
  const { channel, message, deleted_ts } = event as { channel?: string; message?: { ts?: string }; deleted_ts?: string };
  const kept = known.get(`${channel} ${message?.ts ?? deleted_ts}`);
  if (!kept) return;
  kept.at = 0;
  listeners.forEach((listener) => listener());
});

/** Messages linked to, by their keys: as a forwarded one is shown, null where
 * there is none for the reader, none yet for one still being read. */
export function useLinkedMessages(links: MessageAt[], names: Record<string, string>): Record<string, SharedOriginal | null> {
  const [, redraw] = useState(0);
  useEffect(() => {
    const listener = () => redraw((now) => now + 1);
    listeners.add(listener);
    return () => void listeners.delete(listener);
  }, []);
  useEffect(() => links.forEach(ask));
  return Object.fromEntries(links.flatMap(({ key }) => {
    const kept = known.get(key);
    return kept ? [[key, linked(kept.info, names)]] : [];
  }));
}

function linked(info: ChatInfo, names: Record<string, string>): SharedOriginal | null {
  if (!info.message) return null;
  const shown = shownOf(info.message as RawMessage, names);
  return {
    channelID: info.channel, channelName: info.channel_name, ts: info.ts, author: shown.user, authorName: shown.name,
    text: shown.text, blocks: shown.blocks, private: Boolean(info.is_private), files: shown.files, carried: shown.shared,
  };
}
