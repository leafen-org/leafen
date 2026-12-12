import type { ContentGraph, GraphBlockType, GraphOperation } from "@/contentGraph";
import { keepBlockTexts } from "@/lib/blockTextKept";
import { editorBlockById, editorDescendantIds } from "./editorBlockIndex";
import { pageTitleContent } from "./pageBlock";

/**
 * A change of block types as the page sends it. Blocks becoming pages carry
 * the title of the text this writer chose, even when its collaboration update
 * reaches the server after the structure change.
 */
export function turnedPageTitles(
  graph: ContentGraph, operations: GraphOperation[], type: GraphBlockType, text: (block: ContentGraph["blocks"][number]) => string, omit?: string,
): GraphOperation[] {
  if (type !== "child_page") return operations;
  return operations.map((operation) => {
    if (operation.kind !== "upsertBlock") return operation;
    const source = editorBlockById(graph, operation.block.id);
    return source?.type !== "child_page" ? {
      ...operation, block: { ...operation.block, content: {
        ...operation.block.content, ...pageTitleContent(source ? text(source) : "", omit),
      } },
    } : operation;
  });
}

/**
 * What stands inside blocks a change makes pages of goes into those pages
 * with the server's move, out of this page's text, and comes back as the
 * change is taken back: kept for the undo of what was typed in it
 * (blockTextKept.ts).
 */
export function keepTextTurnedIntoPages(document: Parameters<typeof keepBlockTexts>[0], graph: ContentGraph, operations: readonly GraphOperation[]) {
  const turned = operations.flatMap((operation) => {
    if (operation.kind !== "upsertBlock" || operation.block.type !== "child_page") return [];
    const before = editorBlockById(graph, operation.block.id);
    return before && before.type !== "child_page" ? [operation.block.id] : [];
  });
  if (!turned.length) return;
  const pages = new Set(turned);
  keepBlockTexts(document, [...editorDescendantIds(graph, turned)].filter((id) => !pages.has(id)));
}

/**
 * The sub-pages among these blocks that a change of type turns back into
 * lines, each with the title its line then reads: its page's as the page
 * list has it, else the one its block keeps. The chosen blocks are told by a
 * set: looked for in the list of them for each of the page's blocks, 30,000
 * lines chosen and turned into headings took 900 million comparisons.
 */
export function subPagesTurnedBack(
  graph: ContentGraph, blockIds: readonly string[], pages: readonly { id: string; title?: string }[] | undefined,
) {
  const chosen = new Set(blockIds);
  const turned = graph.blocks.filter((block) => block.type === "child_page" && chosen.has(block.id));
  if (!turned.length) return [];
  const titles = new Map(pages?.map((page) => [page.id, page.title]));
  return turned.map((block) => ({ id: block.id, title: titles.get(block.id)
    ?? (typeof block.content.childPageTitle === "string" ? block.content.childPageTitle : "") }));
}
