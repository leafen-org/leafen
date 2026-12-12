import { useEffect, useRef } from "react";
import type { NativeComment } from "@/lib/commentService";
import { noteDiscussionWordsPlace } from "./anchoredCardPlace";
import { commentWordsHolder } from "./commentBlockElement";
import { openComments } from "./commentPanelEvents";

/**
 * A margin card open when its discussion's words are all taken out stays
 * open: the margin
 * lets it go with its words (MarginDiscussions, comment_original_gone.go),
 * and it stands on in a block's card under where they stood as it opened —
 * 480 wide, centred on them, 4px under them, there though the text moves back
 * to the page's middle as the margin empties — quoting the words taken out,
 * its field "댓글 추가" (CommentsPanel). The caret stays in the text and what
 * is typed goes on there; arrows leave it open; a press beside it or Escape
 * closes it. A card only resting or marked when the words went goes with
 * them.
 *
 * Its words back while that card still stands — an undo, someone's edit
 * undone — the discussion has one card again, open beside them as it was
 * before they went, the caret left in the text: before, its margin card came
 * back resting and the card under the words stood on too, two cards for one
 * discussion. Leafen's undo keeps working with the card open.
 */
export function useWordsGoneCard(pageId: string, openId: string | null, threads: readonly NativeComment[],
  comments: readonly NativeComment[], letGo: () => void) {
  const latest = useRef(threads); latest.current = threads;
  // The discussions sent to stand in a card under where their words stood.
  const standing = useRef(new Set<string>());
  // Where the open card's words stand as it opens.
  useEffect(() => {
    const thread = openId ? latest.current.find((candidate) => candidate.id === openId) : undefined;
    if (openId && thread?.blockId) noteDiscussionWordsPlace(openId, thread.blockId);
  }, [openId]);
  useEffect(() => {
    if (!openId || threads.some((thread) => thread.id === openId)) return;
    const gone = comments.find((comment) => comment.id === openId);
    if (!gone?.originalGone || gone.resolved || !gone.blockId) return;
    letGo();
    // Its block taken out whole leaves nothing to stand under: the card goes with it.
    if (!commentWordsHolder(gone.blockId)) return;
    standing.current.add(gone.id);
    openComments({ pageId, blockId: gone.blockId, threadIds: [gone.id], wordsGone: true });
  }, [comments, letGo, openId, pageId, threads]);
  useEffect(() => {
    for (const id of standing.current) {
      const back = threads.find((thread) => thread.id === id);
      if (!back) continue;
      standing.current.delete(id);
      // As its words pressed open it: the margin takes it, and the card under them closes (useMarginCompose).
      if (back.blockId && wordsGoneCardStands(id)) openComments({ pageId, blockId: back.blockId, threadIds: [id] });
    }
  }, [pageId, threads]);
}

/** Whether a discussion's card under where its words stood is open still: a press beside it or Escape closes it. */
function wordsGoneCardStands(threadId: string) {
  return document.querySelector(`[data-comments-mode="block-card"] [data-comment-id="${CSS.escape(threadId)}"]`) !== null;
}
