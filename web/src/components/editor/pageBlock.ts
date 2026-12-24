import type { GraphBlock } from "@/contentGraph";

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

/** The page a sub-page block shows, by its own ID or, in older content, its page ID. */
export function childPageBlockPageId(block: GraphBlock) {
  for (const value of [block.content.childPageId, block.content.pageId]) {
    if (typeof value === "string" && value.trim()) return value.trim();
  }
  return "";
}
