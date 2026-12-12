import type * as Y from "yjs";
import type { ContentGraph, GraphBlock } from "@/contentGraph";
import { countedSpans, countedText } from "./countedText";
import { rowMenuDocumentStats, type RowMenuDocumentStats } from "./rowMenuDocumentStats";

// A sub-page block's page, as the editor's page blocks name it.
function childPageId(block: GraphBlock) {
  for (const value of [block.content.childPageId, block.content.pageId]) {
    if (typeof value === "string" && value.trim()) return value.trim();
  }
  return "";
}

/**
 * A page's words as its "⋯" counts them: its
 * blocks' text, a caption's, a simple table's cells' and the title a sub-page's
 * line or a link to a page shows (2026-11-14: "let x = 1" in a JavaScript code
 * block, "red words" in red, a bookmark captioned "cap one two" and a sub-page
 * "sub" make 4 + 2 + 3 + 1, the code block's language, the colour, the
 * bookmark's address and name never counted). A database in the body adds its name alone, not the source
 * and view its content names ("peek body one" over a database "w729 표"
 * counts 5; the ids were once counted, a wiki's "wiki body one" as 9).
 * Mentions and equations count as drawn (countedText.ts).
 * `titleOf` names a sub-page by its id. Each block's texts are read only as
 * they are counted (PageBodyReads), so a long page's can be counted a piece
 * at a time (usePageBodyWords).
 */
export function pageBodyReads(graph: ContentGraph, document: Y.Doc | null | undefined, pageContent = "",
  titleOf?: (pageId: string) => string | undefined): PageBodyReads {
  const reads: (() => readonly string[])[] = [() => [pageContent]];
  for (const block of graph.blocks) reads.push(() => blockCountedTexts(graph, document, block, titleOf));
  return { blocks: graph.blocks.length + (pageContent ? 1 : 0), reads };
}

/** A page's counted texts, block by block, each read as it is counted; and its number of blocks. */
export type PageBodyReads = { blocks: number; reads: readonly (() => readonly string[])[] };

/** A page known only by its own content (rowMenuDocumentStats). */
export function pageContentReads(content: string): PageBodyReads {
  return { blocks: content ? 1 : 0, reads: [() => [content]] };
}

function blockCountedTexts(graph: ContentGraph, document: Y.Doc | null | undefined, block: GraphBlock,
  titleOf?: (pageId: string) => string | undefined): readonly string[] {
  if (block.type === "inline_database") return [graph.dataSources.find((source) => source.id === block.content.dataSourceId)?.title ?? ""];
  // A link to a page counts the title it shows as a sub-page's line does
  // ("body twox" over a link to "s261 new" counts 4); one naming no page, or a
  // page its reader can't open, shows no title and counts none.
  if (block.type === "child_page" || block.type === "link_to_page") {
    const id = childPageId(block);
    if (block.type === "link_to_page" && (!id || block.content.pageLinkUnavailable === true)) return [];
    return [(id && titleOf?.(id)) || (typeof block.content.childPageTitle === "string" ? block.content.childPageTitle : "")];
  }
  if (block.type === "table_row") return (Array.isArray(block.content.cells) ? block.content.cells : []).map(countedSpans);
  // A divider holds no words: what a line made one by "---" left in its
  // text before 2026-11-13 is none (nativeTiptapBinding empties it now).
  const collaborativeText = block.type === "divider" ? "" : countedText(document?.getText(`block:${block.id}`));
  return [collaborativeText, countedSpans(block.content.caption)];
}

/** A page's counts, all read at once. */
export function countPageBody({ blocks, reads }: PageBodyReads): RowMenuDocumentStats {
  return rowMenuDocumentStats(reads.flatMap((read) => read()), blocks);
}

export function pageBodyStats(graph: ContentGraph, document: Y.Doc | null | undefined, pageContent = "",
  titleOf?: (pageId: string) => string | undefined): RowMenuDocumentStats {
  return countPageBody(pageBodyReads(graph, document, pageContent, titleOf));
}

/**
 * The body a page is open in — whole, or in a side or center peek — read by
 * that page's "⋯" for its word count, its words as typed there: a peek's
 * menu counts the body shown. Each body says it while it is open (RowPageBodyEditor);
 * the product's own page is read from the product's graph (usePageMenuActions).
 */
const openBodies = new Map<string, () => PageBodyReads>();

export function holdPageBodyStats(pageId: string, read: () => PageBodyReads) {
  openBodies.set(pageId, read);
  return () => {
    if (openBodies.get(pageId) === read) openBodies.delete(pageId);
  };
}

/** The texts of the body a page is open in, to count. */
export function openPageBodyReads(pageId: string): PageBodyReads | undefined {
  return openBodies.get(pageId)?.();
}
