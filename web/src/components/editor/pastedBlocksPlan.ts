import { graphTextBlockTypes, type ContentGraph, type GraphBlock, type GraphBlockType, type GraphOperation, type GraphPageToCome } from "@/contentGraph";
import { newId } from "@/lib/ids";
import type { TextSpan } from "@/lib/types";
import { withPastedViewCopies } from "./blockViewCopies";
import { editorBlockById, editorBlockChildrenNow, editorBlockNeighbors, newBlockPlaces, siblingPlace } from "./editorBlockIndex";
import { pastedBlockTextSpans } from "./editorInputModel";
import type { PastedBlock } from "./markdownPaste";
import { queueBroughtFile } from "./pastedFileCopies";

const textBlockTypes = new Set<string>(graphTextBlockTypes);

// A pasted page block the server doesn't copy here (copyPastedDatabases) links to its page, which stays where it is.
function pastedType(pasted: PastedBlock): GraphBlockType {
  return pasted.type === "child_page" || pasted.type === "child_database" ? "link_to_page" : pasted.type as GraphBlockType;
}

function pastedContent(pasted: PastedBlock): Record<string, unknown> {
  const { rich: _rich, text: _text, cutPage: _cut, cutItem: _item, copiedPage: _copied, ...content } = (pasted.content ?? {}) as Record<string, unknown>;
  return content;
}

/** Pasted blocks as the page takes them: its blocks and the change, the words each new line holds, the blocks put in for those at the top, and the block put in for each. */
export type PastedBlocksPlan = { graph: ContentGraph; operations: GraphOperation[]; texts: { blockId: string; spans: TextSpan[] }[]; ids: string[];
  placed: Map<PastedBlock, string> };

/**
 * Pasted blocks, with the blocks they hold, put after a block — or last on
 * the page without one — in their order, as one change: each goes after the
 * one before it, as a new line is put after a line (insertEditorBlock), its
 * blocks in it one after another. The page is read once for them all: put in
 * one at a time, it was read again for each (the parents' lists sorted anew,
 * its blocks copied), and 30,000 lines pasted over chosen blocks held the tab
 * 52 s (2026-12-07). The new blocks take places between the block before
 * them and the one after (newBlockPlaces); where those leave no room for
 * them all, the blocks there take places anew around them (siblingPlace), as
 * a line put in with no room does. A linked view among them takes copies of
 * its views (blockViewCopies.ts); a pasted file waits to be brought
 * (queueBroughtFile). `first` puts them above everything on the page; those
 * that come `later`, at the top or inside another, are left out with what
 * they hold. A page the server is to make in its block's place has it say so
 * (`toCome`, by the blocks put in), without what it holds.
 */
export function planPastedBlocks(graph: ContentGraph, afterId: string | null, pasted: readonly PastedBlock[],
  { first = false, later = () => false, toCome }: { first?: boolean; later?: (block: PastedBlock) => boolean;
    toCome?: ReadonlyMap<PastedBlock, (placed: ReadonlyMap<PastedBlock, string>) => GraphPageToCome> } = {}): PastedBlocksPlan {
  const made: GraphBlock[] = [], texts: PastedBlocksPlan["texts"] = [], moved = new Map<string, string>(), placed: PastedBlocksPlan["placed"] = new Map();
  const top = pasted.filter((block) => !later(block));
  const after = afterId ? editorBlockById(graph, afterId) : undefined;
  const parentId = after?.parentId ?? null;
  const siblings = editorBlockChildrenNow(graph, parentId);
  const next = first ? siblings[0] : after ? editorBlockNeighbors(graph, after).next : undefined;
  // The block before them: the one named, or the page's last when it names none on the page.
  const before = first ? undefined : after ?? siblings.at(-1);
  const put = (items: readonly PastedBlock[], holder: string | null, follows: string | null, low?: GraphBlock, high?: GraphBlock) => {
    const places = newBlockPlaces(low, high, items.length);
    const blocks = items.map((item, index): GraphBlock => {
      const type = pastedType(item);
      return { id: item.id ?? newId(), parentId: holder, afterId: null, position: places?.[index] ?? "", type, content: pastedContent(item) };
    });
    blocks.forEach((block, index) => { block.afterId = index ? blocks[index - 1]!.id : follows; });
    return { blocks, fit: places !== null };
  };
  // Nothing goes in before a parent's first block: they go in after it, and it moves after them (below).
  const led = first ? siblings[0] : undefined;
  const lines = put(top, parentId, led ? led.id : afterId, before, next);
  if (!lines.fit) {
    // No room between them: the blocks here take places anew, the new ones among them.
    const at = before ? siblings.indexOf(before) + 1 : 0;
    [...siblings.slice(0, at), ...lines.blocks, ...siblings.slice(at)].forEach((block, index) => {
      const position = siblingPlace(index, block.id);
      if (index >= at && index < at + lines.blocks.length) block.position = position;
      else if (block.position !== position) moved.set(block.id, position);
    });
  }
  const ids = lines.blocks.map((block) => block.id);
  // Each block, then what it holds, as one at a time put them.
  const walk = (items: readonly PastedBlock[], blocks: readonly GraphBlock[]) => items.forEach((item, index) => {
    const block = blocks[index]!;
    made.push(block);
    placed.set(item, block.id);
    if (textBlockTypes.has(block.type)) texts.push({ blockId: block.id, spans: pastedBlockTextSpans(item) ?? [] });
    queueBroughtFile(block.id, item);
    const children = toCome?.has(item) ? [] : (item.children ?? []).filter((child) => !later(child));
    if (!children.length) return;
    const inside = put(children, block.id, null);
    if (!inside.fit) inside.blocks.forEach((child, place) => { child.position = siblingPlace(place, child.id); });
    walk(children, inside.blocks);
  });
  walk(top, lines.blocks);
  if (toCome?.size) {
    const asked = new Map([...toCome].map(([item, ask]) => [placed.get(item), ask]));
    for (const block of made) block.pageToCome = asked.get(block.id)?.(placed);
  }
  const kept = moved.size ? graph.blocks.map((block) => moved.has(block.id) ? { ...block, position: moved.get(block.id)! } : block) : graph.blocks;
  const change = withPastedViewCopies({
    graph: { ...graph, blocks: [...kept, ...made] },
    operations: [...made.map((block): GraphOperation => ({ kind: "upsertBlock", block })),
      ...led && ids.length ? [{ kind: "moveBlock", move: { blockId: led.id, parentId, afterId: ids.at(-1)! } } satisfies GraphOperation] : []],
  });
  return { ...change, texts, ids, placed };
}
