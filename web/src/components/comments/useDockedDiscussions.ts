import { useCallback, useEffect, useRef, useState, type RefObject } from "react";
import type { NativeComment } from "@/lib/commentService";
import { dockDiscussions, type OpenCommentsDetail } from "./commentPanelEvents";
import { discussionsInScope, discussionWithdrawn } from "./discussionListModel";
import { revealListedThread } from "./titleThreadReveal";

// How long a discussion pressed as the window opens is waited for, its list being read.
const DRAWN_WITHIN_MS = 2_000;

/**
 * "모든 토론" docked beside a page answers a press on the page's words
 * someone commented on, or on a block's mark of its discussions, by itself:
 * the discussion is chosen in its list, its replies and its reply row open,
 * and comes into view, the caret staying where it was pressed. A card by the
 * words took the window's place instead, the window gone and the page's text
 * moving at each press.
 *
 * Words on which nobody wrote, only reacted, have no row here: their press
 * goes on to the page, as a new comment, an address and "모든 토론" itself do.
 */
export function useDockedDiscussions({ docked, target, threads, loading, listRef, onChoose }: {
  docked: boolean;
  /** The page, or database row, whose discussions these are. */
  target: string;
  /** The discussions the window lists, whatever its filter shows. */
  threads: readonly NativeComment[];
  loading: boolean;
  listRef: RefObject<HTMLElement | null>;
  /** The first one pressed is chosen; all of them show, the filter letting them through or not. */
  onChoose(threadIds: readonly string[]): void;
}) {
  const [pressed, setPressed] = useState<{ id: string } | null>(null);
  const latest = useRef({ target, threads, loading, onChoose });
  latest.current = { target, threads, loading, onChoose };
  const take = useCallback((asked: OpenCommentsDetail) => {
    const now = latest.current;
    if (asked.pageId !== now.target || asked.compose || asked.all || asked.activeCommentId || asked.wordsGone) return false;
    const open = now.threads.filter((thread) => !thread.resolved && !discussionWithdrawn(thread));
    const ids = !asked.threadIds
      ? asked.blockId ? discussionsInScope(open, { blockId: asked.blockId, rows: asked.tableRowIds }).map((thread) => thread.id) : []
      : now.loading && now.threads.length === 0 ? [...asked.threadIds]
      : open.filter((thread) => asked.threadIds?.includes(thread.id)).map((thread) => thread.id);
    if (ids.length === 0) return false;
    now.onChoose(ids);
    ids.forEach(revealListedThread);
    setPressed({ id: ids[0] });
    return true;
  }, []);
  useEffect(() => docked ? dockDiscussions(take) : undefined, [docked, take]);

  // Into view once its replies and its reply row are drawn, the frame after it is.
  useEffect(() => {
    if (!pressed) return undefined;
    const since = performance.now();
    let frame = window.requestAnimationFrame(function look() {
      const drawn = () => listRef.current?.querySelector<HTMLElement>(`[data-comment-thread="${CSS.escape(pressed.id)}"]`);
      if (drawn()) frame = window.requestAnimationFrame(() => drawn()?.scrollIntoView({ block: "nearest" }));
      else if (performance.now() - since < DRAWN_WITHIN_MS) frame = window.requestAnimationFrame(look);
    });
    return () => window.cancelAnimationFrame(frame);
  }, [listRef, pressed]);
}
