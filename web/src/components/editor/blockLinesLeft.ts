import type { ContentGraph, GraphOperation } from "@/contentGraph";
import { editorBlockById, editorBlockChildren, moveEditorBlock, removeEditorBlocks } from "./editorGraphModel";

/**
 * Takes a block off the page and lets the blocks it holds go where it stood,
 * in their order, as one change: a callout with no text of its own turned
 * into something else, or a link left naming no page whose picker closed
 * unchosen. `lines` are the blocks let go, by ID.
 */
export function removeEditorBlockLettingLinesGo(graph: ContentGraph, id: string) {
  const block = editorBlockById(graph, id);
  const operations: GraphOperation[] = [];
  const lines: string[] = [];
  let next = graph;
  let after = id;
  for (const line of block ? editorBlockChildren(graph, id) : []) {
    const moved = moveEditorBlock(next, line.id, block?.parentId ?? null, after);
    if (!moved) continue;
    next = moved.graph;
    operations.push(...moved.operations);
    after = line.id;
    lines.push(line.id);
  }
  const removed = removeEditorBlocks(next, [id]);
  return { graph: removed.graph, operations: [...operations, ...removed.operations], lines };
}
