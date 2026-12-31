import type { ContentGraph } from "@/contentGraph";
import type { BlockContent } from "@/lib/types";
import type { PastedBlock } from "./markdownPasteTypes";
import { pastedCutContent } from "./otherServerBlocks";
import { withFilesBroughtTo } from "./pastedFileCopies";
import { madeOnServer } from "./serverPastedBlocks";

// A block cut and pasted on its own page is moved, as one dragged there is:
// it comes back as the block it was, by its ID, which the comments on it and
// the links to it name, its words with their comments' marks. Pasted as a new
// block, its discussions were left on a block no longer there ("남긴 자리의
// 내용이 지워졌습니다") though the line stood on the page. One still there —
// pasted a second time, its cut undone, copied rather than cut — comes as a
// copy, as do one of another page and words chosen in a line: a comment
// belongs to the place it was left on.

/** The block a cut one was: its page, its ID and its content with its comments' marks. */
export type CutBlock = { pageId: string; blockId: string; content?: BlockContent };

/** What a cut block says of itself in the clipboard, kept for a paste on its own page. */
export function cutBlockOf(pageId: string, blockId: string, content: Record<string, unknown> | undefined): CutBlock {
  return { pageId, blockId, ...content ? { content: pastedCutContent(content) as BlockContent } : {} };
}

/** The page a paste goes on. */
export type PastePage = { workspaceId: string; pageId: string; graph: ContentGraph };

/**
 * Blocks as a paste puts them on a page: files of another workspace brought
 * (withFilesBroughtTo), and blocks cut from this page that are not on it now
 * by the IDs they had (`id`), each once. A sub-page or a database cut is the
 * server's to bring back itself (serverPastedBlocks.ts).
 */
export function pastedHere(blocks: readonly PastedBlock[], { workspaceId, pageId, graph }: PastePage): PastedBlock[] {
  const brought = withFilesBroughtTo(blocks, workspaceId);
  if (!holdsCut(brought)) return brought;
  const standing = new Set(graph.blocks.map((block) => block.id));
  const back = (block: PastedBlock): PastedBlock => {
    const { was, children, ...rest } = block, returns = was?.pageId === pageId && !standing.has(was.blockId) && !madeOnServer(block);
    if (returns) standing.add(was.blockId);
    return { ...rest, ...returns ? { id: was.blockId, ...was.content ? { content: was.content } : {} } : {},
      ...children ? { children: children.map(back) } : {} };
  };
  return brought.map(back);
}

const holdsCut = (blocks: readonly PastedBlock[]): boolean => blocks.some((block) => !!block.was || !!block.children && holdsCut(block.children));
