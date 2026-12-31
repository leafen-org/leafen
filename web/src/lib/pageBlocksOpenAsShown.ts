import { linkedTarget } from "@/components/editor/pageBlock";
import type { ContentGraph } from "@/contentGraph";
import type { Session } from "@/types";
import { mentionReachParts, type CopyMention } from "./collaborationCopyMentions";

/**
 * Whether the pages a read page's sub-page and page link blocks name open to
 * its reader, or are closed to them, as those blocks show: where one stands
 * otherwise now, the page is read again. A block's page closing or opening
 * changes no page holding the block, whose read alone says which are closed
 * (pageLinkUnavailable) and names the others, so until a reload a sub-page
 * and a link kept the name of a page taken from the reader, and stayed
 * closed once it was given back. Asked by the one decision that marks them
 * (content_graph_reader_mentions.go).
 */
export async function pageBlocksOpenAsShown(session: Session, pageId: string, graph: Pick<ContentGraph, "blocks">): Promise<boolean> {
  const shown = new Map<string, boolean>();
  for (const block of graph.blocks) {
    if (block.type !== "child_page" && block.type !== "link_to_page") continue;
    const { kind, id } = linkedTarget(block.content);
    if (kind === "page" && id && id !== pageId) shown.set(id, block.content.pageLinkUnavailable !== true);
  }
  const asks = [...shown.keys()].map((id): CopyMention => ({ kind: "pageBlock", id }));
  for await (const { answer } of mentionReachParts(session, pageId, asks)) {
    if (answer.some(({ id, reach }) => shown.has(id) && shown.get(id) !== (reach === "open"))) return false;
  }
  return true;
}
