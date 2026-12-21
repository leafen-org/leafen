import { compareGraphOrder, type GraphBlock } from "@/contentGraph";
import { newBlockPlaces, siblingPlace } from "@/components/editor/editorBlockIndex";
import { noteItemsSpliced } from "@/lib/rowsReplaced";

/**
 * A page's blocks as shown with those its changes named read in and those
 * gone taken out (a read of its changes that names its blocks, blocks=changed):
 * each block read goes right after the block the server has before it — the
 * block before it as the read gives it (afterId), or first among its parent's
 * blocks —, the blocks shown keep their order among themselves, and each
 * block read that reads as shown is kept as shown. The blocks of each parent
 * a block left or came to are told the block now before them (afterId), which
 * a whole read works out for every block and a block's write sends where its
 * view writes it (placedAsShown). Read whole, a paragraph another person added
 * to a page of 30,000 lines had every open copy of it read all its blocks
 * again, about 1 MB over 31 windows, and work each one out anew (2026-12-17).
 *
 * Not by their places: the places a page shows are its own once it changes
 * its lines here (a line made places its parent's blocks anew), and the
 * server places a line it is sent by the block before it, so its places and
 * these say nothing of each other's order — the five lines another person
 * changed while a line made here was on its way, placed by the server's
 * places, went to the end of a page of 30,000 lines here, and stayed there
 * until it was read again (2026-12-17). A block read keeps the server's place
 * where that falls between its neighbours here and takes one between them
 * where it doesn't, as a line made does; with no room between them, its
 * parent's blocks take places anew. A block read whose block before it is
 * neither shown nor read under its parent (graphBlocksUnplaced) goes last
 * among its parent's: its page is read whole instead where that can be told
 * before (changesReadWhole).
 */
export function graphBlocksSplicedIn(shown: readonly GraphBlock[], read: readonly GraphBlock[], gone: readonly string[]): GraphBlock[] {
  const fresh = new Map(read.map((block) => [block.id, block]));
  const left = takenAway(shown, gone, fresh);
  const was = new Map<string, GraphBlock>();
  // The parents a block left or came to: their blocks may stand after others now.
  const parents = new Set<string>();
  for (const block of shown) {
    if (!left.has(block.id) && !fresh.has(block.id)) continue;
    if (fresh.has(block.id)) was.set(block.id, block);
    parents.add(parentKey(block));
  }
  for (const block of fresh.values()) parents.add(parentKey(block));
  if (!parents.size) return shown as GraphBlock[];
  // Each such parent's blocks shown that stay, in the order they are shown.
  const kept = new Map<string, GraphBlock[]>();
  for (const block of shown) {
    const parent = parentKey(block);
    if (!parents.has(parent) || left.has(block.id) || fresh.has(block.id)) continue;
    const blocks = kept.get(parent);
    if (blocks) blocks.push(block); else kept.set(parent, [block]);
  }
  // The blocks read of each parent, by the block each goes after there ("" for none).
  const following = new Map<string, Map<string, GraphBlock>>(), readOf = new Map<string, GraphBlock[]>();
  for (const block of fresh.values()) {
    const placed = keptIfSame(was.get(block.id), block), parent = parentKey(block);
    const after = following.get(parent);
    if (after) after.set(block.afterId ?? "", placed); else following.set(parent, new Map([[block.afterId ?? "", placed]]));
    const blocks = readOf.get(parent);
    if (blocks) blocks.push(placed); else readOf.set(parent, [placed]);
  }
  const lists = new Map<string, GraphBlock[]>();
  for (const parent of parents) {
    const order: GraphBlock[] = [], taken = new Set<string>(), after = following.get(parent);
    const follow = (afterId: string) => {
      for (let next = after?.get(afterId); next && !taken.has(next.id); next = after?.get(next.id)) {
        order.push(next);
        taken.add(next.id);
      }
    };
    follow("");
    for (const block of (kept.get(parent) ?? []).sort(compareGraphOrder)) {
      order.push(block);
      follow(block.id);
    }
    const stray = (readOf.get(parent) ?? []).filter((block) => !taken.has(block.id)).sort(compareGraphOrder);
    for (const block of stray) taken.add(block.id);
    lists.set(parent, told(placedAlong([...order, ...stray], taken)));
  }
  // Each parent's blocks where its first block stood, those of a parent new here last.
  const next: GraphBlock[] = [], emitted = new Set<string>();
  for (const block of shown) {
    const parent = parentKey(block);
    if (!lists.has(parent)) next.push(block);
    else if (!emitted.has(parent)) {
      emitted.add(parent);
      next.push(...lists.get(parent)!);
    }
  }
  for (const [parent, blocks] of lists) if (!emitted.has(parent)) next.push(...blocks);
  if (next.length === shown.length && next.every((block, index) => block === shown[index])) return shown as GraphBlock[];
  // Said to be made from the blocks shown, the page's graph takes it without comparing every block again (keptGraph.ts).
  noteItemsSpliced(next, shown);
  return next;
}

/**
 * Whether a block read with a page's changes names a block before it
 * (afterId) that neither the blocks shown, past those gone, nor those read
 * hold under its parent: where it goes can't be told from the changes alone,
 * and the page is read whole.
 */
export function graphBlocksUnplaced(shown: readonly GraphBlock[], read: readonly GraphBlock[], gone: readonly string[]) {
  const fresh = new Map(read.map((block) => [block.id, block]));
  const asked = new Set(read.flatMap((block) => block.afterId && !fresh.has(block.afterId) ? [block.afterId] : []));
  const parents = new Map<string, string>();
  if (asked.size) {
    const left = takenAway(shown, gone, fresh);
    for (const block of shown) if (asked.has(block.id) && !left.has(block.id)) parents.set(block.id, parentKey(block));
  }
  return read.some((block) => {
    if (!block.afterId) return false;
    const before = fresh.get(block.afterId);
    return (before ? parentKey(before) : parents.get(block.afterId)) !== parentKey(block);
  });
}

/** The IDs gone, with the blocks under them that weren't read again (moved out from under them). */
function takenAway(shown: readonly GraphBlock[], gone: readonly string[], fresh: ReadonlyMap<string, GraphBlock>) {
  const left = new Set(gone);
  if (!left.size || !shown.some((block) => block.parentId && left.has(block.parentId) && !fresh.has(block.id))) return left;
  const children = new Map<string, GraphBlock[]>();
  for (const block of shown) {
    if (!block.parentId) continue;
    const siblings = children.get(block.parentId);
    if (siblings) siblings.push(block); else children.set(block.parentId, [block]);
  }
  const waiting = [...left];
  for (let id = waiting.pop(); id !== undefined; id = waiting.pop()) {
    for (const child of children.get(id) ?? []) {
      if (fresh.has(child.id) || left.has(child.id)) continue;
      left.add(child.id);
      waiting.push(child.id);
    }
  }
  return left;
}

/** A block read that reads the same as the one shown, as that one; its content kept when only its place changed. */
function keptIfSame(was: GraphBlock | undefined, read: GraphBlock) {
  if (!was) return read;
  if (JSON.stringify(was) === JSON.stringify(read)) return was;
  return read.content !== was.content && JSON.stringify(read.content) === JSON.stringify(was.content) ? { ...read, content: was.content } : read;
}

/**
 * A parent's blocks in their order with places rising along it: each block
 * shown keeps its place, each block read (`read`) the server's where it falls
 * between its neighbours, else a place between them; with no room there, or
 * places shown that don't rise, the parent's blocks take places anew.
 */
function placedAlong(order: readonly GraphBlock[], read: ReadonlySet<string>): GraphBlock[] {
  const placed: GraphBlock[] = [];
  for (let at = 0; at < order.length;) {
    const before = placed.at(-1);
    if (!read.has(order[at].id)) {
      if (before && compareGraphOrder(before, order[at]) >= 0) return placedAnew(order);
      placed.push(order[at]);
      at += 1;
      continue;
    }
    let end = at;
    while (end < order.length && read.has(order[end].id)) end += 1;
    const run = order.slice(at, end), after = order[end];
    if (rises(before, run, after)) placed.push(...run);
    else {
      const places = newBlockPlaces(before, after, run.length);
      if (!places) return placedAnew(order);
      run.forEach((block, index) => placed.push(block.position === places[index] ? block : { ...block, position: places[index] }));
    }
    at = end;
  }
  return placed;
}

/** Whether blocks in a row stand in rising places between the block before them and the one after (either missing). */
function rises(before: GraphBlock | undefined, run: readonly GraphBlock[], after: GraphBlock | undefined) {
  let last = before;
  for (const block of after ? [...run, after] : run) {
    if (last && compareGraphOrder(last, block) >= 0) return false;
    last = block;
  }
  return true;
}

/** A parent's blocks in their order, each with its place there taken anew, as a move gives them. */
function placedAnew(order: readonly GraphBlock[]) {
  return order.map((block, index) => {
    const position = siblingPlace(index, block.id);
    return block.position === position ? block : { ...block, position };
  });
}

/** A parent's blocks in their order, each told the block now before it. */
function told(order: readonly GraphBlock[]) {
  return order.map((block, index) => {
    const afterId = index > 0 ? order[index - 1].id : null;
    return block.afterId === afterId ? block : { ...block, afterId };
  });
}

function parentKey(block: GraphBlock) {
  return block.parentId ?? "";
}
