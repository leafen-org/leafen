import { useSyncExternalStore } from "react";

import type { PageBlocksMoving } from "@/workspaceMembershipWire.generated";

// Blocks on their way between two pages, a long page's worth of them a minute
// and more, both held the while (lib/pageBusy.ts): how far each page's move or
// copy has come, for its bar to count as it counts a page's copy
// (lib/pageCopyProgress.ts), and whether one asked for in this tab is under
// way, which says so till it ends and that it has. One over within a moment
// says nothing at all.

const moving = new Map<string, PageBlocksMoving>();
const listeners = new Set<() => void>();
const changed = () => { for (const listener of listeners) listener(); };
const subscribe = (listener: () => void) => {
  listeners.add(listener);
  return () => { listeners.delete(listener); };
};

// Those asked for here, by the pages they go between, and the pages each counts on.
type AskedHere = { copying: boolean; pageIds: readonly string[]; counted: boolean };
const askedHere = new Set<AskedHere>();
const COUNTS_AFTER_MS = 2_500;
type MovedHere = { copying: boolean; lasted: number };
const movedListeners = new Set<(moved: MovedHere) => void>();

const countsHere = (pageId: string) => [...askedHere].some(({ counted, pageIds }) => counted && pageIds.includes(pageId));

function show(pageId: string, next: PageBlocksMoving | null) {
  const shown = moving.get(pageId);
  if (shown?.percent === next?.percent && shown?.copying === next?.copying && shown?.goingBack === next?.goingBack) return;
  if (next) moving.set(pageId, next);
  else moving.delete(pageId);
  changed();
}

/** What a held page's own read says of the blocks on their way to or from it; null once it is held no more, or shown no more. */
export function setBlocksMoving(pageId: string, next: PageBlocksMoving | null | undefined): void {
  if (next || !countsHere(pageId)) show(pageId, next ?? null);
}

/** How far the blocks on their way to or from the page have come; null where none are. */
export function useBlocksMoving(pageId: string | null | undefined): PageBlocksMoving | null {
  return useSyncExternalStore(subscribe, () => (pageId ? moving.get(pageId) ?? null : null), () => null);
}

/**
 * A move or copy of blocks asked for in this tab: `heard` as its job says how
 * far it has come, counted on both its pages once it has lasted a while, and
 * `ended` when it ends: `done`, the blocks are there.
 */
export function blocksMovingHere(copying: boolean, pageIds: readonly string[]) {
  const asked: AskedHere = { copying, pageIds: [...new Set(pageIds)], counted: false };
  const started = Date.now();
  askedHere.add(asked);
  changed();
  return {
    heard(percent: number, goingBack: boolean) {
      if (!asked.counted && Date.now() - started < COUNTS_AFTER_MS) return;
      asked.counted = true;
      for (const id of asked.pageIds) show(id, { percent, ...(copying ? { copying } : {}), ...(goingBack ? { goingBack } : {}) });
    },
    ended(done: boolean) {
      if (!askedHere.delete(asked)) return;
      for (const id of asked.pageIds) if (asked.counted && !countsHere(id)) show(id, null);
      changed();
      if (done) for (const heard of movedListeners) heard({ copying, lasted: Date.now() - started });
    },
  };
}

/** Hears each move or copy of blocks asked for in this tab once it is done, and how long it took; returns what stops it. */
export function hearBlocksMovedHere(listener: (moved: MovedHere) => void): () => void {
  movedListeners.add(listener);
  return () => { movedListeners.delete(listener); };
}

/** What is asked for here and under way: blocks moved, or only copied; null for none. */
export function useBlocksMovingHere(): "moving" | "copying" | null {
  return useSyncExternalStore(subscribe, () => {
    if (!askedHere.size) return null;
    return [...askedHere].some(({ copying }) => !copying) ? "moving" : "copying";
  }, () => null);
}
