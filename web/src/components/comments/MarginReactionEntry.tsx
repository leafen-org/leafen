import type { MouseEvent, Ref } from "react";
import type { NativeComment } from "@/lib/commentService";
import { CommentReactionChips, useReactionPicker } from "./CommentReactions";
import styles from "./MarginDiscussions.module.css";
import type { useCommentsPanelController } from "./useCommentsPanelController";

/**
 * A discussion begun by a reaction to words stands in a wide page's margin as
 * its reactions' chips, in the cards' order, 12px under where a card on the
 * words would stand.
 * At rest a press on it only opens it, whoever gave the reaction: it steps
 * 20px toward the text, its words darken, and it offers another reaction and
 * resolving, until a press lands elsewhere. Open, a chip pressed takes the
 * person's reaction back or gives it. A press at rest took it back, and with
 * it the discussion, from someone who meant to see who had given it.
 *
 * Its words pressed open it the same way, level with them. Opened from them,
 * the last reaction taken back leaves the words a new comment's field under
 * them (`onLastTakenBack`).
 */
export function MarginReactionEntry({ thread, controller, userId, canComment, top, open = false, entryRef, onOpen, onLastTakenBack }: {
  thread: NativeComment;
  controller: ReturnType<typeof useCommentsPanelController>;
  userId: string;
  canComment: boolean;
  top: number | undefined;
  open?: boolean;
  entryRef?: Ref<HTMLDivElement>;
  /** A chip pressed at rest. */
  onOpen: (thread: NativeComment) => void;
  onLastTakenBack?: (thread: NativeComment) => void;
}) {
  const picker = useReactionPicker((emoji) => controller.react(thread, emoji, true),
    { workspaceId: thread.workspaceId, pageId: thread.pageId });
  const toggle = (emoji: string, reacted: boolean) => {
    if (!open) { onOpen(thread); return; }
    const left = thread.reactions.reduce((count, reaction) => count + reaction.userIds.length, 0);
    controller.react(thread, emoji, reacted);
    if (!reacted && left <= 1 && (controller.repliesByParent.get(thread.id)?.length ?? 0) === 0) onLastTakenBack?.(thread);
  };
  // Open, a chip pressed leaves the caret in the text it was opened from.
  const keepCaret = (event: MouseEvent) => {
    if (open && event.target instanceof Element && event.target.closest("[data-reaction-emoji]")) event.preventDefault();
  };
  return <div ref={entryRef} className={styles.reactionEntry} data-margin-discussion={thread.id} data-margin-reaction
    data-open={open || undefined} data-picking={picker.picker ? "" : undefined} onMouseDown={keepCaret}
    style={{ top: top ?? 0, visibility: top === undefined ? "hidden" : undefined }}>
    <CommentReactionChips reactions={thread.reactions} userId={userId} workspaceId={thread.workspaceId} canReact={canComment}
      variant="page" className={styles.reactionRow} onToggle={toggle}
      onOpenPicker={picker.open} onResolve={canComment ? () => controller.toggleResolved(thread) : undefined} />
    {picker.picker}
  </div>;
}
