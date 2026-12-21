import { Fragment, type Node } from "@tiptap/pm/model";
import { AllSelection, Selection, type Transaction } from "@tiptap/pm/state";

function nodeId(node: Node) {
  return typeof node.attrs.id === "string" ? node.attrs.id : null;
}

// A block found by its ID, the walk stopping there; a block's own text holds
// no blocks (2026-10-16: the walk went on past the block found, and the
// reconciler looked each block up several times, so a 3,000-block page took
// seconds to open).
function findBlock(doc: Node, id: string) {
  const search = (node: Node, start: number): { node: Node; position: number } | null => {
    let position = start;
    for (let index = 0; index < node.childCount; index += 1) {
      const child = node.child(index);
      if (nodeId(child) === id) return { node: child, position };
      if (!child.isTextblock && child.childCount > 0) {
        const inner = search(child, position + 1);
        if (inner) return inner;
      }
      position += child.nodeSize;
    }
    return null;
  };
  return search(doc, 0);
}

function groupOf(doc: Node, parentId: string | null, parentPosition?: number) {
  if (parentId === null) {
    return { node: doc, position: -1 };
  }
  const parent = parentPosition === undefined ? findBlock(doc, parentId)
    : { node: doc.nodeAt(parentPosition)!, position: parentPosition };
  if (!parent) throw new Error("Native projection parent disappeared.");
  let offset = 0;
  for (let index = 0; index < parent.node.childCount; index += 1) {
    const node = parent.node.child(index);
    if (node.type.name === "nativeChildren") return { node, position: parent.position + 1 + offset };
    offset += node.nodeSize;
  }
  return null;
}

function childPosition(group: { node: Node; position: number }, index: number) {
  let position = group.position + 1;
  for (let child = 0; child < index; child += 1) position += group.node.child(child).nodeSize;
  return position;
}

const sameAttrs = (a: Node, b: Node) => JSON.stringify(a.attrs) === JSON.stringify(b.attrs);

function patchContent(tr: Transaction, position: number, current: Node, wanted: Node) {
  if (current.type === wanted.type && current.type.name === "nativeTableCells") {
    const count = Math.min(current.childCount, wanted.childCount);
    let offset = 0;
    for (let index = 0; index < count; index += 1) {
      const latest = tr.doc.nodeAt(position)!;
      patchContent(tr, position + 1 + offset, latest.child(index), wanted.child(index));
      offset += wanted.child(index).nodeSize;
    }
    const latest = tr.doc.nodeAt(position)!;
    if (latest.childCount > count) tr.delete(position + 1 + offset, position + latest.nodeSize - 1);
    if (wanted.childCount > count) tr.insert(position + 1 + offset, wanted.content.cut(offset));
    return;
  }
  if (current.type !== wanted.type || !current.isTextblock || !wanted.isTextblock) {
    if (!current.eq(wanted)) tr.replaceWith(position, position + current.nodeSize, wanted);
    return;
  }
  if (!sameAttrs(current, wanted)) tr.setNodeMarkup(position, wanted.type, wanted.attrs, wanted.marks);
  const start = current.content.findDiffStart(wanted.content);
  if (start === null) return;
  const end = current.content.findDiffEnd(wanted.content)!;
  const overlap = start - Math.min(end.a, end.b);
  if (overlap > 0) { end.a += overlap; end.b += overlap; }
  tr.replaceWith(position + 1 + start, position + 1 + end.a, wanted.content.cut(start, end.b));
}

// A block's start stays while its own content changes.
function patchBlock(tr: Transaction, id: string, wanted: Node, at: number) {
  const block = () => ({ node: tr.doc.nodeAt(at)!, position: at });
  let current = block();
  if (current.node.type !== wanted.type || wanted.type.name !== "nativeBlock") {
    if (!current.node.eq(wanted)) tr.replaceWith(current.position, current.position + current.node.nodeSize, wanted);
    return;
  }
  if (!sameAttrs(current.node, wanted)) tr.setNodeMarkup(current.position, wanted.type, wanted.attrs, wanted.marks);
  patchContent(tr, current.position + 1, current.node.firstChild!, wanted.firstChild!);
  current = block();
  const childNamed = (node: Node, name: string) => {
    let child: { node: Node; offset: number } | null = null;
    node.forEach((item, offset) => { if (item.type.name === name) child = { node: item, offset }; });
    return child as { node: Node; offset: number } | null;
  };
  const wantedCaption = childNamed(wanted, "nativeCaption"), existingCaption = childNamed(current.node, "nativeCaption");
  if (wantedCaption && existingCaption) patchContent(tr, current.position + 1 + existingCaption.offset, existingCaption.node, wantedCaption.node);
  else if (wantedCaption) tr.insert(current.position + 1 + current.node.firstChild!.nodeSize, wantedCaption.node);
  else if (existingCaption) tr.delete(current.position + 1 + existingCaption.offset, current.position + 1 + existingCaption.offset + existingCaption.node.nodeSize);
  current = block();
  const wantedGroup = childNamed(wanted, "nativeChildren")?.node ?? null;
  const existingGroup = groupOf(tr.doc, id, at);
  if (!wantedGroup) {
    if (!existingGroup) return;
    // What it let go may be wanted after it (a toggle turned into code): new to the page then, so a run of them goes in as
    // one step — looked for through the page and put in each by itself, 3,000 lines took most of a second (2026-12-13).
    const out = takenOut(tr);
    existingGroup.node.descendants((node) => { const inner = nodeId(node); if (inner) out.add(inner); return !node.isTextblock; });
    tr.delete(existingGroup.position, existingGroup.position + existingGroup.node.nodeSize);
    return;
  }
  if (!existingGroup) tr.insert(current.position + current.node.nodeSize - 1, wantedGroup.type.create(null, wantedGroup.content));
  reconcileGroup(tr, id, Array.from({ length: wantedGroup.childCount }, (_, index) => wantedGroup.child(index)));
}

// The IDs of the blocks a page held as its projection began, read once a block isn't where it was.
const heldIds = new WeakMap<Node, Set<string>>();

function heldAtStart(doc: Node) {
  let ids = heldIds.get(doc);
  if (!ids) {
    const found = ids = new Set<string>();
    doc.descendants(node => { const id = nodeId(node); if (id) found.add(id); return !node.isTextblock; });
    heldIds.set(doc, found);
  }
  return ids;
}

// The blocks a projection took out of the page as it went (takeOutOfPlace),
// which it puts in again as wanted ones.
const takenOutBy = new WeakMap<Transaction, Set<string>>();

function takenOut(tr: Transaction) {
  let ids = takenOutBy.get(tr);
  if (!ids) takenOutBy.set(tr, ids = new Set());
  return ids;
}

// Where the run of wanted blocks from `index` that the page doesn't hold ends
// (`index` when that block is one it holds): new to it, or taken out on the way.
function newRun(tr: Transaction, wanted: readonly Node[], index: number) {
  const held = heldAtStart(tr.before), out = takenOutBy.get(tr), run = new Set<string>();
  let end = index;
  for (; end < wanted.length; end += 1) {
    const id = nodeId(wanted[end]);
    if (!id || (held.has(id) && !out?.has(id)) || run.has(id)) break;
    run.add(id);
  }
  return end;
}

// Which of `places` (-1 for none) to keep: the longest run, in their order,
// of places that only grow.
function longestInOrder(places: readonly number[]) {
  const tails: number[] = [], before = new Array<number>(places.length).fill(-1);
  places.forEach((place, index) => {
    if (place < 0) return;
    let low = 0, high = tails.length;
    while (low < high) { const middle = (low + high) >> 1; if (places[tails[middle]] < place) low = middle + 1; else high = middle; }
    if (low > 0) before[index] = tails[low - 1];
    tails[low] = index;
  });
  const keep = new Array<boolean>(places.length).fill(false);
  for (let index = tails.length ? tails[tails.length - 1] : -1; index >= 0; index = before[index]) keep[index] = true;
  return keep;
}

/**
 * A group's blocks that aren't where the wanted order keeps them — gone from
 * the page, moved out of the group, or moved past the blocks around them —
 * go out first, a run of them as one step, the most blocks that stand in
 * the wanted order staying put; the reconciling then puts in what is wanted
 * where it isn't. Brought each to its place in turn, every block after one
 * gone moved up a step of its own, each step copying the page: 10,000 lines
 * someone else deleted, read as the change came, held the page 18.8 s at
 * CPU ×2 (2026-12-12). A child group keeps one block, which the reconciling
 * takes out once what is wanted is in: such a group is never empty.
 */
function takeOutOfPlace(tr: Transaction, parentId: string | null, parentPosition: number | undefined, wanted: readonly Node[]) {
  const group = groupOf(tr.doc, parentId, parentPosition);
  if (!group) return;
  const count = group.node.childCount;
  let same = 0;
  while (same < count && same < wanted.length && nodeId(group.node.child(same)) === nodeId(wanted[same])) same += 1;
  if (same === count) return;
  // What the two end with alike stays too: only the blocks between are looked at, a few of a long page's.
  let last = count, wantedEnd = wanted.length;
  while (last > same && wantedEnd > same && nodeId(group.node.child(last - 1)) === nodeId(wanted[wantedEnd - 1])) { last -= 1; wantedEnd -= 1; }
  if (last === same) return;
  const wantedAt = new Map<string, number>();
  for (let index = same; index < wantedEnd; index += 1) { const id = nodeId(wanted[index]); if (id !== null && !wantedAt.has(id)) wantedAt.set(id, index); }
  const ids = Array.from({ length: last - same }, (_, index) => nodeId(group.node.child(same + index)));
  const keep = longestInOrder(ids.map((id) => (id === null ? undefined : wantedAt.get(id)) ?? -1));
  if (parentId !== null && ids.length === count && !keep.includes(true)) keep[0] = true;
  const starts = [childPosition(group, same)];
  for (let index = 0; index < ids.length; index += 1) starts.push(starts[index] + group.node.child(same + index).nodeSize);
  const out = takenOut(tr);
  // From the group's end back, so the places of the blocks before stay put.
  for (let end = ids.length - 1; end >= 0; end -= 1) {
    if (keep[end]) continue;
    let start = end;
    while (start > 0 && !keep[start - 1]) start -= 1;
    for (let index = start; index <= end; index += 1) { const id = ids[index]; if (id) out.add(id); }
    tr.delete(starts[start], starts[end + 1]);
    end = start;
  }
}

// More blocks than this changed where they stand go in as one step
// (patchedInPlace).
const MOST_BLOCKS_PATCHED = 64;

/**
 * Many blocks changed where they stand — a turn into, a colour or their undo
 * over a long page: patched one step each, every step made a new copy of
 * the page that the change kept until it was done (30,000 lines filled the
 * tab's memory and it died). The group's changed blocks then go in as one
 * step, the unchanged ones between them as they are (the view keeps their
 * drawing, being the same); a block holding the caret or a selection's end
 * keeps its own patch, so they map through its least change.
 */
function patchedInPlace(tr: Transaction, parentId: string | null, parentPosition: number | undefined, wanted: readonly Node[]) {
  if (wanted.length < MOST_BLOCKS_PATCHED) return false;
  const group = groupOf(tr.doc, parentId, parentPosition);
  if (!group || group.node.childCount !== wanted.length) return false;
  const changed: number[] = [];
  for (let index = 0; index < wanted.length; index += 1) {
    const child = group.node.child(index);
    if (nodeId(child) !== nodeId(wanted[index])) return false;
    if (!child.eq(wanted[index])) changed.push(index);
  }
  if (changed.length < MOST_BLOCKS_PATCHED) return false;
  const starts = [group.position + 1];
  for (let index = 0; index < wanted.length; index += 1) starts.push(starts[index] + group.node.child(index).nodeSize);
  const held = new Set<number>();
  for (const at of [tr.selection.anchor, tr.selection.head]) {
    for (let index = 0; index < wanted.length; index += 1) {
      if (starts[index] > at) break;
      if (at <= starts[index + 1]) held.add(index);
    }
  }
  // From the group's end back, so the places of the blocks before stay put.
  let first = -1, last = -1;
  const flush = () => {
    if (last >= 0) tr.replaceWith(starts[first], starts[last + 1], Fragment.fromArray(wanted.slice(first, last + 1)));
    last = -1;
  };
  for (let at = changed.length - 1; at >= 0; at -= 1) {
    const index = changed[at];
    if (last >= 0 && [...held].some(holder => holder > index && holder < first)) flush();
    if (held.has(index)) { flush(); patchBlock(tr, nodeId(wanted[index])!, wanted[index], starts[index]); continue; }
    if (last < 0) last = index;
    first = index;
  }
  flush();
  return true;
}

function reconcileGroup(tr: Transaction, parentId: string | null, wanted: readonly Node[]) {
  // The parent is found once and followed through the changes made since,
  // rather than looked up through the page for each child.
  const found = parentId === null ? undefined : findBlock(tr.doc, parentId)?.position;
  if (patchedInPlace(tr, parentId, found, wanted)) return;
  const since = tr.steps.length;
  const parentPosition = () => found === undefined ? undefined : tr.mapping.slice(since).map(found);
  takeOutOfPlace(tr, parentId, parentPosition(), wanted);
  // The group as it stands, looked for again once a step has changed the page.
  let group = groupOf(tr.doc, parentId, parentPosition())!, read = tr.steps.length;
  for (let index = 0; index < wanted.length; index += 1) {
    const node = wanted[index];
    const id = nodeId(node);
    if (!id) throw new Error("A native projected block requires a stable ID.");
    if (tr.steps.length !== read) { group = groupOf(tr.doc, parentId, parentPosition())!; read = tr.steps.length; }
    const child = index < group.node.childCount ? group.node.child(index) : null;
    // Unchanged subtrees need no identity lookup or transaction. Ordinary
    // remote content edits then scan the siblings once rather than looking
    // up every unchanged block through the entire document.
    if (child?.eq(node)) continue;
    if (child && nodeId(child) === id) { patchBlock(tr, id, node, childPosition(group, index)); continue; }
    // Blocks new to the page go in together, a run of them as one step: one
    // step each, the 10,000 lines another tab pasted were each looked for
    // through the page and every plugin mapped its places through all the
    // steps before, tasks of up to 15 s at CPU ×2 (2026-12-06).
    const fresh = newRun(tr, wanted, index);
    if (fresh > index) {
      tr.insert(childPosition(group, index), Fragment.fromArray(wanted.slice(index, fresh)));
      index = fresh - 1;
      continue;
    }
    // Move an existing projection by its stable identity. Its text and child
    // projections are patched separately rather than serializing the page again.
    const existing = findBlock(tr.doc, id);
    const inserted = existing?.node ?? node;
    if (existing) tr.delete(existing.position, existing.position + existing.node.nodeSize);
    group = groupOf(tr.doc, parentId, parentPosition())!;
    const at = childPosition(group, index);
    tr.insert(at, inserted);
    patchBlock(tr, id, node, at);
  }
  group = groupOf(tr.doc, parentId)!;
  if (group.node.childCount > wanted.length) {
    tr.delete(childPosition(group, wanted.length), group.position + group.node.nodeSize - 1);
  }
}

/** Reconciles native structure by ID and patches only changed node content. */
export function reconcileNativeTiptapProjection(tr: Transaction, blocks: readonly Node[]) {
  // An editor that opened before its page's blocks came holds ProseMirror's
  // fallback selection of everything, which would then span every block, so
  // the first key typed once it is focused would replace the whole page. Its
  // first blocks start with a cursor at the top instead; a select-all someone
  // made stays theirs.
  const blank = Selection.findFrom(tr.doc.resolve(0), 1, true) === null;
  // A page's first projection goes in at once: there is nothing to match.
  if (tr.doc.childCount === 0) tr.insert(0, Fragment.from(blocks));
  else reconcileGroup(tr, null, blocks);
  if (blank && tr.selection instanceof AllSelection) tr.setSelection(Selection.atStart(tr.doc));
  return tr;
}
