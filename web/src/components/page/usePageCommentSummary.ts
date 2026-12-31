import type { ProductStatusSink } from "@/lib/productStatus";
import { useEffect, useMemo, useSyncExternalStore } from "react";
import i18next from "i18next";
import { api } from "@/api";
import { userErrorToast } from "@/lib/settingsErrors";
import {
  commentServiceFor,
  databaseRowCommentServiceFor,
  type CommentPageSnapshot,
  type NativeComment,
} from "@/lib/commentService";
import type { Session } from "@/types";
import { commentPropertyId, quoteRange } from "@/components/comments/commentModel";
import { discussionShownWhole, latestRepliesOf } from "@/components/comments/discussionListModel";
import { isGuestMFARequired } from "@/lib/guestMFARequired";
import { commentReadGone } from "@/components/comments/commentRefusal";

/**
 * A page's discussions from its comments: each thread's first comment
 * (a database page's property threads too, listed with the rest though they
 * stand by their lines; those only
 * reacted to count for the bar's button, but its lists leave them out —
 * listedDiscussions), each one's
 * latest reply, which its line shows, and its
 * replies. The bar's "토론" for members and a web link's visitors alike.
 */
export function pageDiscussions(comments: readonly NativeComment[]) {
  const threads = comments.filter((comment) => !comment.parentId);
  const replies = new Map<string, NativeComment[]>();
  for (const comment of comments) {
    if (comment.parentId) replies.set(comment.parentId, [...(replies.get(comment.parentId) ?? []), comment]);
  }
  return {
    threads, discussions: threads,
    latestReplies: latestRepliesOf(comments),
    replies: replies as ReadonlyMap<string, readonly NativeComment[]>,
  };
}

const EMPTY_COMMENT_SUMMARY: CommentPageSnapshot = Object.freeze({
  actorProfiles: Object.freeze({}),
  comments: Object.freeze([]),
  error: null,
  hasMore: false,
  loading: false,
  pageReactions: Object.freeze([]),
  pendingDeletion: null,
  sourceRevision: null,
});

/**
 * A page's discussions as its top bar shows them: whether it has any, open or
 * resolved, which is when the bar offers its comments, and how many of
 * its own are open. A database page's are read through its row.
 */
export function usePageCommentSummary({
  onStatus,
  pageId,
  row = false,
  session,
}: {
  onStatus?: ProductStatusSink;
  pageId?: string;
  row?: boolean;
  session?: Session;
}) {
  const service = useMemo(
    () => session ? (row ? databaseRowCommentServiceFor : commentServiceFor)(session, api) : null,
    [row, session],
  );
  const subscribe = useMemo(
    () => (listener: () => void) => (
      service && pageId ? service.subscribe(pageId, listener) : () => {}
    ),
    [pageId, service],
  );
  const getSnapshot = useMemo(
    () => () => service && pageId ? service.getSnapshot(pageId) : EMPTY_COMMENT_SUMMARY,
    [pageId, service],
  );
  const snapshot = useSyncExternalStore(subscribe, getSnapshot, getSnapshot);

  useEffect(() => {
    if (!service || !pageId) return;
    void service.load(pageId).catch(() => {});
  }, [pageId, service]);

  useEffect(() => {
    if (!snapshot.error || !onStatus) return;
    // A guest asked for 2-step verification sees the page's screen for it, not this refusal,
    // and so does one whose page is no longer theirs (the card saying so).
    if (isGuestMFARequired(snapshot.error) || commentReadGone(snapshot.error)) return;
    const text = userErrorToast(snapshot.error, i18next.t("commentsPanel:errors.loadFailed"));
    if (text) onStatus(text, "error");
  }, [onStatus, snapshot.error]);

  const { threads, discussions, latestReplies, replies } = pageDiscussions(snapshot.comments);
  const openByProperty = new Map<string, number>();
  const wholeValueProperties = new Set<string>();
  const wordThreads: string[] = [];
  for (const comment of threads) {
    const propertyId = commentPropertyId(comment.body);
    if (!propertyId || comment.resolved) continue;
    openByProperty.set(propertyId, (openByProperty.get(propertyId) ?? 0) + 1 + (replies.get(comment.id)?.length ?? 0));
    if (!quoteRange(comment.body)) wholeValueProperties.add(propertyId);
    else wordThreads.push(comment.id);
  }
  return {
    any: discussions.length > 0,
    /**
     * Whether the bar offers them: a database page whose only discussions
     * are on its properties' values has them by their lines, "💬 N", and no
     * button over it until the page or its text has one.
     */
    offered: discussions.some((comment) => !commentPropertyId(comment.body)),
    /**
     * An open discussion is unread to the reader (lib/commentThreadUnread.ts):
     * the top bar's comments mark it — but for one shown whole
     * under the title (discussionShownWhole).
     */
    unread: discussions.some((comment) => !comment.resolved && comment.unread && !discussionShownWhole(comment, replies.get(comment.id))),
    open: discussions.filter((comment) => !comment.blockId && !commentPropertyId(comment.body) && !comment.resolved).length,
    /** The page's own reactions, which keep its discussion under its title too (usePageDiscussionPlace). */
    reactions: snapshot.pageReactions.length,
    /** Every discussion's first comment, on the page, its blocks, its text or a database page's properties. */
    discussions,
    /** Every thread's first comment, a database page's property threads too. */
    threads,
    /** Each discussion's latest reply, by its first comment. */
    latestReplies,
    /** Each discussion's replies, by its first comment. */
    replies,
    /**
     * How many comments, replies too, the open threads on each of a database
     * page's properties hold: its line's "💬 N".
     */
    openByProperty,
    /** The properties with an open thread on their whole value, which tints it; a thread on some words marks those. */
    wholeValueProperties: wholeValueProperties as ReadonlySet<string>,
    /** The open threads on some of a property's words, whose marks show (CellCommentMarks). */
    wordThreads: wordThreads as readonly string[],
    actorProfiles: snapshot.actorProfiles,
  };
}
