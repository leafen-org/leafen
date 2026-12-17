import type { ContentGraph, GraphOperation } from "@/contentGraph";
import { editorBlockMoves, removeEditorBlocks } from "./editorGraphModel";

/**
 * Takes a block off the page and lets the blocks it holds go where it stood,
 * in their order, as one change: a callout with no text of its own turned
 * into something else, or a link left naming no page whose picker closed
 * unchosen. `lines` are the blocks let go, by ID.
 */
export function removeEditorBlockLettingLinesGo(graph: ContentGraph, id: string) {
  const { lines, ...change } = removeEditorBlocksLettingLinesGo(graph, [id]);
  return { ...change, lines: lines.get(id) ?? [] };
}

/** Several of them, one after another, in one change; `lines` are those each let go. */
export function removeEditorBlocksLettingLinesGo(graph: ContentGraph, ids: readonly string[]) {
  const moves = editorBlockMoves(graph);
  const gone = new Set<string>(), lines = new Map<string, string[]>();
  for (const id of ids) {
    const parentId = moves.parentOf(id);
    if (parentId === undefined || gone.has(id)) continue;
    gone.add(id);
    let after = id;
    lines.set(id, moves.children(id).filter((line) => {
      if (gone.has(line) || !moves.move(line, parentId, after)) return false;
      after = line;
      return true;
    }));
  }
  const moved = moves.done();
  const removed = removeEditorBlocks(moved.graph, [...gone]);
  return { graph: removed.graph, operations: [...moved.operations, ...removed.operations] as GraphOperation[], lines };
}
