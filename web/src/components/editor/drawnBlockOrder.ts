import type { ContentGraph, GraphBlock } from "@/contentGraph";
import { STRUCTURAL_BLOCK_TYPES } from "@/lib/blockSemantics";
import { drawnBlocks, type DrawnBlock } from "./blockOccurrences";

/** Blocks a selection walk takes, a column list among them: no columns or table rows. */
export const walkable = ({ block }: DrawnBlock) => block.type === "column_list" || !STRUCTURAL_BLOCK_TYPES.has(block.type as never);

/** Drawn blocks in order, with where each stands in it. */
export type DrawnSteps = {
  order: readonly DrawnBlock[];
  /** Each occurrence's index; the last, should one stand twice. */
  places: ReadonlyMap<string, number>;
  /** Each block's first index. */
  firsts: ReadonlyMap<string, number>;
};

/** The page as drawn (drawnBlocks), all of it and the blocks a walk takes, and the occurrence each is drawn in. */
export type DrawnOrder = {
  shown: DrawnSteps;
  walkable: DrawnSteps;
  /** Each occurrence's parent occurrence; the last, should one stand twice. */
  parents: ReadonlyMap<string, string | null>;
};

function steps(order: readonly DrawnBlock[]): DrawnSteps {
  const places = new Map<string, number>(), firsts = new Map<string, number>();
  order.forEach(({ at, block }, index) => {
    places.set(at, index);
    if (!firsts.has(block.id)) firsts.set(block.id, index);
  });
  return { order, places, firsts };
}

type Kept = {
  rootId: string | null; pageId: string; tabs: boolean; length: number;
  /** The tab each tabs block had open as it was drawn. */
  asked: ReadonlyMap<string, string | undefined>;
  order: DrawnOrder;
};
// A page's blocks are never changed in place once read (editorBlockIndex):
// its order as drawn is kept with them, a few ways — an editor's and those
// drawn inside it — until another tab is opened in one of its tabs blocks.
const kept = new WeakMap<readonly GraphBlock[], Kept[]>();
const KEPT_WAYS = 4;

/**
 * The page as drawn, read through once for each page as it stands and the
 * tabs open in it: read again at each ↑ or ↓, a page of 30,000 lines was
 * gone through whole at every key that moved its choice.
 */
export function drawnOrder(
  graph: ContentGraph, rootId: string | null, pageId: string, openTab?: (tabsAt: string) => string | undefined,
): DrawnOrder {
  const ways = kept.get(graph.blocks) ?? [];
  const found = ways.find((way) => way.rootId === rootId && way.pageId === pageId && way.tabs === !!openTab
    && way.length === graph.blocks.length && [...way.asked].every(([at, tab]) => openTab?.(at) === tab));
  if (found) return found.order;
  const asked = new Map<string, string | undefined>();
  const shown = drawnBlocks(graph, rootId, pageId, openTab && ((at) => {
    const tab = openTab(at);
    asked.set(at, tab);
    return tab;
  }));
  const order = { shown: steps(shown), walkable: steps(shown.filter(walkable)), parents: new Map(shown.map((entry) => [entry.at, entry.parent])) };
  ways.push({ rootId, pageId, tabs: !!openTab, length: graph.blocks.length, asked, order });
  if (ways.length > KEPT_WAYS) ways.shift();
  kept.set(graph.blocks, ways);
  return order;
}

/**
 * Drawn blocks chosen together, with where each was chosen: what a synced
 * copy draws goes with the copy when the copy is among them.
 */
export function chosenDrawn(drawn: readonly DrawnBlock[]) {
  // In reading order a copy's blocks follow it, named under it.
  const kept: DrawnBlock[] = [];
  let under = "";
  for (const entry of drawn) {
    if (under && entry.at.startsWith(under)) continue;
    kept.push(entry);
    under = `${entry.at}/`;
  }
  return { selection: new Set(kept.map(({ block }) => block.id)), places: new Map(kept.map(({ block, at }) => [block.id, at] as const)) };
}
