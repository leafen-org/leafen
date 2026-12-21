import type { GraphBlock } from "@/contentGraph";
import { readsSiblings, readsWholeGraph, sameBesidePlace, type NativeTiptapGraphIndex } from "./nativeTiptapGraphIndex";

// More blocks named than this, and every view looks for itself.
const MOST_NAMED = 2_000;
const NO_BLOCKS: readonly GraphBlock[] = [];

const alike = (now: GraphBlock, was: GraphBlock) => now === was || sameBesidePlace(now, was);

/**
 * The blocks whose views may show something else of the blocks around them
 * (besideReads) in `after` than in `before`, found from where the two graphs
 * differ: what each parent's blocks start and end with alike is passed over,
 * and the blocks between are named with the one on either side, the whole of
 * a list's run they touch (its marks follow one another), their parent, and
 * all that is inside a block that changed. A block that isn't named reads the
 * same in both; one named may too, and is looked at. Null when that is more
 * than a few blocks: every view then looks for itself.
 *
 * Each of the 60,000 views of a page of 30,000 lines read what stands around
 * its block in both graphs after a line another person added, some 35 ms, to
 * find that three of them had changed.
 */
export function blocksReadingAnew(before: NativeTiptapGraphIndex, after: NativeTiptapGraphIndex): ReadonlySet<string> | null {
  const named = new Set<string>(), changed: GraphBlock[] = [];
  for (const block of after.blocks) if (readsWholeGraph(block)) named.add(block.id);
  // Names what one parent's blocks read anew; false once that is more than a few.
  const compare = (parentId: string | null, was: readonly GraphBlock[], now: readonly GraphBlock[]): boolean => {
    const most = Math.min(was.length, now.length);
    let start = 0, end = 0;
    while (start < most && alike(now[start], was[start])) start += 1;
    if (start === was.length && start === now.length) return true;
    while (end < most - start && alike(now[now.length - 1 - end], was[was.length - 1 - end])) end += 1;
    if (parentId !== null) named.add(parentId);
    const parent = parentId === null ? undefined : after.byId.get(parentId);
    let from = Math.max(0, start - 1), to = Math.min(now.length - 1, now.length - end);
    if (parent && readsSiblings(parent)) { from = 0; to = now.length - 1; }
    while (from > 0 && isBullet(now[from]) && isBullet(now[from - 1])) from -= 1;
    while (to >= 0 && to < now.length - 1 && isBullet(now[to]) && isBullet(now[to + 1])) to += 1;
    if (to - from + was.length - start - end > MOST_NAMED) return false;
    for (let index = from; index <= to; index += 1) named.add(now[index].id);
    for (let index = start; index < was.length - end; index += 1) named.add(was[index].id);
    for (let index = start; index < now.length - end; index += 1) {
      const last = before.byId.get(now[index].id);
      if (!last || !alike(now[index], last)) changed.push(now[index]);
    }
    return named.size <= MOST_NAMED;
  };
  if (named.size > MOST_NAMED) return null;
  for (const [parentId, now] of after.children) {
    if (!compare(parentId, before.children.get(parentId) ?? NO_BLOCKS, now)) return null;
  }
  for (const [parentId, was] of before.children) {
    if (!after.children.has(parentId) && !compare(parentId, was, NO_BLOCKS)) return null;
  }
  // What is inside a block that changed shows it, or how deep it stands.
  for (let at = 0; at < changed.length; at += 1) {
    for (const child of after.children.get(changed[at].id) ?? NO_BLOCKS) { named.add(child.id); changed.push(child); }
    if (named.size > MOST_NAMED || changed.length > MOST_NAMED * 2) return null;
  }
  return named;
}

function isBullet(block: GraphBlock) {
  return block.type === "bulleted_list_item";
}
