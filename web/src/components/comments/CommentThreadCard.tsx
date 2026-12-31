import type { ProductStatusSink } from "@/lib/productStatus";
import { memo, useCallback, useRef, type MutableRefObject, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import type { CommentActorProfile } from "@/commentWire.generated";
import type { NativeComment } from "@/lib/commentService";
import { CommentCard } from "./CommentCard";
import { useCommentAttachmentDraft } from "./commentAttachmentDraft";
import type { CommentFieldHandle } from "./CommentRichField";
import { onCommentPage } from "./commentPageContext";
import { openDiscussionSide } from "./discussionSide";
import { useThreadMenuActions } from "./commentMenus";
import { threadQuote } from "./commentModel";
import { CommentQuoteWords } from "./CommentQuoteWords";
import { useShownBlockText } from "./shownBlockText";
import { suggestionFacts } from "./suggestionModel";
import { NO_REPLIES } from "./threadCardValues";
import type { useCommentsPanelController } from "./useCommentsPanelController";
import type { KeptCommentDraftStore } from "./commentDraftsKept";

type CommentsController = ReturnType<typeof useCommentsPanelController>;

type ThreadCardProps = {
  comment: NativeComment;
  userId: string;
  canEditPage: boolean;
  canComment?: boolean;
  activeCommentId?: string;
  /** The active comment was opened at its address: no ring on it. */
  activeQuiet?: boolean;
  /** Drawn beside its block, in the page's margin. */
  beside?: boolean;
  /** Drawn in a card under its block. */
  under?: boolean;
  /** Drawn in a window under a database value, its reply box a block card's. */
  inWindow?: boolean;
  /** In such a window, what names the value before its quote: its property's icon and name. */
  quoteLabel?: ReactNode;
  /** Drawn under a page's title or in a feed post's discussion, answered from a box of its own its "↩" opens. */
  flat?: boolean;
  /**
   * Flat under a page's title, the title discussion whose view its "▯ 열기"
   * opens it in (DiscussionSide): none in a feed post's discussion or "모든
   * 토론".
   */
  sideOwner?: string;
  /** Drawn in that view of its own (DiscussionSideView). */
  alone?: boolean;
  /** Listed in "All discussions", quoting where it is. */
  listed?: boolean;
  /** The listed thread last pressed or reopened. */
  selected?: boolean;
  /** Choosing a listed thread, by pressing it or reopening it. */
  onSelect?(comment: NativeComment): void;
  /** The page, or database row, the thread's link opens. */
  linkTarget: string;
  onStatus?: ProductStatusSink;
};

/**
 * A thread as the comments panel and the page's margin show it: its card
 * with the reply box, reactions, resolving and its "…" menu, all through the
 * one comments controller of the page. What the controller gives the thread
 * stays the same while the thread does (threadCardValues.ts), so the card is
 * drawn again only when its own discussion changes.
 */
export function CommentThreadCard({ controller, onStatus, ...card }: ThreadCardProps & { controller: CommentsController }) {
  // The page may hand a new status function as it draws; the card keeps one.
  const statusNow = useRef(onStatus);
  statusNow.current = onStatus;
  const status = useCallback<ProductStatusSink>((message, tone) => statusNow.current?.(message, tone), []);
  const replying = controller.replyingId === card.comment.id;
  // Its boxes ask of an "@" on the page the thread is on (commentPageContext.ts).
  return onCommentPage(card.linkTarget,
    <ThreadCard {...card} onStatus={onStatus ? status : undefined} actions={controller.threadActions}
      activeBlockId={controller.blockId} actorProfiles={controller.actorProfiles}
      replies={controller.repliesByParent.get(card.comment.id) ?? NO_REPLIES} replying={replying}
      replyDraft={controller.replyDraftOf(card.comment.id)} replyRef={controller.replyRef}
      // Only the box being written sends (CommentReplyComposer); the others' send is off anyway.
      submittingReply={replying && controller.submittingReply} filesWorkspaceId={controller.filesWorkspaceId} />
  );
}

const ThreadCard = memo(function ThreadCard({
  comment, actions, activeBlockId, actorProfiles, replies, replying, replyDraft, replyRef, submittingReply, filesWorkspaceId,
  userId, canEditPage, canComment = true, activeCommentId, activeQuiet, beside, under, inWindow, quoteLabel, flat, sideOwner, alone, listed, selected, onSelect, linkTarget, onStatus,
}: ThreadCardProps & {
  actions: CommentsController["threadActions"];
  activeBlockId?: string | null;
  actorProfiles: Readonly<Record<string, CommentActorProfile>>;
  replies: readonly NativeComment[];
  replying: boolean;
  replyDraft: KeptCommentDraftStore;
  replyRef: MutableRefObject<CommentFieldHandle | null>;
  submittingReply: boolean;
  /** Where files put in its reply go; none can be without it. */
  filesWorkspaceId?: string;
}) {
  // Listed: a comment on text quotes the text and one on a block
  // the block's text; a suggestion quotes nothing over its summary, and the page's own thread nothing, drawn as
  // under the page's title.
  // One that lost what it was left on says so in place of its words (comment_original_gone.go).
  const { t } = useTranslation("commentsPanel");
  const suggested = listed && suggestionFacts(comment) !== null;
  const textQuote = suggested ? "" : threadQuote(comment);
  const blockText = useShownBlockText(listed && !suggested && comment.blockId && !textQuote ? comment.blockId : null);
  const listedQuote = !listed ? undefined : suggested ? null : comment.originalGone ? t("originalGone")
    : textQuote ? <CommentQuoteWords body={comment.body} /> : (comment.blockId ? blockText : null) || null;
  // Listed, a thread on the page's text pressed opens its reply row with the
  // caret in it: the card does as the press says (CommentCard's openReply).
  const { say, changeThreadState, copyThreadLink } = useThreadMenuActions(actions, comment, linkTarget, onStatus);
  // The files of the reply left in its box stay with its words (commentDraftsKept.ts).
  const replyAttachments = useCommentAttachmentDraft({ workspaceId: filesWorkspaceId, pageId: linkTarget, kept: replyDraft.files, onError: (message) => say(message, "error") });
  // Under a page's title its "▯ 열기" opens it in a view of its own, drawn as
  // a thread in a block's card is — its replies in its column, its reply row
  // — under its first comment's line, by the title's discussion
  // (DiscussionSide), which keeps it there once it is resolved. The address
  // names the open view (discussionSide.ts).
  const opensSide = flat && sideOwner ? () => openDiscussionSide(comment.id, sideOwner) : undefined;

  return (
    <CommentCard
      comment={comment} activeBlockId={activeBlockId}
      userId={userId} actorProfiles={actorProfiles}
      canComment={canComment} canEditPage={canEditPage} replies={replies}
      replying={replying} replyDraft={replyDraft}
      replyRef={replyRef} submittingReply={submittingReply}
      active={comment.id === activeCommentId} activeCommentId={activeCommentId} activeQuiet={activeQuiet} beside={beside}
      under={under} inWindow={inWindow} quoteLabel={quoteLabel} flat={flat} listedQuote={listedQuote}
      selected={selected}
      onRevealAnchor={() => {
        actions.reveal(comment);
        onSelect?.(comment);
        return Boolean(listed && comment.blockId);
      }} onStartReply={() => actions.startReply(comment)}
      // A listed thread's "↩" leaves the thread chosen before it chosen.
      alone={alone} onOpenSide={opensSide}
      onReplyDraft={replyDraft.set}
      onSubmitReply={() => void actions.submitReply(comment)}
      onToggleResolved={() => {
        actions.toggleResolved(comment);
        // Reopened in the list it is chosen, and the focus stays on the button
        // pressed, now its "해결": no reply box opens under it, so what is
        // typed next is no reply, and the page and its address stay where they
        // are. In its own view the caret goes into its reply row, by its
        // card's "다시 열기" or its own button.
        if (!comment.resolved) return false;
        onSelect?.(comment);
        return Boolean(alone);
      }}
      onSettleSuggestion={(decision) => actions.settle(comment, decision)}
      onEditComment={actions.edit} onAttachError={(message) => say(message, "error")}
      onDeleteComment={actions.remove} onReact={actions.react}
      onCopyLink={() => void copyThreadLink()}
      onThreadState={(change) => void changeThreadState(change)}
      replyAttachments={replyAttachments}
      onRemoveAttachment={actions.removeAttachment}
    />
  );
});
