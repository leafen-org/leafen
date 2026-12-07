import { useEffect } from "react";
import type { CommentService } from "@/lib/commentService";
import { commentLinkTarget } from "@/lib/commentLinkTargets";
import { motionSafeScrollBehavior } from "@/lib/motion";
import { pageHref } from "@/lib/navigation";
import { openedInApp } from "@/lib/router";
import { requestEditorBlockSelection } from "@/components/editor/editorCommands";
import { commentBlockElement } from "./commentBlockElement";
import { openComments } from "./commentPanelEvents";
import { noteGoneDiscussionLink } from "./GoneDiscussionCard";
import { unfoldAround, whenBlockDrawn } from "./foldedDiscussions";
import { openTogglesAroundBlock } from "@/components/editor/foldedBlocks";
import { viewsWaiting } from "@/components/editor/NativeEditorContent";
import { serverUrl } from "@/lib/serverOrigin";

// A thread's address, as Notion's "Copy link" (seen 2026-09-30): the page
// with the thread named in the fragment, which opens the page and that
// discussion. Comment notifications link a comment the same way, and an
// address whose comment was deleted since opens that comment's discussion
// while it is there; a block's discussion deleted whole opens at its block,
// chosen, with a card saying none is left (GoneDiscussionCard), and a page's
// opens nothing, as Notion's (seen 2026-11-21).

const COMMENT_LINK = /^#comment-(.+)$/u;
const BLOCK_WAIT_MS = 3_000;
// What a copied link says of itself, as Notion's (?source=copy_link).
const COPIED = "copy_link";

/**
 * The address "링크 복사" gives the thread whose first comment is
 * `rootCommentId`. It says it was copied, as Notion's copied discussion link
 * does: one opened from it chooses a block's discussion's block and gives no
 * field the caret, as a page loaded at a notice's address does (useCommentLinkOpen).
 */
export function commentThreadLink(pageId: string, rootCommentId: string) {
  return serverUrl(`${pageHref(pageId, new URLSearchParams({ source: COPIED }))}#comment-${encodeURIComponent(rootCommentId)}`);
}

/** Whether the page was opened at a copied link, which then leaves the address, as Notion's. */
function openedAtCopiedLink() {
  const address = new URL(window.location.href);
  if (address.searchParams.get("source") !== COPIED) return false;
  address.searchParams.delete("source");
  window.history.replaceState(window.history.state, "", `${address.pathname}${address.search}${address.hash}`);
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
    let blockTimer: ReturnType<typeof setTimeout> | undefined;
    const comments = () => service.getSnapshot(pageId).comments;

    async function open(inApp: boolean) {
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
        revealBlock(goneBlockId, Date.now(), true, false);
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
      // its words drawn, as Notion's (seen 2026-12-02 in Chrome at 1440, two
      // tabs at different times: a copied discussion link into a closed
      // toggle, opened in a new tab, opened the toggle, brought its line into
      // view and opened its card beside its words). Before, its card opened
      // unseen in the margin, the toggle left shut.
      // A block drawn only later is unfolded as it is found (revealBlock).
      // A block a closed toggle's lines hold isn't drawn: its toggles are the page's editor's (foldedBlocks.ts).
      const folded = root.blockId ? commentBlockElement(root.blockId) : null;
      const unfolded = Boolean(root.blockId && (folded ? unfoldAround(folded) : openTogglesAroundBlock(root.blockId)));
      if (root.blockId && unfolded) {
        const blockId = root.blockId;
        await new Promise((drawn) => whenBlockDrawn(blockId, drawn));
        if (cancelled) return;
      }
      // A block's discussion opened at a copied link, or at any address the
      // page was loaded with, chooses its block, its card open with no field
      // given the caret, what is typed going nowhere; gone to in the app — a
      // notice pressed in the inbox, the address's discussion changed on the
      // open page — it does so beside a wide page's text, and on a page with no
      // room beside it opens its card under the block with the caret in the
      // reply field, the block not chosen. As Notion's (seen 2026-12-02 in
      // Chrome dark, judged after opening only by the screen and one letter
      // typed: a copied link in three tabs at 1440; a reply's notice pressed in
      // the inbox and its address loaded in a new tab, each twice at 1440 and
      // twice at 1024).
      const chosen = copied || atLoad;
      const beside = openComments({ pageId, blockId: root.blockId || null, activeCommentId: comment.id, quiet: true,
        ...(root.blockId ? { linkedThreadId: root.id, ...(chosen ? { chosen } : {}) } : {}) });
      // Opened at its address — a notice's, a copied link — the thread is read, as Notion's (seen 2026-11-07):
      // a page's own at once, a block's when its window closes (useCommentsPanelController).
      if (root.unread && !root.blockId) void service.setThreadState(pageId, root, { unread: false }).catch(() => {});
      if (root.blockId) revealBlock(root.blockId, Date.now(), chosen || beside, unfolded);
    }

    // The block may render after the discussion opens; one drawn then inside
    // closed toggles has them pressed open, once (`unfolded`: pressed again
    // before they are drawn open, they would close). A discussion deleted
    // whole leaves its block chosen (`choose`), as Notion's, and so does one
    // opened as above.
    function revealBlock(blockId: string, since: number, choose: boolean, unfolded: boolean) {
      const block = commentBlockElement(blockId);
      if (block?.getClientRects().length) {
        block.scrollIntoView({ behavior: motionSafeScrollBehavior(), block: "center", inline: "nearest" });
        // A table row's discussion scrolls to its row's cells; the row is no block to choose.
        if (choose && !block.hasAttribute("data-table-cell")) requestEditorBlockSelection(blockId, false, block);
        return;
      }
      if (!unfolded) unfolded = block ? unfoldAround(block) > 0 : openTogglesAroundBlock(blockId);
      // A long toggle's lines are drawn a part a frame as it opens.
      if (!cancelled && (Date.now() - since < BLOCK_WAIT_MS || viewsWaiting())) blockTimer = setTimeout(() => revealBlock(blockId, since, choose, unfolded), 100);
    }

    const onHashChange = () => void open(true);
    void open(false);
    window.addEventListener("hashchange", onHashChange);
    return () => {
      cancelled = true;
      if (blockTimer) clearTimeout(blockTimer);
      window.removeEventListener("hashchange", onHashChange);
    };
  }, [pageId, service]);
}
