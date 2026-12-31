import { CreatedTime } from "@/components/CreatedTime";
import { PersonAvatar } from "@/components/people/PersonAvatar";
import { type ReactNode, useCallback, useLayoutEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import type { NativeComment } from "@/lib/commentService";
import { useCommentPowers } from "./commentPermissions";
import type { ProductStatusSink } from "@/lib/productStatus";
import type { TextSpan } from "@/lib/types";
import { authorLabel, commentAuthorFace, editedCommentSpans, isReactionThread, renderCommentRichText, richTextSpans } from "./commentModel";
import { CommentAttachmentList } from "./CommentAttachmentList";
import { CommentEditComposer, type CommentEditFiles } from "./CommentEditComposer";
import { CommentReactionChips } from "./CommentReactions";
import { CommentHoverActions, commentHoverHost, commentUnreadDot, suggestionSettleButtons } from "./CommentHoverActions";
import { replyMenuItems, threadMenuItems, useThreadMenuActions } from "./commentMenus";
import { discussionLine } from "./discussionListModel";
import { suggestionFacts } from "./suggestionModel";
import { SuggestionSummary, wrapSuggestionFace } from "./SuggestionSummary";
import type { useCommentsPanelController } from "./useCommentsPanelController";
import { useKeptCommentEdit } from "./useKeptCommentEdit";
import styles from "./MarginDiscussions.module.css";

type CommentsController = ReturnType<typeof useCommentsPanelController>;

/**
 * One comment of a resting margin card — its thread's first or its last
 * reply — with the comment's own buttons while it is hovered: [😊 ✓ ⋯] on the first,
 * [✓ ✕ 😊 ⋯] on an open suggestion's and
 * [😊 ⋯] on the reply, 4px over the comment's face and ending where its
 * words may, 12px inside the card. Its "…" and ✓ leave the card at rest; its
 * 😊 opens the card with the picker over it (onOpenReactionPicker,
 * restingCardReaction.tsx). Their "…" holds what an open card's does, and its edit
 * turns the comment's words into their field right there in the resting card.
 * Its reactions' chips stand 8px under its words, as an open card's, with
 * the smiley after them: a chip pressed takes the person's emoji
 * back or adds it and opens the card as a press on it does; the smiley opens
 * the card and the picker as the 😊 does, the picker centred under where it
 * stood.
 * Its files stand under its words as an open card's (CommentAttachmentList),
 * and a comment holding only files shows them with no line of words, as
 * a resting card does; a picture pressed opens the picture view and a file its
 * own way, the card staying at rest (MarginDiscussions).
 */
export function MarginRestingEntry({ comment, thread, controller, userId, canComment, canEditPage, linkTarget, onOpenReactionPicker, onStatus }: {
  comment: NativeComment;
  /** The thread's first comment; `comment` itself unless it is the thread's last reply. */
  thread: NativeComment;
  controller: CommentsController;
  userId: string;
  canComment: boolean;
  canEditPage: boolean;
  linkTarget: string;
  /** Its 😊 pressed: the picker lies beside the cards, staying as the press opens the card (restingCardReaction.tsx). */
  onOpenReactionPicker: (button: HTMLElement) => void;
  onStatus?: ProductStatusSink;
}) {
  const { t } = useTranslation(["commentsPanel", "common"]);
  const actions = useThreadMenuActions(controller, thread, linkTarget, onStatus);
  const first = comment.id === thread.id;
  const suggestion = suggestionFacts(comment);
  const isOwn = comment.authorId === userId;
  const powers = useCommentPowers(comment, { userId, canComment, openSuggestion: suggestion?.state === null });
  const spans = richTextSpans(comment.body);
  const edit = useKeptCommentEdit(userId, comment, spans, powers.edit), editDraft = edit.draft;
  const remove = () => controller.remove(comment);
  const menu = !powers.keep ? [] : first
    ? threadMenuItems(t, {
      comment,
      canEdit: powers.edit && !suggestion && !isReactionThread(comment), canDelete: powers.remove,
      onEdit: edit.start, onCopyLink: () => void actions.copyThreadLink(), onThreadState: (change) => void actions.changeThreadState(change), onDelete: remove,
    })
    : replyMenuItems(t, {
      canManage: powers.edit, canDelete: powers.remove, repliesMuted: !!thread.repliesMuted, onEdit: edit.start,
      onCopyThreadLink: () => void actions.copyThreadLink(), onMuteReplies: (muted) => void actions.changeThreadState({ repliesMuted: muted }), onDelete: remove,
    });
  const canResolve = first && canComment && (canEditPage || isOwn) && !suggestion;

  function save(files?: CommentEditFiles) {
    if (!editDraft) return;
    const next = editedCommentSpans(editDraft, spans, Boolean(files?.changed));
    if (next === null) return;
    if (next) controller.edit(comment, next, files?.changed ? files : undefined);
    edit.end();
  }

  const author = authorLabel(comment, userId, controller.actorProfiles);
  const face = commentAuthorFace(comment, controller.actorProfiles);
  const words = discussionLine(comment);
  const filesOnly = !words && !suggestion && Boolean(comment.attachments?.length);
  const keepMoreWidth = useMoreWidth();
  const more = `… ${t("commentsPanel:margin.more")}`;
  return (
    <div className={`${styles.entry} ${commentHoverHost}`} data-margin-rest-entry={comment.id}>
      {editDraft ? null : <CommentHoverActions canReact={canComment} onOpenReactionPicker={onOpenReactionPicker}
        resolve={canResolve ? { resolved: !!comment.resolved, onToggle: () => controller.toggleResolved(comment) } : undefined}
        // A suggestion's folded card leads with its accept and reject, [✓ ✕ 😊 ⋯] (suggestionSettleButtons).
        settle={first ? suggestionSettleButtons(comment, { userId, canComment, canEditPage }, (decision) => controller.settle(comment, decision)) : undefined}
        menu={menu} />}
      <span className={styles.meta}>
        {wrapSuggestionFace(suggestion, <PersonAvatar className={styles.avatar} name={author}
          {...face} size={24} />)}
        <span className={styles.author}>{author}</span>
        <CreatedTime className={styles.time} value={comment.createdAt} />
        {first && comment.unread ? <span className={commentUnreadDot} role="img" aria-label={t("commentsPanel:card.unread")} data-comment-unread /> : null}
      </span>
      {/* Under the name, beside the card's avatar; the words take their own direction, as a page's text does. */}
      <span className={styles.textIndent} data-files-only={filesOnly || undefined}>{editDraft ? (
        <CommentEditComposer boxed draft={editDraft} workspaceId={comment.workspaceId} pageId={comment.pageId} held={comment.attachments}
          onAttachError={(message) => actions.say(message, "error")}
          files={edit.files} caret={edit.started} onDraft={edit.change} onCancel={edit.end} onSave={save} />
      ) : <>
        {suggestion ? <span className={styles.text} dir="auto" data-suggestion-summary=""><SuggestionSummary facts={suggestion} /></span>
          : filesOnly ? null : <RestingWords words={words} more={more}>
            {words ? renderCommentRichText(withoutBlankEnds(spans)) : t("commentsPanel:card.emptyComment")}</RestingWords>}
        {/* A suggestion's closed card ends its line with a faint "… 더 보기", opening it as the card does. */}
        {suggestion ? <span ref={keepMoreWidth} className={styles.suggestionMore} aria-hidden="true">{more}</span> : null}
        <CommentAttachmentList comment={comment} attachments={comment.attachments} canRemove={powers.edit}
          editor={{ id: face.userId ?? "", name: author, at: comment.editedAt || comment.createdAt, bot: face.bot }}
          onRemove={(fileId) => controller.removeAttachment(comment, fileId)} />
      </>}</span>
      {editDraft ? null : <CommentReactionChips reactions={comment.reactions} userId={userId} workspaceId={comment.workspaceId} canReact={canComment}
        className={styles.restReactions} onToggle={(emoji, reacted) => controller.react(comment, emoji, reacted)} onOpenPicker={onOpenReactionPicker} />}
    </div>
  );
}

/**
 * A comment's words on a closed card: its line breaks kept, six lines at most in a box as wide as
 * its longest line; words that run past the sixth end it with a faint
 * "… 더 보기" at the box's end, the last line fading out under it
 * (MarginDiscussions.module.css), the card opening when pressed there as
 * anywhere on it. They keep their bold, links and mentions as the open card
 * draws them, a date "@내일".
 * `words` are its plain words, read again for the six lines as they change.
 */
function RestingWords({ words, more, children }: { words: string; more: string; children: ReactNode }) {
  const [clamped, setClamped] = useState(false);
  const text = useRef<HTMLSpanElement | null>(null);
  const keepMoreWidth = useMoreWidth();
  // Whether the words run past the six lines shown: checked as the box's
  // size changes, and as the words change within the same size.
  const observer = useRef<ResizeObserver | null>(null);
  const measure = useCallback((box: HTMLSpanElement | null) => {
    observer.current?.disconnect();
    observer.current = null;
    text.current = box;
    if (!box) return;
    observer.current = new ResizeObserver(() => setClamped(box.scrollHeight > box.clientHeight + 1));
    observer.current.observe(box);
  }, []);
  useLayoutEffect(() => {
    const box = text.current;
    if (box) setClamped(box.scrollHeight > box.clientHeight + 1);
  }, [words]);
  return (
    <span className={styles.wordsBox} data-clamped={clamped || undefined}>
      <span ref={measure} className={styles.text} dir="auto">{children}</span>
      {clamped ? <span ref={keepMoreWidth} className={styles.commentMore} aria-hidden="true">{more}</span> : null}
    </span>
  );
}

/**
 * Keeps a closed card's "… 더 보기" width on its line as --more-width, the
 * length its last line fades over under it
 * (MarginDiscussions.module.css): one observer per button, following the
 * language and the font as they change its width.
 */
function useMoreWidth() {
  const observer = useRef<ResizeObserver | null>(null);
  return useCallback((more: HTMLElement | null) => {
    observer.current?.disconnect();
    observer.current = null;
    const line = more?.parentElement;
    if (!more || !line) return;
    observer.current = new ResizeObserver(([entry]) => {
      const width = entry?.borderBoxSize?.[0]?.inlineSize ?? more.getBoundingClientRect().width;
      line.style.setProperty("--more-width", `${width}px`);
    });
    observer.current.observe(more);
  }, []);
}

/** A comment's spans without the blank lines and spaces at its ends, as its plain words (discussionLine) are read. */
function withoutBlankEnds(spans: readonly TextSpan[]): TextSpan[] {
  const words = spans.map((span) => ({ ...span }));
  const blank = (span: TextSpan | undefined) => Boolean(span && !span.mention && !(span.text ?? "").trim());
  while (blank(words[0])) words.shift();
  while (blank(words.at(-1))) words.pop();
  const first = words[0], last = words.at(-1);
  if (first && !first.mention) first.text = (first.text ?? "").replace(/^\s+/u, "");
  if (last && !last.mention) last.text = (last.text ?? "").replace(/\s+$/u, "");
  return words;
}
