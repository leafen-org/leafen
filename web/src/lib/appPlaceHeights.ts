import { keepFirst, keptFirst } from "../../../shared-web/src/keptFirst";
import { loadSession } from "./authSessionStore";

// How tall each app's block in a page was last drawn for this person here, by
// the width it had: an app says its own height only once it has drawn, and a
// block opened at the height its package names for all of them moved what is
// under it down and up again at every opening. Kept as the other first
// pictures are (shared-web keptFirst.ts): this account's alone, gone with its
// sign-in, and the app's own word always taken over it. A block's ID and two
// lengths, nothing of what the app drew.

type Heights = Record<string, [width: number, height: number][]>;

/** The blocks kept, the one drawn last at the end, and the widths of each, the newest first. */
const MOST_BLOCKS = 300;
const MOST_WIDTHS = 3;
// An app that follows its content says its height many times a second: written down once it rests.
const REST_MS = 300;

const isPair = (pair: unknown): pair is [number, number] => Array.isArray(pair) && pair.length === 2 && pair.every((each) => Number.isFinite(each) && each > 0);

function read(userId: string): Heights {
  try {
    const kept = JSON.parse(keptFirst("appPlaces", userId) ?? "{}") as Heights;
    return Object.fromEntries(Object.entries(kept).filter(([, pairs]) => Array.isArray(pairs) && pairs.every(isPair)));
  } catch {
    return {};
  }
}

// Said since the last writing down, by account and block.
const said = new Map<string, { userId: string; blockId: string; width: number; height: number }>();
let timer = 0;

function writeDown(): void {
  window.clearTimeout(timer);
  timer = 0;
  const now = [...said.values()];
  said.clear();
  for (const userId of new Set(now.map((each) => each.userId))) {
    // Signed out meanwhile, nothing of theirs is written here again.
    if (loadSession()?.user.id !== userId) continue;
    const heights = read(userId);
    for (const { blockId, width, height } of now.filter((each) => each.userId === userId)) {
      const others = (heights[blockId] ?? []).filter(([each]) => each !== width);
      delete heights[blockId];
      heights[blockId] = [[width, height], ...others].slice(0, MOST_WIDTHS) as Heights[string];
    }
    keepFirst("appPlaces", userId, JSON.stringify(Object.fromEntries(Object.entries(heights).slice(-MOST_BLOCKS))));
  }
}

/** The height an app's block was last drawn at here, at the width it has now or the nearest one kept; 0 where none is. */
export function keptPlaceHeight(userId: string, blockId: string, width: number): number {
  const unwritten = said.get(`${userId}/${blockId}`);
  const pairs = [...(unwritten ? [[unwritten.width, unwritten.height] as const] : []), ...(read(userId)[blockId] ?? [])];
  return pairs.reduce<readonly [number, number] | null>((best, pair) => (!best || Math.abs(pair[0] - width) < Math.abs(best[0] - width) ? pair : best), null)?.[1] ?? 0;
}

/** Keeps the height an app's block said it has, at its width. */
export function keepPlaceHeight(userId: string, blockId: string, width: number, height: number): void {
  if (!userId || !(width > 0) || !(height > 0)) return;
  said.set(`${userId}/${blockId}`, { userId, blockId, width: Math.round(width), height: Math.round(height) });
  if (!timer) {
    timer = window.setTimeout(writeDown, REST_MS);
    window.addEventListener("pagehide", writeDown, { once: true });
  }
}
