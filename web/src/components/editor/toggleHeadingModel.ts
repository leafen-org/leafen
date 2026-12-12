import type { ContentGraph, GraphOperation } from "@/contentGraph";
import { changeEditorBlockTypes, editorBlockChildren, moveEditorBlock } from "./editorGraphModel";

// A heading that becomes a toggle heading holds the blocks after it up to
// the next heading of its size or a larger one, by its
// turn into menu and by "> " typed at its start, an empty heading too. Any
// other block that becomes one — an empty line by "/" or its turn into
// menu, a line of words, a toggle by "# " — holds nothing more, the blocks
// after it staying where they are. The heading stays open, so
// what it takes in shows inside it.

type ToggleHeadingType = `toggle_heading_${1 | 2 | 3 | 4}`;

/** A toggle heading type, or null for any other. */
export function toggleHeadingType(type: string): ToggleHeadingType | null {
  return /^toggle_heading_[1-4]$/u.test(type) ? type as ToggleHeadingType : null;
}

/** Whether a block of this type turned into a toggle heading takes in what follows it. */
export function takesInFollowersAsToggleHeading(type: string) {
  return /^heading_[1-4]$/u.test(type);
}

/** Whether a block of this type ends what a toggle heading of a level takes in: a heading of its size or a larger one. */
export function endsToggleHeadingFollowers(type: string, level: number) {
  const own = /^(?:toggle_)?heading_([1-4])$/u.exec(type)?.[1];
  return own !== undefined && Number(own) <= level;
}

/** The blocks after a block that a toggle heading of this level takes in. */
function toggleHeadingFollowers(graph: ContentGraph, blockId: string, level: number) {
  const block = graph.blocks.find((candidate) => candidate.id === blockId);
  if (!block) return [];
  const siblings = editorBlockChildren(graph, block.parentId ?? null);
  const followers: string[] = [];
  for (const sibling of siblings.slice(siblings.findIndex((candidate) => candidate.id === blockId) + 1)) {
    if (endsToggleHeadingFollowers(sibling.type, level)) break;
    followers.push(sibling.id);
  }
  return followers;
}

/** A block turned into a toggle heading of a size, holding its followers after its own children. */
export function changeToToggleHeading(
  graph: ContentGraph,
  blockId: string,
  type: ToggleHeadingType,
): { graph: ContentGraph; operations: GraphOperation[] } | null {
  const level = Number(type.slice(-1));
  const changed = changeEditorBlockTypes(graph, [blockId], type);
  let next = changed.graph;
  const operations = [...changed.operations];
  // The last follower goes first, each right after the heading's own last
  // child: a move in one change is placed after a block its parent held
  // before the change.
  const afterId = editorBlockChildren(next, blockId).at(-1)?.id ?? null;
  for (const followerId of toggleHeadingFollowers(graph, blockId, level).reverse()) {
    const moved = moveEditorBlock(next, followerId, blockId, afterId);
    if (!moved) return null;
    next = moved.graph;
    operations.push(...moved.operations);
  }
  return { graph: next, operations };
}
