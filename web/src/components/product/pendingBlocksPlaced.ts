import { compareGraphOrder, type ContentGraph, type GraphBlock } from "@/contentGraph";

/**
 * The places the overlay gives a parent's blocks once it put one among them
 * (pendingGraphOverlay.ts placeBlock): their order, numbered, as the editor
 * numbers them.
 */
export function placeAt(index: number, id: string) {
  return `a${String(index).padStart(8, "0")}:${id}`;
}

type Parent = string | null;
type Siblings = { head: string | null; tail: string | null };

/**
 * The page's blocks as the overlay lays the kept changes on, worked on in
 * place while a run of them only makes new blocks or writes ones already
 * there under the same parent — what a large paste kept here is. Laid on one
 * by one, each new block filtered and sorted its parent's blocks and gave
 * them all new places in a new graph: 30,000 lines pasted, their tab closed
 * and the page opened again, held the page's thread for minutes, the kept
 * changes not sent meanwhile (2026-12-07). Here a parent's blocks are put in
 * order once, a new block goes in after the one it names at once, and the
 * places they take in that order are written as the graph is read out
 * (`settled`): the same graph, block for block and place for place, as laid
 * on one by one.
 */
export function createPlacedBlocks() {
  let base: ContentGraph | null = null;
  let blocks: GraphBlock[] = [];
  const at = new Map<string, number>();
  let byParent: Map<Parent, GraphBlock[]> | null = null;
  const siblings = new Map<Parent, Siblings>();
  const next = new Map<string, string | null>();
  const holder = new Map<string, Parent>();
  // The parents a block was put among: theirs are numbered in their order as the graph is read out.
  const numbered = new Set<Parent>();

  const start = (graph: ContentGraph) => {
    if (base === graph) return;
    base = graph;
    blocks = graph.blocks.slice();
    at.clear();
    blocks.forEach(({ id }, index) => at.set(id, index));
    byParent = null;
    siblings.clear();
    next.clear();
    holder.clear();
    numbered.clear();
  };

  // A parent's blocks in their order, put in order the first time they are asked for.
  const orderOf = (parent: Parent): Siblings => {
    const known = siblings.get(parent);
    if (known) return known;
    if (!byParent) {
      byParent = new Map();
      for (const block of blocks) {
        const key = block.parentId ?? null;
        const held = byParent.get(key);
        if (held) held.push(block);
        else byParent.set(key, [block]);
      }
    }
    const sorted = (byParent.get(parent) ?? []).slice().sort(compareGraphOrder);
    const order: Siblings = { head: sorted[0]?.id ?? null, tail: sorted.at(-1)?.id ?? null };
    sorted.forEach(({ id }, index) => {
      next.set(id, sorted[index + 1]?.id ?? null);
      holder.set(id, parent);
    });
    siblings.set(parent, order);
    return order;
  };

  return {
    /** The block of `id` in the graph as laid on so far. */
    stored(graph: ContentGraph, id: string): GraphBlock | undefined {
      start(graph);
      const index = at.get(id);
      return index === undefined ? undefined : blocks[index];
    },
    /** The IDs of a parent's blocks, in their order. */
    siblingIds(graph: ContentGraph, parent: Parent): string[] {
      start(graph);
      const ids: string[] = [];
      for (let id = orderOf(parent).head; id !== null; id = next.get(id) ?? null) ids.push(id);
      return ids;
    },
    /** A block already there written again under the same parent, where it stands. */
    write(graph: ContentGraph, written: GraphBlock) {
      start(graph);
      blocks[at.get(written.id)!] = written;
    },
    /**
     * A new block among its parent's blocks right after `afterId`, first with
     * none, last when the block it names isn't among them.
     */
    placeNew(graph: ContentGraph, block: GraphBlock, afterId: string | null) {
      start(graph);
      const parent = block.parentId ?? null;
      const order = orderOf(parent);
      const after = afterId === null ? null : holder.get(afterId) === parent && afterId !== block.id ? afterId : order.tail;
      const following = after === null ? order.head : next.get(after) ?? null;
      next.set(block.id, following);
      holder.set(block.id, parent);
      if (after === null) order.head = block.id;
      else next.set(after, block.id);
      if (following === null) order.tail = block.id;
      at.set(block.id, blocks.length);
      blocks.push(block);
      numbered.add(parent);
    },
    /** The graph as laid on so far: `graph` with its blocks so, and each numbered parent's blocks in their places. */
    settled(graph: ContentGraph): ContentGraph {
      if (base !== graph) return graph;
      const places = new Map<string, string>();
      for (const parent of numbered) {
        let index = 0;
        for (let id = siblings.get(parent)!.head; id !== null; id = next.get(id) ?? null) places.set(id, placeAt(index++, id));
      }
      const laid = { ...graph, blocks: blocks.map((block) => {
        const position = places.get(block.id);
        return position === undefined ? block : { ...block, position };
      }) };
      base = null;
      return laid;
    },
  };
}
