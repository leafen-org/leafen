import { graphTextBlockTypes, type ContentGraph, type GraphBlock } from "@/contentGraph";
import { editorBlockChildren } from "./editorBlockIndex";

const textTypes = new Set<string>(graphTextBlockTypes);

/** A button's insert box, the root its editor draws (automationBlockDraft.ts). */
export function insertBoxRoot(block: GraphBlock | undefined) {
  return block?.type === "template" && block.content.buttonDraft === true;
}

/**
 * A button's insert box is never left without a block: every
 * block in it deleted leaves the first, emptied — its words and the blocks
 * inside it gone, its kind kept — and a first that holds no words gives way
 * to an empty line (a toggle with a line inside, all its blocks chosen and
 * deleted, leaves one empty toggle showing its placeholder, nothing inside).
 * Other removals go as asked.
 */
export function insertBoxRemoval(graph: ContentGraph, ids: readonly string[]) {
  const going = new Set(ids);
  const remove = new Set(ids);
  const emptied: GraphBlock[] = [], refilled: string[] = [];
  const roots = new Set(ids.map((id) => graph.blocks.find((block) => block.id === id)?.parentId ?? null));
  for (const rootId of roots) {
    if (!rootId || !insertBoxRoot(graph.blocks.find((block) => block.id === rootId))) continue;
    const children = editorBlockChildren(graph, rootId);
    const first = children[0];
    if (!first || !children.every((child) => going.has(child.id))) continue;
    if (!textTypes.has(first.type)) { refilled.push(rootId); continue; }
    remove.delete(first.id);
    for (const inside of editorBlockChildren(graph, first.id)) remove.add(inside.id);
    emptied.push(first);
  }
  return { remove: [...remove], emptied, refilled };
}
