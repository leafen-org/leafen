import type { GraphBlock } from "@/contentGraph";
import { TOGGLE_BLOCK_TYPES } from "@/lib/blockSemantics";
import { heldBehindRow, openInnerBlocksAround } from "./innerBlockWindows";
import { openTogglesAround } from "./useBlockAnchorScroll";

/**
 * The closed toggles around a block, for what finds a block by its element:
 * a closed toggle's lines aren't drawn (closedToggleLines.ts), so a
 * discussion's card standing for the discussions they hide, and a link to
 * one, ask here which closed toggles hold its block, by the blocks of the
 * page's editor holding it, and have them opened.
 */
type Folds = { pageId: string; blocks(): readonly GraphBlock[]; open(blockId: string): boolean };

const editors = new Set<Folds>();
const blockListeners = new Set<() => void>();
// The blocks by ID, kept for the page's blocks as they were last read.
const indexes = new WeakMap<readonly GraphBlock[], ReadonlyMap<string, GraphBlock>>();

function indexOf(blocks: readonly GraphBlock[]) {
  let index = indexes.get(blocks);
  if (!index) indexes.set(blocks, index = new Map(blocks.map((block) => [block.id, block])));
  return index;
}

/** Keeps a page's editor's blocks for the questions below; returns how to stop. */
export function keepFolds(pageId: string, blocks: () => readonly GraphBlock[], open: (toggle: GraphBlock) => void) {
  const folds: Folds = { pageId, blocks, open: (blockId) => {
    const opened = openTogglesAround(blocks(), blockId, open);
    return openInnerBlocksAround(indexOf(blocks()), blockId) || opened;
  } };
  editors.add(folds);
  return () => { editors.delete(folds); };
}

/** Whether a page has a block, by the page's editor; null while none stands. */
export function pageHasBlock(pageId: string, blockId: string): boolean | null {
  let stands = false;
  for (const folds of editors) {
    if (folds.pageId !== pageId) continue;
    if (indexOf(folds.blocks()).has(blockId)) return true;
    stands = true;
  }
  return stands ? false : null;
}

/** Calls `listener` as a page's editor stands, or its blocks change. */
export function onPageBlocks(listener: () => void) {
  blockListeners.add(listener);
  return () => { blockListeners.delete(listener); };
}

/** Says a page's editor has other blocks than before. */
export function notePageBlocks() {
  for (const listener of [...blockListeners]) listener();
}

/** The closed toggles a block sits in, and the blocks holding it behind a row (innerBlockWindows.ts), outermost first: none when it sits in none, or no page's editor holds it. */
export function closedTogglesAroundBlock(blockId: string): string[] {
  for (const folds of editors) {
    const byId = indexOf(folds.blocks());
    if (!byId.has(blockId)) continue;
    const closed: string[] = [];
    const seen = new Set<string>();
    for (let parentId = byId.get(blockId)?.parentId; parentId && !seen.has(parentId); parentId = byId.get(parentId)?.parentId) {
      seen.add(parentId);
      const parent = byId.get(parentId);
      if (parent && (TOGGLE_BLOCK_TYPES.has(parent.type as never) && parent.content.collapsed === true || heldBehindRow(parent.id))) closed.unshift(parent.id);
    }
    return closed;
  }
  return [];
}

/** Opens the closed toggles a block sits in, and the window on it where it stands behind a row, in the page's editor holding it; whether there were any. */
export function openTogglesAroundBlock(blockId: string) {
  for (const folds of editors) if (indexOf(folds.blocks()).has(blockId)) return folds.open(blockId);
  return false;
}
