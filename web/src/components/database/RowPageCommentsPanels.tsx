import { CommentsPanel, type CommentsPanelProps } from "../CommentsPanel";
import { commentsPanelAsks, commentsPanelKey } from "../comments/commentPanelEvents";
import type { OpenedDiscussions } from "../comments/openedDiscussions";

type Asked = keyof ReturnType<typeof commentsPanelAsks>;

/**
 * A database page's discussions, opened as its body asked (DatabaseRowPage's
 * OPEN_COMMENTS_EVENT) — a row's page on its own, in a view's peek, or a
 * template being edited. The panel reads the opening as a page's does
 * (commentsPanelAsks): one opened at a comment's address leaves its thread
 * without a ring and, loaded or at a copied link, chooses its block with no
 * field given the caret; the words a phone's tools quote take no pending
 * mark; a simple table's rows open their discussions with it.
 */
export function RowPageCommentsPanels({ discussions, rowId, docked, ...panel }: Omit<CommentsPanelProps, Asked | "rowId" | "onClose"> & {
  /** The window of all its discussions and one opening's own, a new comment's beside the window (openedDiscussions.ts). */
  discussions: OpenedDiscussions;
  rowId: string;
}) {
  // One opened without asking for more shows the row's discussions as they are.
  const { all } = discussions, one = discussions.one && (discussions.one.asked ?? { pageId: rowId });
  return <>
    {all ? <CommentsPanel key={commentsPanelKey(all)} {...commentsPanelAsks(all)} rowId={rowId} {...panel} docked={docked} onClose={discussions.closeAll} /> : null}
    {one ? <CommentsPanel key={commentsPanelKey(one)} {...commentsPanelAsks(one)} rowId={rowId} {...panel} onClose={discussions.closeOne} /> : null}
  </>;
}
