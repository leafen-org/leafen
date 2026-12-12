import { blockSpec, isBlockType } from "@/lib/blockSemantics";

/**
 * Whether the blocks in a block stay in it when one is taken a level out
 * (⇧Tab, Enter on an empty list line, ⌫ at a line's start): a structural
 * block's — a column's — and a tab's of a tab block (`holderType` is the
 * type of what holds the block), whose blocks stand as a page's do. Taken out
 * of a tab, a line went into the tab block and was a tab of its own, the
 * lines after it inside (Enter on a tab's empty last bullet,
 * ⌫ at a bullet's start).
 */
export function keepsItsBlocks(type: string, holderType: string | undefined) {
  return !isBlockType(type) || blockSpec(type).structural || holderType === "tab";
}
