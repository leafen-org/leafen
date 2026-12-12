import type { PageHistoryBlock, PageHistoryChange } from "@/pageHistoryWire.generated";
import { childrenIndent, type PageHistoryRowLayout } from "./pageHistoryRowLayout";
import { pageHistoryPreviewRows, type PageHistoryPreviewRow } from "./pageHistoryRows";

// Blocks a version moved (a line moved down, one moved up to the top, one
// indented under the line before it and one outdented again): each one tinted
// where it is now, and a line where it stood, saying its content moved, which
// goes to it. The two are a change each. A block moved and back, or only
// shifted by others, is marked neither way.

/** Each block's parent and the block before it under that parent, among those `among` holds. */
function places(blocks: readonly PageHistoryBlock[], among: ReadonlySet<string>) {
  const before = new Map<string, string>(), last = new Map<string, string>();
  for (const { block } of pageHistoryPreviewRows([...blocks])) {
    if (!among.has(block.id)) continue;
    before.set(block.id, `${block.parentId}\u0000${last.get(block.parentId) ?? ""}`);
    last.set(block.parentId, block.id);
  }
  return before;
}

/**
 * The blocks both versions hold whose place differs: their parent, or the
 * block before them among those that stayed under it.
 */
export function pageHistoryDisplacedBlocks(before: readonly PageHistoryBlock[], after: readonly PageHistoryBlock[]) {
  const was = new Map(before.map((block) => [block.id, block.parentId]));
  const stayed = new Set(after.filter((block) => was.get(block.id) === block.parentId).map((block) => block.id));
  const then = places(before, stayed), now = places(after, stayed);
  const displaced = new Set<string>();
  for (const block of after) {
    if (was.has(block.id) && (!stayed.has(block.id) || then.get(block.id) !== now.get(block.id))) displaced.add(block.id);
  }
  return displaced;
}

/**
 * Which of the displaced blocks the version's changes moved: of two lines
 * swapped, both are displaced and only the one carried was moved.
 */
export function pageHistoryMovedBlocks(displaced: ReadonlySet<string>, changes: readonly PageHistoryChange[]) {
  return new Set(changes.filter((change) => change.kind === "moved" && displaced.has(change.blockId)).map((change) => change.blockId));
}

/** The blocks a version moved, and the blocks of the version before, where they stood. */
export type PageHistoryMoves = { ids: ReadonlySet<string>; before: readonly PageHistoryBlock[] };

export type PageHistoryMovedFromRow = PageHistoryPreviewRow & {
  /** A line saying the block of this ID stood here. */
  movedFrom?: string;
};

/**
 * A version's laid-out rows with a line at each moved block's place in the
 * version before (`before`), at its depth there: after the block that stood
 * before it there and what that one holds, else before the one after it, else
 * first under its parent. A place in a closed toggle, or under a block this
 * version no longer shows, has none.
 */
export function pageHistoryRowsWithMovedFrom<Row extends PageHistoryPreviewRow>(
  rows: readonly Row[], layouts: Map<string, PageHistoryRowLayout>,
  before: readonly PageHistoryBlock[], moved: ReadonlySet<string>,
): Array<Row | PageHistoryMovedFromRow> {
  const result: Array<Row | PageHistoryMovedFromRow> = [...rows];
  if (!moved.size) return result;
  const stood = pageHistoryPreviewRows([...before]).map((row) => row.block);
  const lineAt = (row: PageHistoryMovedFromRow) => Boolean(row.movedFrom);
  const indexOf = (id: string) => result.findIndex((row) => row.block.id === id && !lineAt(row));
  const types = new Map(before.map((block) => [block.id, block.type]));
  stood.forEach((block, position) => {
    if (!moved.has(block.id)) return;
    // A block there that stayed under the same parent, or was deleted.
    const stayed = (other: PageHistoryBlock) => {
      if (other.parentId !== block.parentId || moved.has(other.id)) return false;
      const row = result[indexOf(other.id)];
      return Boolean(row && (row.removed || row.block.parentId === block.parentId));
    };
    const previous = stood.slice(0, position).reverse().find(stayed);
    const next = previous ? undefined : stood.slice(position + 1).find(stayed);
    let at: number, depth: number, indent: number;
    if (previous) {
      at = indexOf(previous.id);
      depth = result[at].depth;
      indent = layouts.get(previous.id)?.indent ?? 0;
      at += 1;
      while (at < result.length && (result[at].depth > depth || (lineAt(result[at]) && result[at].depth === depth))) at += 1;
    } else if (next) {
      at = indexOf(next.id);
      depth = result[at].depth;
      indent = layouts.get(next.id)?.indent ?? 0;
    } else {
      const parent = block.parentId ? indexOf(block.parentId) : -1;
      if (block.parentId && parent < 0) return;
      const held = parent < 0 ? undefined : result[parent];
      if (held?.block.type === "toggle" && held.block.content.collapsed === true) return;
      depth = held ? held.depth + 1 : 0;
      indent = held ? (layouts.get(held.block.id)?.indent ?? 0) + childrenIndent(types.get(held.block.id) ?? held.block.type) : 0;
      at = held ? parent + 1 : result.length;
      while (at < result.length && lineAt(result[at]) && result[at].depth === depth) at += 1;
    }
    const id = `moved-from:${block.id}`;
    result.splice(at, 0, { block: { ...block, id, type: "moved_from", content: {}, plainText: "" }, depth, movedFrom: block.id });
    layouts.set(id, { indent, topCut: 0, bottomCut: 0, over: 0, under: 0, ends: new Map(), quoteHolds: false });
  });
  return result;
}
