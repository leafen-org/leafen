import { compareGraphOrder, type ContentGraph, type GraphBlock } from "@/contentGraph";

// Each graph's blocks by parent, in order, made once for its blocks (a
// graph's blocks are never changed in place once read; one pushed to while
// it is made is told by its length). Every block of a long page asked for its
// siblings, each time sorting the whole page's blocks (2026-10-16: a
// 3,000-block page spent half a second on it as it opened).
type ChildIndex = { length: number; byParent: Map<string | null, GraphBlock[]>; place: Map<string, number> };
const childIndexes = new WeakMap<readonly GraphBlock[], ChildIndex>();

function childIndex(graph: ContentGraph): ChildIndex {
  const known = childIndexes.get(graph.blocks);
  if (known && known.length === graph.blocks.length) return known;
  const byParent = new Map<string | null, GraphBlock[]>();
  for (const block of graph.blocks) {
    const siblings = byParent.get(block.parentId);
    if (siblings) siblings.push(block);
    else byParent.set(block.parentId, [block]);
  }
  const place = new Map<string, number>();
  for (const siblings of byParent.values()) {
    siblings.sort(compareGraphOrder);
    siblings.forEach((block, index) => place.set(block.id, index));
  }
  const index = { length: graph.blocks.length, byParent, place };
  childIndexes.set(graph.blocks, index);
  return index;
}

export function editorBlockChildren(graph: ContentGraph, parentId: string | null) {
  return [...(childIndex(graph).byParent.get(parentId) ?? [])];
}

// Each graph's blocks by ID, made once for its blocks as their parents' lists
// are. A block's woken handle looked each chosen block up through the whole
// page every time it drew, and its menu read the page's blocks once more for
// each to see whether a synced block may go there (2026-12-06: ⌘/ over the
// 30,000 lines ⌘A chose held the tab two minutes, its Escape five seconds).
// Each block's place in the graph's list is kept beside it, the first of an ID
// that stands twice, and whether one does.
type IdIndex = { length: number; byId: Map<string, GraphBlock>; at: Map<string, number>; repeated: boolean };
const idIndexes = new WeakMap<readonly GraphBlock[], IdIndex>();

function idIndex(graph: Pick<ContentGraph, "blocks">): IdIndex {
  let index = idIndexes.get(graph.blocks);
  if (!index || index.length !== graph.blocks.length) {
    const byId = new Map<string, GraphBlock>(), at = new Map<string, number>();
    let repeated = false;
    graph.blocks.forEach((block, place) => {
      if (byId.has(block.id)) repeated = true;
      else { byId.set(block.id, block); at.set(block.id, place); }
    });
    index = { length: graph.blocks.length, byId, at, repeated };
    idIndexes.set(graph.blocks, index);
  }
  return index;
}

/**
 * A graph's blocks by ID — the last of one that stands twice — and by
 * parent, in order, with each one's place among its siblings: not to be
 * changed.
 */
export function editorBlockLookups(blocks: readonly GraphBlock[]) {
  const graph = { blocks } as ContentGraph, { byParent: children, place } = childIndex(graph), { byId, repeated } = idIndex(graph);
  return { byId: repeated ? new Map(blocks.map((block) => [block.id, block])) : byId, children, place } as {
    byId: ReadonlyMap<string, GraphBlock>; children: ReadonlyMap<string | null, readonly GraphBlock[]>; place: ReadonlyMap<string, number>;
  };
}

/** The graph's block of this ID: the first of it, as a search through its blocks finds. */
export function editorBlockById(graph: Pick<ContentGraph, "blocks">, id: string): GraphBlock | undefined {
  return idIndex(graph).byId.get(id);
}

/**
 * Where the graph's list holds each block, by ID; null when an ID stands in
 * it twice, which only a walk through the whole list reads as it stands.
 */
export function editorBlockListPlaces(graph: Pick<ContentGraph, "blocks">): ReadonlyMap<string, number> | null {
  const index = idIndex(graph);
  return index.repeated ? null : index.at;
}

/** The block's place among its parent's blocks, as they are drawn in order; undefined for none. */
export function editorBlockSiblingPlace(graph: ContentGraph, id: string): number | undefined {
  return childIndex(graph).place.get(id);
}

/** The block before this one and the one after it among its siblings, and its first child. */
export function editorBlockNeighbors(graph: ContentGraph, block: GraphBlock) {
  const index = childIndex(graph);
  const place = index.place.get(block.id);
  return {
    previous: place === undefined ? undefined : index.byParent.get(block.parentId)?.[place - 1],
    next: place === undefined ? undefined : index.byParent.get(block.parentId)?.[place + 1],
    firstChild: index.byParent.get(block.id)?.[0],
  };
}

/**
 * These blocks and every block inside them, level by level, each parent's
 * blocks in the graph's order. The graph is read once, by parent: walking the
 * whole page again for every block inside took a toggle of 30,000 lines a
 * minute (2026-12-06, its "옮기기" froze the tab).
 */
export function editorDescendantIds(graph: ContentGraph, roots: readonly string[]) {
  const selected = new Set(roots);
  if (!roots.length) return selected;
  const byParent = new Map<string, GraphBlock[]>();
  for (const block of graph.blocks) {
    if (!block.parentId) continue;
    const siblings = byParent.get(block.parentId);
    if (siblings) siblings.push(block);
    else byParent.set(block.parentId, [block]);
  }
  const queue = [...roots];
  for (let at = 0; at < queue.length; at += 1) {
    for (const child of byParent.get(queue[at]!) ?? []) {
      if (selected.has(child.id)) continue;
      selected.add(child.id);
      queue.push(child.id);
    }
  }
  return selected;
}

// The characters a place made here is written in (printable, no space: the
// server trims a place's spaces), and the most a place may run to.
const LOWEST = 0x21, HIGHEST = 0x7e, LONGEST_PLACE = 200;

/**
 * A place that sorts after `low` ("" for none) and before `high` (null for
 * none), code unit by code unit as places sort; null when none is short
 * enough. Places made one after another before the same block grow by one
 * character in every ninety or so.
 */
function placeBetween(low: string, high: string | null): string | null {
  let at = 0;
  while (high !== null && at < low.length && at < high.length && low.charCodeAt(at) === high.charCodeAt(at)) at += 1;
  if (at >= LONGEST_PLACE) return null;
  const below = at < low.length ? low.charCodeAt(at) : LOWEST - 1;
  const above = high === null ? HIGHEST + 1 : at < high.length ? high.charCodeAt(at) : -1;
  if (above <= below) return null;
  // Room at this character: just above the low one when nothing bounds it
  // above (places made one after another), else midway (room left on both
  // sides, for a block made again right after the same one).
  const from = Math.max(below, LOWEST - 1), to = Math.min(above, HIGHEST + 1);
  if (to - from >= 2) return low.slice(0, at) + String.fromCharCode(high === null && at < low.length ? from + 1 : Math.floor((from + to) / 2));
  // None: keep the low character and go on past the rest of the low place.
  if (at >= low.length || below < LOWEST - 1) return null;
  const rest = placeBetween(low.slice(at + 1), null);
  return rest === null ? null : low.slice(0, at + 1) + rest;
}

/**
 * A new block's place between the sibling before it and the one after it
 * (either missing), leaving theirs as they are; null when their places leave
 * none between them.
 */
export function newBlockPlace(before: GraphBlock | undefined, after: GraphBlock | undefined) {
  return newBlockPlaces(before, after, 1)?.[0] ?? null;
}

/**
 * Places for new blocks one after another between two siblings (either
 * missing), theirs left as they are; null when theirs leave no room for all.
 * A place made between a block and the one after it grows by a character in
 * every ninety or so, however often it is made again after the last one.
 */
export function newBlockPlaces(before: GraphBlock | undefined, after: GraphBlock | undefined, count: number) {
  if (before && after && before.position >= after.position) return null;
  const places: string[] = [];
  for (let low = before?.position ?? ""; places.length < count;) {
    const place = placeBetween(low, after?.position ?? null);
    if (place === null || place.length > LONGEST_PLACE) return null;
    places.push(place);
    low = place;
  }
  return places;
}

/** The place of a parent's `index`th block when its blocks take places anew, as a move gives them. */
export function siblingPlace(index: number, id: string) {
  return `a${String(index).padStart(8, "0")}:${id}`;
}

/** A parent's children in order, not to be changed. */
export function editorBlockChildrenNow(graph: ContentGraph, parentId: string | null): readonly GraphBlock[] {
  return childIndex(graph).byParent.get(parentId) ?? [];
}

/**
 * A block a view hands back to be written, in the place the graph has it:
 * a view keeps the block it was drawn with while only its place changes (a
 * line made renumbers the places through the page, useNativeTiptapNode),
 * and its content is written where the block stands now.
 */
export function placedAsShown(graph: ContentGraph, block: GraphBlock): GraphBlock {
  const live = graph.blocks.find(candidate => candidate.id === block.id);
  return live && (live.parentId !== block.parentId || live.afterId !== block.afterId || live.position !== block.position)
    ? { ...block, parentId: live.parentId, afterId: live.afterId, position: live.position } : block;
}
