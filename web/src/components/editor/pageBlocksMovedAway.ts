import { useMemo, useRef } from "react";
import type { ContentGraph, GraphBlock } from "@/contentGraph";
import { pageMapOf } from "@/lib/pageIndex";
import type { Page } from "@/types";

type Placed = Pick<Page, "id" | "parentId">;

// The lines that stand for a page of their own: a sub-page and a full-page database.
const PAGE_LINES = new Set(["child_page", "child_database"]);

function linePageId(block: GraphBlock): string {
  for (const value of [block.content.childPageId, block.content.pageId]) {
    if (typeof value === "string" && value.trim()) return value.trim();
  }
  return block.id;
}

/**
 * The body without the lines of the pages that left it: a sub-page or a
 * full-page database the page list has seen under this page and now places
 * elsewhere — moved by its block's "옮기기", the page's own move window or
 * the sidebar, here or elsewhere — goes from the body the moment the list
 * says so, before the server's answer and the body's read again take its
 * line away, at the press (a press answers on the next
 * frame: the line stayed until the body was read again, 330–430 ms on a
 * NAS-class server). A move refused puts the page back in the list, and its
 * line shows again. Only a page seen here first goes: a line whose page the
 * list never placed under this page stays as it is.
 */
export function useGraphWithoutPagesMovedAway(graph: ContentGraph, pages: readonly Placed[] | undefined, pageId: string): ContentGraph {
  // The pages the list has placed under this page while its body was drawn here.
  const seen = useRef({ pageId, here: new Set<string>() });
  if (seen.current.pageId !== pageId) seen.current = { pageId, here: new Set() };
  return useMemo(() => {
    if (!pages || !pageId) return graph;
    const placed = pageMapOf(pages);
    const here = seen.current.here;
    const gone = new Set<string>();
    for (const block of graph.blocks) {
      if (!PAGE_LINES.has(block.type)) continue;
      const page = placed.get(linePageId(block));
      if (!page) continue;
      if ((page.parentId ?? "") === pageId) here.add(page.id);
      else if (here.has(page.id)) gone.add(block.id);
    }
    if (gone.size === 0) return graph;
    // Its line and anything drawn inside it.
    for (let grew = true; grew;) {
      grew = false;
      for (const block of graph.blocks) {
        if (!gone.has(block.id) && block.parentId && gone.has(block.parentId)) { gone.add(block.id); grew = true; }
      }
    }
    return { ...graph, blocks: graph.blocks.filter((block) => !gone.has(block.id)) };
  }, [graph, pages, pageId]);
}
