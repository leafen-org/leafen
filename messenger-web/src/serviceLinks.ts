// Links to the server's other services' things — a page, a database, a
// drive's file — in messages: each reader's card of one, as its service lets
// them (links.cards), read for many links at once and kept a minute.
import { useEffect, useState } from "react";

import { callMethod } from "./api";
import type { ServiceCard } from "./linksWire.generated";
import { listen } from "./liveBus";

// A link's card as links.cards answers it for the reader.
export type { ServiceCard };

// The most links of one message read for cards, as the server previews.
const MOST = 5;

/** A message's web links in order, each once, the first few: its rich
 * text's links, then those of its text. */
export function linksIn(text: string, blocks: unknown): string[] {
  const found: string[] = [];
  const add = (link: unknown) => {
    if (typeof link === "string" && /^https?:\/\//.test(link) && !found.includes(link) && found.length < MOST) found.push(link);
  };
  const walk = (node: unknown) => {
    if (Array.isArray(node)) return node.forEach(walk);
    if (!node || typeof node !== "object") return;
    const one = node as Record<string, unknown>;
    if (one.type === "link") add(one.url);
    if (one.elements) walk(one.elements);
  };
  walk(blocks);
  for (const match of text.matchAll(/<(https?:\/\/[^|>\s]+)(?:\|[^>]*)?>/g)) add(match[1]);
  return found;
}

// What was read of each link: its card, or null for one of no service's.
const known = new Map<string, { card: ServiceCard | null; at: number }>();
const KEEP_MS = 60_000;
const waiting = new Set<string>();
const listeners = new Set<() => void>();
let timer = 0;

function fresh(link: string) {
  const kept = known.get(link);
  return kept && Date.now() - kept.at < KEEP_MS;
}

/** Reads the links waiting, a hundred at a time. */
async function readWaiting() {
  timer = 0;
  const links = [...waiting].slice(0, 100);
  links.forEach((link) => waiting.delete(link));
  if (waiting.size > 0) timer = window.setTimeout(() => void readWaiting(), 0);
  const answer = await callMethod("links.cards", { links: JSON.stringify(links) });
  const cards = answer.ok ? answer.cards : null;
  // A read that failed tries again with the next.
  if (!cards) return;
  const at = Date.now();
  for (const link of links) known.set(link, { card: cards.find((card) => card.url === link) ?? null, at });
  listeners.forEach((listener) => listener());
}

/** A link's card, read with the others waiting (null: no service's, or
 *  not read within half a minute). */
export function cardOf(link: string): Promise<ServiceCard | null> {
  if (fresh(link)) return Promise.resolve(known.get(link)?.card ?? null);
  return new Promise((resolve) => {
    const done = (card: ServiceCard | null) => {
      listeners.delete(listener);
      window.clearTimeout(late);
      resolve(card);
    };
    const listener = () => fresh(link) && done(known.get(link)?.card ?? null);
    const late = window.setTimeout(() => done(null), 30_000);
    listeners.add(listener);
    waiting.add(link);
    if (!timer) timer = window.setTimeout(() => void readWaiting(), 40);
  });
}

/** Reads a link's card again, as access to it changed. */
export function readAgain(link: string) {
  known.delete(link);
  listeners.forEach((listener) => listener());
}

// Given access to what a link names — by whoever put it (links.share), or as a
// request of theirs was granted, which knows the thing by one address of
// several —, the reader's cards of what they couldn't open are read again
// where they show, then and there.
listen((event) => {
  if (event.type !== "link_access_given" || typeof event.link !== "string") return;
  for (const [link, { card }] of known) if (link === event.link || (card && !card.can_open)) known.delete(link);
  readAgain(event.link);
});

/** The cards of links, by link, for those that name a thing of the server's. */
export function useServiceCards(links: string[]): Record<string, ServiceCard> {
  const [, redraw] = useState(0);
  const key = links.join(" ");
  useEffect(() => {
    const listener = () => redraw((now) => now + 1);
    listeners.add(listener);
    return () => void listeners.delete(listener);
  }, []);
  useEffect(() => {
    const stale = links.filter((link) => !fresh(link) && !waiting.has(link));
    if (stale.length === 0) return;
    stale.forEach((link) => waiting.add(link));
    if (!timer) timer = window.setTimeout(() => void readWaiting(), 40);
  });
  const cards: Record<string, ServiceCard> = {};
  for (const link of key ? links : []) {
    const card = known.get(link)?.card;
    if (card) cards[link] = card;
  }
  return cards;
}
