import { useCallback, useEffect, useState } from "react";
import { api } from "@/api";
import type { OpenCommentsDetail } from "@/components/comments/commentPanelEvents";
import { commentServiceFor } from "@/lib/commentService";
import type { Page, Session } from "@/types";

/**
 * The page's own thread an opening asked for (`take`): shown in the page's
 * discussion under its title, on the page and in its peek alike. `take` is
 * false for anything else — a block's, a resolved one's, a page showing no
 * discussion under its title — which opens in a panel or a card.
 */
export function useAskedPageThread(page: Pick<Page, "id" | "pageCommentsDisplay">, session: Session | null | undefined) {
  const [asked, setAsked] = useState<{ commentId: string; quiet: boolean }>();
  const { id: pageId, pageCommentsDisplay } = page;
  useEffect(() => setAsked(undefined), [pageId]);
  const take = useCallback(({ activeCommentId, blockId, quiet = false }: OpenCommentsDetail) => {
    if (!session || blockId || !activeCommentId || pageCommentsDisplay === "off") return false;
    const comments = commentServiceFor(session, api).getSnapshot(pageId).comments;
    const comment = comments.find((item) => item.id === activeCommentId);
    const root = comment?.parentId ? comments.find((item) => item.id === comment.parentId) : comment;
    if (!root || root.blockId || root.resolved) return false;
    setAsked({ commentId: activeCommentId, quiet });
    return true;
  }, [pageCommentsDisplay, pageId, session]);
  return { commentId: asked?.commentId, quiet: asked?.quiet ?? false, take };
}
