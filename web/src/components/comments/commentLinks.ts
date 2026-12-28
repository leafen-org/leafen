import { useEffect } from "react";
import type { CommentService } from "@/lib/commentService";
import { commentLinkTarget } from "@/lib/commentLinkTargets";
import { pageHref } from "@/lib/navigation";
import { openedInApp } from "@/lib/router";
import { openComments } from "./commentPanelEvents";
import { noteGoneDiscussionLink } from "./GoneDiscussionCard";
import { revealDiscussion, unfoldDiscussionBlock } from "./discussionPlace";
import { replaceShownAddress } from "@/lib/screenLeaveAsks";
import { serverUrl } from "@/lib/serverOrigin";
import { askPageNotifyMenu, PAGE_NOTIFICATIONS_LINK } from "./pageNotifyMenuAsk";

// A thread's address: the page
// with the thread named in the fragment, which opens the page and that
// discussion. Comment notifications link a comment the same way, and an
// address whose comment was deleted since opens that comment's discussion
// while it is there; a block's discussion deleted whole opens at its block,
// chosen, with a card saying none is left (GoneDiscussionCard), and a page's
// opens nothing.

const COMMENT_LINK = /^#comment-(.+)$/u;
// What a copied link says of itself (?source=copy_link).
const COPIED = "copy_link";

/**
 * The address "링크 복사" gives the thread whose first comment is
 * `rootCommentId`. It says it was copied: one opened from it chooses a block's discussion's block and gives no
 * field the caret, as a page loaded at a notice's address does (useCommentLinkOpen).
 */
export function commentThreadLink(pageId: string, rootCommentId: string) {
  return serverUrl(`${pageHref(pageId, new URLSearchParams({ source: COPIED }))}#comment-${encodeURIComponent(rootCommentId)}`);
}

/** Whether the page was opened at a copied link, which then leaves the address. */
function openedAtCopiedLink() {
  const address = new URL(window.location.href);
  if (address.searchParams.get("source") !== COPIED) return false;
  address.searchParams.delete("source");
  replaceShownAddress(`${address.pathname}${address.search}${address.hash}`);
  return true;
}

function linkedCommentId() {
  const match = COMMENT_LINK.exec(window.location.hash);
  if (!match) return null;
  try {
    return decodeURIComponent(match[1]);
  } catch {
    return null;
  }
}

/**
 * Opening a page (or a database row's page, keyed by the row) at a
 * comment's address opens that comment's discussion with the comment in
 * view, and brings a block's discussion's block into view.
 */
export function useCommentLinkOpen(service: CommentService | null, pageId: string) {
  useEffect(() => {
    if (!service) return;
    let cancelled = false;
    let stopReveal: (() => void) | undefined;
    const comments = () => service.getSnapshot(pageId).comments;

    async function open(inApp: boolean) {
      stopReveal?.();
      // The page's notification settings: its discussions, their bell's menu open (pageNotifyMenuAsk.ts).
      if (window.location.hash === PAGE_NOTIFICATIONS_LINK) {
        replaceShownAddress(`${window.location.pathname}${window.location.search}`);
        askPageNotifyMenu(pageId);
        openComments({ pageId, all: true });
        return;
      }
      const linkedId = linkedCommentId();
      if (!linkedId || !service) return;
      // Loaded at the address — a new tab, a reload, a link from outside — rather than gone to in the app.
      const atLoad = !inApp && !openedInApp();
      const copied = openedAtCopiedLink();
      const find = (commentId: string) => comments().find((comment) => comment.id === commentId);
      // The page's comments are read whole (commentPageReads.ts); a read left partway is finished.
      const seek = async (commentId: string, restart: boolean) => {
        await service.load(pageId, restart).catch(() => {});
        if (!cancelled && !find(commentId)) await service.loadMore(pageId).catch(() => {});
      };
      await seek(linkedId, false);
      // A comment newer than the list read here, such as one an update links
      // to on the open page, is read again before it is given up.
      if (!cancelled && !find(linkedId)) await seek(linkedId, true);
      // A deleted comment's address opens its discussion as it is now, led by
      // the reply that took it over, or the block a discussion deleted whole
      // was left on (commentLinkTargets.ts).
      const discussionNow = async (): Promise<{ comment?: ReturnType<typeof find>; goneBlockId?: string }> => {
        const now = cancelled ? null : await commentLinkTarget(service, pageId, linkedId);
        if (!now?.commentId) return { goneBlockId: now?.blockId };
        if (!cancelled && !find(now.commentId)) await seek(now.commentId, true);
        return { comment: find(now.commentId) };
      };
      const linked = find(linkedId);
      const { comment, goneBlockId } = linked ? { comment: linked, goneBlockId: undefined } : await discussionNow();
      if (cancelled) return;
      if (!comment) {
        if (!goneBlockId) return;
        noteGoneDiscussionLink(linkedId);
        openComments({ pageId, blockId: goneBlockId, activeCommentId: linkedId, quiet: true });
        stopReveal = revealDiscussion({ blockId: goneBlockId }, { choose: true });
        return;
      }
      const root = comment.parentId ? comments().find((item) => item.id === comment.parentId) ?? comment : comment;
      // One left on words or a block taken out since stands nowhere on the
      // page: it opens among all the page's discussions, where it stands
      // open, saying its words were taken out (2026-12-02: a reply's notice
      // opened nothing).
      if (root.originalGone) {
        openComments({ pageId, all: true, activeCommentId: comment.id, quiet: true });
        return;
      }
      // One a closed toggle hides opens once the toggles around it are open and
      // its words drawn. Before, its card opened
      // unseen in the margin, the toggle left shut.
      // A block drawn only later is unfolded as it is found (revealDiscussion).
      const unfolding = root.blockId ? unfoldDiscussionBlock(root.blockId) : false, unfolded = Boolean(unfolding);
      if (unfolding) await unfolding;
      if (cancelled) return;
      // A block's discussion opened at a copied link, or at any address the
      // page was loaded with, chooses its block, its card open with no field
      // given the caret, what is typed going nowhere; gone to in the app — a
      // notice pressed in the inbox, the address's discussion changed on the
      // open page — it does so beside a wide page's text, and on a page with no
      // room beside it opens its card under the block with the caret in the
      // reply field, the block not chosen.
      const chosen = copied || atLoad;
      // A resolved one has no card beside the text: its card opens under its block at any width.
      const beside = openComments({ pageId, blockId: root.blockId || null, activeCommentId: comment.id, quiet: true,
        ...(root.blockId ? { ...(root.resolved ? {} : { linkedThreadId: root.id }), ...(chosen ? { chosen } : {}) } : {}) });
      // Opened at its address — a notice's, a copied link — the thread is read:
      // a page's own at once, a block's when its window closes (useCommentsPanelController).
      if (root.unread && !root.blockId) void service.setThreadState(pageId, root, { unread: false }).catch(() => {});
      if (root.blockId) stopReveal = revealDiscussion({ blockId: root.blockId, threadId: root.id }, { choose: chosen || beside, unfolded });
    }

    const onHashChange = () => void open(true);
    void open(false);
    window.addEventListener("hashchange", onHashChange);
    return () => {
      cancelled = true;
      stopReveal?.();
      window.removeEventListener("hashchange", onHashChange);
    };
  }, [pageId, service]);
}
