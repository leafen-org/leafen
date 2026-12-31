import type { ContentGraph, GraphBlock } from "@/contentGraph";
import type { PageLinkTargetKind } from "@/lib/pageLinkTargets";
import { blocksById } from "./blockOccurrences";

/**
 * A page title from a line's words for the change that turns it into a page,
 * without the words typed to make it go (its "/" command), which the change
 * names so the server keeps the rest's formatting in the title; the line
 * keeps them, which ⌘Z shows again.
 */
export function pageTitleContent(text: string, omit?: string) {
  const at = omit ? text.lastIndexOf(omit) : -1;
  return omit && at >= 0 ? { childPageTitle: text.slice(0, at) + text.slice(at + omit.length), childPageTitleWithout: omit } : { childPageTitle: text };
}

/** A sub-page's block: a page block named by its own ID. */
export function isPageBlock(block: GraphBlock | undefined): boolean {
  return block?.type === "child_page" && block.content?.childPageId === block.id;
}

/** The block a page stands in a body as: its own, or, in a wiki's, the link to it that stands for it there. */
export function blockStandingForPage(graph: ContentGraph, pageId: string): GraphBlock | undefined {
  const own = blocksById(graph.blocks).get(pageId);
  return isPageBlock(own) ? own : graph.blocks.find((block) => block.type === "link_to_page" && block.content.wikiPage === true && block.content.childPageId === pageId);
}

/** The page a sub-page block shows, by its own ID or, in older content, its page ID. */
export function childPageBlockPageId(block: GraphBlock) {
  for (const value of [block.content.childPageId, block.content.pageId]) {
    if (typeof value === "string" && value.trim()) return value.trim();
  }
  return "";
}

type LinkedTarget = { kind: PageLinkTargetKind; id: string; publicPageId?: string; publicBlockId?: string };

/**
 * What a link block names: a page with childPageId (older content used
 * pageId), a database with databaseContainerId, or a comment with commentId. A
 * public page's projection names instead the page that holds a database or
 * comment it can open, and the database's place on it.
 */
export function linkedTarget(content: GraphBlock["content"]): LinkedTarget {
  const projected = content.publicLinkKind;
  if ((projected === "database" || projected === "comment") && typeof content.publicLinkPageId === "string") {
    return {
      kind: projected, id: "", publicPageId: content.publicLinkPageId,
      publicBlockId: typeof content.publicLinkBlockId === "string" ? content.publicLinkBlockId : undefined,
    };
  }
  for (const [kind, value] of [
    ["page", content.childPageId], ["page", content.pageId],
    ["database", content.databaseContainerId], ["comment", content.commentId],
  ] as const) {
    if (typeof value === "string" && value.trim()) return { kind, id: value.trim() };
  }
  return { kind: "page", id: "" };
}
