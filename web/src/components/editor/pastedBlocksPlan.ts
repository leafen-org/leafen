import { graphTextBlockTypes, type ContentGraph, type GraphBlock, type GraphBlockType, type GraphOperation } from "@/contentGraph";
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
  const { rich: _rich, text: _text, cutPage: _cut, copiedPage: _copied, ...content } = (pasted.content ?? {}) as Record<string, unknown>;
  return content;
}

/** Pasted blocks as the page takes them: its blocks and the change, the words each new line holds, the blocks put in for them. */
export type PastedBlocksPlan = { graph: ContentGraph; operations: GraphOperation[]; texts: { blockId: string; spans: TextSpan[] }[]; ids: string[] };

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
 * (queueBroughtFile).
 */
export function planPastedBlocks(graph: ContentGraph, afterId: string | null, pasted: readonly PastedBlock[]): PastedBlocksPlan {
  const made: GraphBlock[] = [], texts: PastedBlocksPlan["texts"] = [], moved = new Map<string, string>();
  const after = afterId ? editorBlockById(graph, afterId) : undefined;
  const parentId = after?.parentId ?? null;
  const siblings = editorBlockChildrenNow(graph, parentId);
  const next = after ? editorBlockNeighbors(graph, after).next : undefined;
  // The block before them: the one named, or the page's last when it names none on the page.
  const before = after ?? siblings.at(-1);
  const put = (items: readonly PastedBlock[], holder: string | null, first: string | null, low?: GraphBlock, high?: GraphBlock) => {
    const places = newBlockPlaces(low, high, items.length);
    const blocks = items.map((item, index): GraphBlock => {
      const type = pastedType(item);
      return { id: newId(), parentId: holder, afterId: null, position: places?.[index] ?? "", type, content: pastedContent(item) };
    });
    blocks.forEach((block, index) => { block.afterId = index ? blocks[index - 1]!.id : first; });
    return { blocks, placed: places !== null };
  };
  const top = put(pasted, parentId, afterId, before, next);
  if (!top.placed) {
    // No room between them: the blocks here take places anew, the new ones among them.
    const at = before ? siblings.indexOf(before) + 1 : siblings.length;
    [...siblings.slice(0, at), ...top.blocks, ...siblings.slice(at)].forEach((block, index) => {
      const position = siblingPlace(index, block.id);
      if (index >= at && index < at + top.blocks.length) block.position = position;
      else if (block.position !== position) moved.set(block.id, position);
    });
  }
  const ids = top.blocks.map((block) => block.id);
  // Each block, then what it holds, as one at a time put them.
  const walk = (items: readonly PastedBlock[], blocks: readonly GraphBlock[]) => items.forEach((item, index) => {
    const block = blocks[index]!;
    made.push(block);
    if (textBlockTypes.has(block.type)) texts.push({ blockId: block.id, spans: pastedBlockTextSpans(item) ?? [] });
    queueBroughtFile(block.id, item);
    const children = item.children ?? [];
    if (!children.length) return;
    const inside = put(children, block.id, null);
    if (!inside.placed) inside.blocks.forEach((child, place) => { child.position = siblingPlace(place, child.id); });
    walk(children, inside.blocks);
  });
  walk(pasted, top.blocks);
  const kept = moved.size ? graph.blocks.map((block) => moved.has(block.id) ? { ...block, position: moved.get(block.id)! } : block) : graph.blocks;
  const change = withPastedViewCopies({
    graph: { ...graph, blocks: [...kept, ...made] },
    operations: made.map((block): GraphOperation => ({ kind: "upsertBlock", block })),
  });
  return { ...change, texts, ids };
}
