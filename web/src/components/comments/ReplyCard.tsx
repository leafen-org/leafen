import { CreatedTime } from "@/components/CreatedTime";
import { PersonAvatar } from "@/components/people/PersonAvatar";
import { useTranslation } from "react-i18next";
import type { CommentActorProfile } from "@/commentWire.generated";
import type { NativeComment } from "@/lib/commentService";
import { useCommentPowers } from "./commentPermissions";
import type { TextSpan } from "@/lib/types";
import styles from "../CommentsPanel.module.css";
import wordsStyles from "./CommentWords.module.css";
import { CommentAttachmentList } from "./CommentAttachmentList";
import { copyCommentText } from "./commentCopy";
import { CommentEditComposer, type CommentEditFiles } from "./CommentEditComposer";
import { CommentHoverActions, commentHoverHost } from "./CommentHoverActions";
import { replyMenuItems } from "./commentMenus";
import { CommentReactionChips, useReactionPicker } from "./CommentReactions";
import { useKeptCommentEdit } from "./useKeptCommentEdit";
import {
  authorLabel,
  commentAuthorFace,
  editedCommentSpans,
  renderCommentRichText,
  richTextSpans,
  spansToPlainTextSafe,
  timeLabel,
} from "./commentModel";

export function ReplyCard({
  comment,
  userId,
  actorProfiles,
  canComment,
  active,
  quiet = false,
  flat = false,
  beside = false,
  under = false,
  onEditComment,
  onAttachError,
  onDeleteComment,
  onReact,
  onCopyThreadLink,
  repliesMuted,
  onMuteReplies,
  onRemoveAttachment,
}: {
  comment: NativeComment;
  userId: string;
  actorProfiles: Readonly<Record<string, CommentActorProfile>>;
  canComment: boolean;
  active: boolean;
  /** Opened at its address: no ring on it. */
  quiet?: boolean;
  /** In its thread's column under a page's title, as its first comment. */
  flat?: boolean;
  /** In a block's card beside the page: its edit stands in a box (CommentEditComposer). */
  beside?: boolean;
  /** In a card under its block: its pictures show no tools under the pointer. */
  under?: boolean;
  onEditComment: (comment: NativeComment, spans: readonly TextSpan[], files?: CommentEditFiles) => void;
  /** A file that could not be added while editing. */
  onAttachError?: (message: string) => void;
  onDeleteComment: (comment: NativeComment) => void;
  onReact: (comment: NativeComment, emoji: string, reacted: boolean) => void;
  /** Copies the address of the thread the reply is in. */
  onCopyThreadLink: () => void;
  /** The person turned off the thread's replies' notifications. */
  repliesMuted: boolean;
  onMuteReplies: (muted: boolean) => void;
  /** Deletes one of the reply's files from it. */
  onRemoveAttachment: (comment: NativeComment, fileId: string) => void;
}) {
  const { t } = useTranslation(["commentsPanel", "common"]);
  const spans = richTextSpans(comment.body);
  const text = spansToPlainTextSafe(spans);
  const author = authorLabel(comment, userId, actorProfiles);
  const face = commentAuthorFace(comment, actorProfiles);
  const time = timeLabel(comment.createdAt);
  const powers = useCommentPowers(comment, { userId, canComment });
  const edit = useKeptCommentEdit(userId, comment, spans, powers.edit), editing = edit.draft !== null;
  const reactionPicker = useReactionPicker((emoji) => onReact(comment, emoji, true),
    { workspaceId: comment.workspaceId, pageId: comment.pageId });

  function saveEdit(files?: CommentEditFiles) {
    const next = edit.draft && editedCommentSpans(edit.draft, spans, Boolean(files?.changed));
    if (next === null) return;
    if (next) onEditComment(comment, next, files?.changed ? files : undefined);
    edit.end();
  }
  // A reply shows add reaction and "…" on hover (commentMenus.ts).
  const menu = editing || !powers.keep ? [] : replyMenuItems(t, {
    canManage: powers.edit, canDelete: powers.remove, repliesMuted, onEdit: edit.start,
    onCopyThreadLink, onMuteReplies, onDelete: () => onDeleteComment(comment),
  });

  return (
    <article
      className={`${flat ? styles.comment : styles.reply} ${commentHoverHost}`}
      role="listitem"
      aria-label={t("commentsPanel:card.replyAria", { author: author, time })}
      tabIndex={active ? -1 : undefined}
      data-comment-id={comment.id}
      data-active={active && !quiet ? "true" : undefined}
    >
      {editing ? null : <CommentHoverActions canReact={canComment} onOpenReactionPicker={reactionPicker.open} menu={menu} />}
      <PersonAvatar className={flat ? styles.avatar : styles.replyAvatar} name={author} {...face} size={24} />
      <div className={flat ? styles.commentBody : styles.replyBody}>
        <div className={styles.commentMeta}>
          <span data-person-card={face.userId || undefined}>{author}</span>
          <CreatedTime value={comment.createdAt} />
          {comment.editedAt ? <span>{t("commentsPanel:card.edited")}</span> : null}
        </div>
        {editing ? (
          <CommentEditComposer
            boxed={beside}
            draft={edit.draft ?? []} files={edit.files} caret={edit.started}
            workspaceId={comment.workspaceId}
            pageId={comment.pageId}
            held={comment.attachments}
            onAttachError={onAttachError}
            onDraft={edit.change}
            onCancel={edit.end}
            onSave={saveEdit}
          />
        ) : (
          <div className={wordsStyles.commentText} dir="auto" onCopy={copyCommentText}>
            {text ? renderCommentRichText(spans) : comment.attachments?.length ? null : t("commentsPanel:card.emptyReply")}
          </div>
        )}
        {!editing && (
          <CommentAttachmentList comment={comment} attachments={comment.attachments} canRemove={powers.edit} pictureTools={!under}
            editor={{ id: face.userId ?? "", name: author, at: comment.editedAt || comment.createdAt, bot: face.bot }}
            onRemove={(fileId) => onRemoveAttachment(comment, fileId)} />
        )}
        {!editing && (
          <CommentReactionChips reactions={comment.reactions} userId={userId} workspaceId={comment.workspaceId} canReact={canComment}
            onToggle={(emoji, reacted) => onReact(comment, emoji, reacted)} onOpenPicker={reactionPicker.open} />
        )}
      </div>
      {reactionPicker.picker}
    </article>
  );
}
