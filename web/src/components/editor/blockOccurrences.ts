import type { ContentGraph, GraphBlock } from "@/contentGraph";
import { TOGGLE_BLOCK_TYPES } from "@/lib/blockSemantics";
import { parentChain } from "@/lib/parentChain";
import { editorBlockChildren } from "./editorBlockIndex";
import { syncedBlockSource } from "./syncedBlockModel";

/**
 * A synced copy whose original is on the same page draws the original's
 * blocks again inside it (nativeTiptapBlocks), so one block can stand on a
 * page twice. Each place it is drawn is an occurrence, named as the editor
 * names its node: the copies it is drawn in and its own id, "copy/block",
 * or its id alone where it stands itself.
 */
export type DrawnBlock = { block: GraphBlock; at: string; parent: string | null };

/** The block an occurrence draws. */
export function occurrenceBlockId(at: string) {
  return at.slice(at.lastIndexOf("/") + 1);
}

/** The original whose blocks this block, a synced copy on its original's page, draws inside it; null for any other block. */
export function syncedCopyDrawing(block: GraphBlock, pageId: string, blocks: readonly GraphBlock[]) {
  if (block.type !== "synced_block") return null;
  const source = syncedBlockSource(block, pageId, blocks);
  // One showing a whole page's body draws it with that page's editor (SyncedPageCopy), here none of it.
  return source.copy && !source.page && source.pageId === pageId ? source.blockId : null;
}

/**
 * How many blocks one inside another an editor draws, and how many a page's
 * synced copies add to it. Past them a block says what it holds in a line,
 * which opens it in a window of its own (InnerBlocks.tsx).
 *
 * Each block in another stands in some eleven more of the browser's boxes,
 * and a page of 200 list items one in the other ended its tab: past some
 * two thousand the browser has no room left to lay them out. Their lines
 * had gone off the page's side by the twentieth.
 *
 * Originals holding two copies each of the one before double at each: a page
 * of ten held its tab for 16 seconds, of twelve for more than 40. What the
 * page itself holds isn't counted.
 */
export const BLOCKS_DRAWN_DEEP = 32;
export const COPIED_BLOCKS_DRAWN = 4_000;

// What these hold is their own shape, drawn with them: a table's rows, a column list's columns, a tab block's tabs.
const DRAWN_WITH_WHAT_THEY_HOLD = new Set<string>(["table", "column_list", "tab"]);

/** The `projectionStatus` of a synced copy past what a page's copies may add, drawn without its blocks. */
export const COPY_NOT_DRAWN = "copy-not-drawn";

/** Whether a block's own are drawn in it, it being the `deep`th of the blocks one inside another there (1 at an editor's top). */
export function drawnInside(type: string, deep: number) {
  return deep < BLOCKS_DRAWN_DEEP || DRAWN_WITH_WHAT_THEY_HOLD.has(type);
}

/**
 * The blocks a page, or the block whose content an editor shows, draws, in
 * reading order with where each is drawn: without the children of closed
 * toggles, of templates and of buttons, and with a synced copy's original's
 * blocks inside the copy, as the editor draws them (nativeTiptapBlocks) —
 * none inside a copy of an original it is already inside, nor past what is
 * drawn (BLOCKS_DRAWN_DEEP, COPIED_BLOCKS_DRAWN).
 * Given the tab each tabs block has open (`openTab`, by where the tabs block
 * is drawn; its first tab where none is named), a tabs block draws its tabs'
 * names one after another, then the open tab's blocks alone, as its row of
 * tabs and its one panel stand; without it, each tab with its blocks.
 */
export function drawnBlocks(graph: ContentGraph, rootId: string | null, pageId: string,
  openTab?: (tabsAt: string) => string | undefined): DrawnBlock[] {
  const drawn: DrawnBlock[] = [];
  const sources: string[] = [];
  let copied = 0;
  const visit = (parentId: string | null, instance: string, parent: string | null, deep = 1) => {
    for (const block of editorBlockChildren(graph, parentId)) {
      const at = instance + block.id;
      drawn.push({ block, at, parent });
      if (instance) copied += 1;
      if (TOGGLE_BLOCK_TYPES.has(block.type as never) && block.content.collapsed === true) continue;
      if (block.type === "template" || block.type === "button" || !drawnInside(block.type, deep)) continue;
      if (block.type === "tab" && openTab) {
        const tabs = editorBlockChildren(graph, block.id);
        for (const tab of tabs) drawn.push({ block: tab, at: instance + tab.id, parent: at });
        const open = tabs.find(({ id }) => id === openTab(at)) ?? tabs[0];
        if (open && drawnInside(open.type, deep + 1)) visit(open.id, instance, instance + open.id, deep + 2);
        continue;
      }
      const original = pageId ? syncedCopyDrawing(block, pageId, graph.blocks) : null;
      const source = original ?? block.id;
      if (sources.includes(source) || original && copied >= COPIED_BLOCKS_DRAWN) continue;
      sources.push(source);
      visit(source, original ? `${at}/` : instance, at, deep + 1);
      sources.pop();
    }
  };
  visit(rootId, "", null);
  return drawn;
}

/**
 * Where the children of the block drawn at `at` are drawn, as the scope a
 * caret asks for there (focusEditable): in the copies `at` is drawn in, ""
 * where the block stands itself — or in `at` itself when the block is a
 * synced copy drawing its original's blocks again on their page
 * (drawsOriginal).
 */
export function childrenScope(at: string, drawsOriginal = false) {
  return drawsOriginal ? at : at.slice(0, Math.max(0, at.lastIndexOf("/")));
}

/** The occurrence an occurrence is drawn in: its parent's, or the copy that draws it; null at the top. */
export function occurrenceParent(at: string, byId: ReadonlyMap<string, GraphBlock>): string | null {
  const cut = at.lastIndexOf("/");
  const instance = cut < 0 ? "" : at.slice(0, cut + 1);
  const parentId = byId.get(at.slice(cut + 1))?.parentId ?? null;
  if (instance) {
    const copyAt = instance.slice(0, -1);
    const copy = byId.get(occurrenceBlockId(copyAt));
    if (copy && parentId === syncedBlockSource(copy, "").blockId) return copyAt;
  }
  return parentId === null ? null : instance + parentId;
}

/** Whether an occurrence is drawn inside another, however deep (lib/parentChain.ts). */
export function occurrenceInside(at: string, outer: string, byId: ReadonlyMap<string, GraphBlock>) {
  const climb = parentChain(at);
  for (let parent = occurrenceParent(at, byId); parent !== null && climb(parent); parent = occurrenceParent(parent, byId)) {
    if (parent === outer) return true;
  }
  return false;
}

// Where the blocks of a selection were chosen, for the blocks chosen in a
// synced copy that draws them again: the selection holds the blocks (both
// places show them chosen), and the walk from it — Shift+↑ to
// the block around, ↑ and ↓ — and the copy's frame go from where they were
// chosen. Kept by the selection itself, so a selection made anew forgets it.
const chosenPlaces = new WeakMap<ReadonlySet<string>, ReadonlyMap<string, string>>();

/** Notes where a selection's blocks were chosen (a block's occurrence, by its id); the selection returned. */
export function placeChoice<T extends ReadonlySet<string>>(selection: T, places: Iterable<readonly [string, string]> | undefined): T {
  const elsewhere = new Map<string, string>();
  for (const [id, at] of places ?? []) if (at !== id && selection.has(id) && occurrenceBlockId(at) === id) elsewhere.set(id, at);
  if (elsewhere.size) chosenPlaces.set(selection, elsewhere);
  return selection;
}

/** Where a chosen block was chosen: an occurrence in a synced copy, or its own id. */
export function chosenPlace(selection: ReadonlySet<string>, id: string) {
  return chosenPlaces.get(selection)?.get(id) ?? id;
}

const blocksByIdOf = new WeakMap<readonly GraphBlock[], ReadonlyMap<string, GraphBlock>>();

/**
 * A page's blocks by id, made once for each list of its blocks: a choice of
 * thousands, each looked up through every block, took seconds (2026-12-07:
 * 30,000 lines pasted and chosen, 2.9 s at half speed).
 */
export function blocksById(blocks: readonly GraphBlock[]): ReadonlyMap<string, GraphBlock> {
  let byId = blocksByIdOf.get(blocks);
  if (!byId) blocksByIdOf.set(blocks, byId = new Map(blocks.map(block => [block.id, block])));
  return byId;
}

/** A selection made from another, its blocks or some of them, keeps where they were chosen. */
export function keepChoicePlaces<T extends ReadonlySet<string>>(from: ReadonlySet<string>, to: T): T {
  const places = chosenPlaces.get(from);
  return places ? placeChoice(to, places) : to;
}

// Choices that leave a synced block chosen there unframed (chooseUnframed).
const unframedChoices = new WeakSet<ReadonlySet<string>>();

/**
 * A choice whose synced block, chosen itself, draws no frame and no toolbar:
 * the one a turn into a synced block leaves, by keys or by its menu's row,
 * the pointer moving after or not — while its handle or its toolbar's
 * buttons choosing it frame it.
 */
export function chooseUnframed<T extends ReadonlySet<string>>(selection: T): T {
  unframedChoices.add(selection);
  return selection;
}

/**
 * What a selection is to a synced block drawn at `frame`: "inside" when all
 * of it was chosen inside the block, as Escape from its text chooses its line
 * — the block then is being worked in, as while the caret is in it — "self"
 * when the block itself was chosen there, alone or with what is inside it,
 * and null otherwise (several blocks chosen with it, or none in it). It is
 * framed and shows its toolbar both ways, and its lines' handles for the
 * first.
 */
export function syncedFrameChoice(selection: ReadonlySet<string>, frame: string, byId: ReadonlyMap<string, GraphBlock>) {
  if (!selection.size) return null;
  const frameId = occurrenceBlockId(frame);
  let self = false;
  for (const id of selection) {
    const at = chosenPlace(selection, id);
    if (id === frameId && at === frame) self = true;
    else if (!occurrenceInside(at, frame, byId)) return null;
  }
  return !self ? "inside" : unframedChoices.has(selection) ? null : "self";
}
