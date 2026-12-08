import type { GraphBlock } from "@/contentGraph";

/**
 * A database page a template made shows Notion's "시작하기" band under its
 * views on the visit that made it (seen 2026-11-06, task tracker): the
 * template's example rows, which "샘플 페이지 삭제하기" sends to the trash, and
 * the tour Leafen knows for it.
 */
export type DatabaseStarterBand = { samples: string[]; tour?: string };

// The pages a template made its database on in this window, whose band shows
// until the page is left. Notion's goes as the page does, toured or not, ×
// or not: reloaded, opened again from the sidebar or in another tab while the
// first still showed it, the task tracker and the goals tracker showed none
// (seen 2026-12-07 in Chrome, four ways in two tabs); kept in the block, the
// band stayed on every open until ×.
const madeHere = new Set<string>();
const shown = new Map<string, number>();

/** Notes that a template is making its database on the page here, for its band to show on this visit. */
export function noteStarterBandMade(pageId: string) {
  madeHere.add(pageId);
}

/**
 * Holds the page's band while its database is shown; let go, the page was
 * left and its band goes with it. A hold taken again at once (React drawing
 * the database afresh) keeps it.
 */
export function holdStarterBand(pageId: string) {
  shown.set(pageId, (shown.get(pageId) ?? 0) + 1);
  return () => {
    const left = (shown.get(pageId) ?? 1) - 1;
    if (left > 0) {
      shown.set(pageId, left);
      return;
    }
    shown.delete(pageId);
    setTimeout(() => { if (!shown.has(pageId)) madeHere.delete(pageId); }, 0);
  };
}

/** The band a database block holds on the visit a template made it, or null (closed, left, or not a template's). */
export function databaseStarterBand(block: GraphBlock, pageId: string): DatabaseStarterBand | null {
  const band = block.content.starterBand;
  if (!madeHere.has(pageId) || !band || typeof band !== "object" || Array.isArray(band)) return null;
  const { samples, tour } = band as { samples?: unknown; tour?: unknown };
  return {
    samples: Array.isArray(samples) ? samples.filter((id): id is string => typeof id === "string" && id !== "") : [],
    ...(typeof tour === "string" && tour ? { tour } : {}),
  };
}
