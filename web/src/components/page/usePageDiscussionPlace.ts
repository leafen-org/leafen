import { useEffect, useState } from "react";
import { discussionSideOf } from "@/components/comments/discussionSide";
import { pageCommentFieldAsked } from "@/components/comments/goneThreadReplies";
import type { ProductStatusSink } from "@/lib/productStatus";
import { useSearchParams } from "@/lib/router";

/**
 * Whether a page's own discussion shows under its title: while it has open
 * threads or the page's own reactions, or once "댓글 추가" in its head was pressed on
 * this visit. A discussion begun that way leaves its empty
 * "댓글 추가" row and line when its last thread is resolved, under the page
 * or in "모든 토론", until the page is opened again; one the page opened
 * with goes at once with its row and line, whoever resolves it and wherever,
 * and answering it on this visit changes nothing.
 *
 * "댓글 추가" stays in the head while the discussion holds only the page's
 * reactions, and pressed there gives the caret to the field under them; it
 * leaves the head for this visit once pressed, the caret going into that
 * field itself leaving it be.
 *
 * A title thread the address opens in a view of its own (discussionSide.ts)
 * keeps the discussion drawn for that view alone (sideOnly) when nothing else
 * shows it, its place under the title empty: resolved in the view, or
 * resolved and opened at its address, the view stays and opens.
 */
export function usePageDiscussionPlace(pageId: string, open: number, reactions: number, say?: ProductStatusSink) {
  const [composing, setComposing] = useState(false);
  const side = discussionSideOf(useSearchParams()) !== null;
  useEffect(() => {
    setComposing(false);
  }, [pageId]);
  // A reply's words its thread deleted elsewhere left in the field show there, said so (goneThreadReplies.ts).
  useEffect(() => pageCommentFieldAsked(pageId, () => setComposing(true), say), [pageId, say]);
  const listed = open > 0 || reactions > 0 || composing;
  return { composing, setComposing, shown: listed || side, sideOnly: side && !listed, addInHead: open === 0 && !composing };
}
