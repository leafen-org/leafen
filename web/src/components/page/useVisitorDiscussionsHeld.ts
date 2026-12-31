import { useEffect, useMemo } from "react";
import type { PublicContentPageDocument } from "@/lib/publicContentDocument";
import { discussedPage, type VisitorDiscussions } from "@/lib/visitorDiscussions";

/**
 * Has a visitor's discussions follow the page they are on: one whose words
 * went leaves the margin, and one marked on the page meanwhile comes. Nothing
 * is asked of the server while the page's blocks and marks stay the same,
 * however its words change.
 */
export function useVisitorDiscussionsHeld(discussions: VisitorDiscussions | undefined, document: PublicContentPageDocument) {
  const { graph, graphHasMore, page: { id: pageId } } = document;
  const held = useMemo(() => discussions && !graphHasMore ? discussedPage(graph) : null, [discussions, graph, graphHasMore]);
  const said = held ? `${[...held.blocks].join()} ${[...held.marks].join()}` : "";
  useEffect(() => {
    if (discussions && held) discussions.hold(pageId, held);
  }, [discussions, pageId, said]);
}
