import { useEffect, useRef } from "react";
import { commentBlockIds } from "@/components/comments/commentQuotePlaces";
import { commentWordsHolder, inCommentWordsHolder } from "@/components/comments/commentBlockElement";
import { quoteRange } from "@/components/comments/commentModel";
import { suggestionFacts } from "@/components/comments/suggestionModel";
import { blockChangesOnTheirWay } from "@/lib/blockChangesInFlight";
import type { CommentService, NativeComment } from "@/lib/commentService";

// How long the page waits after its words changed before reading its
// discussions again: the change reaches the server first (the room sends it
// at once, or once the block changes made before it here are saved).
const SERVER_HOLDS_MS = 400;
// Reads asked for one discussion's words gone or back, till they change again.
const ASKS = 2;

/**
 * A discussion on words that lost them — taken out here or by someone else,
 * or the blocks they or a block's own discussion stood on taken out whole —
 * stands among the page's discussions with no card beside the text and its
 * words no longer quoted (comment_original_gone.go), its card beside the
 * text leaving at once as the words are taken out: the server
 * says so as it reads the page's discussions (originalGone), and every place
 * that shows them follows what it says — the margin's cards, a block's mark,
 * a discussion opened at its address. The page as drawn tells when that
 * changes: once a discussion's words have been seen marked, their mark gone
 * from every block it was left on that is drawn reads the discussions again,
 * and so does its mark drawn again (an undo) on one the server said lost
 * them, or its blocks seen drawn all gone from the page. Before, the card
 * stayed beside the emptied block till the page was opened again, and its
 * address opened it quoting the words taken out; a block taken out whole
 * left its card hidden in the margin, which its address opened unseen.
 */
export function useDiscussionWordsFollowed(pageId: string, service: CommentService | null, comments: readonly NativeComment[] | undefined) {
  // Discussions whose words were seen marked, what each asked the server last
  // (whether its words were gone) and how many times, and the read asked
  // for: kept while the page's discussions are read again, which draws this
  // anew. A read that came before the change reached the server is asked
  // again, once.
  const kept = useRef({ pageId, seen: new Set<string>(), asked: new Map<string, { gone: boolean; times: number }>(), timer: 0, reading: false,
    recheck: undefined as (() => void) | undefined });
  if (kept.current.pageId !== pageId) kept.current = { pageId, seen: new Set(), asked: new Map(), timer: 0, reading: false, recheck: undefined };
  useEffect(() => () => { if (kept.current.timer) window.clearTimeout(kept.current.timer); }, []);
  useEffect(() => {
    if (!service || !comments || typeof document === "undefined") return;
    const watched = comments.filter((comment) => comment.blockId && !comment.parentId && !comment.resolved && suggestionFacts(comment) === null);
    if (watched.length === 0) return;
    const { seen, asked } = kept.current, state = kept.current;
    let frame = 0, after = 0;
    const check = () => {
      after = 0;
      // A read on its way is checked once it is in.
      if (state.timer || state.reading) return;
      let ask = false;
      for (const thread of watched) {
        const holders = commentBlockIds(thread).map(commentWordsHolder).filter((holder): holder is HTMLElement => holder !== null);
        // Not drawn — a closed toggle's, a block far down not drawn yet — says nothing, unless it was seen drawn:
        // its blocks taken out whole read the discussions again too (a toggle closed over it asks at most ASKS times).
        if (holders.length === 0 && !seen.has(thread.id)) continue;
        // A discussion on a block, not words in it, is there while the block is.
        const marked = holders.length > 0 && (quoteRange(thread.body) === null || holders.some((holder) =>
          [...holder.querySelectorAll(`[data-comment-id~="${CSS.escape(thread.id)}"]`)].some((mark) => inCommentWordsHolder(mark, holder))));
        if (marked) seen.add(thread.id);
        const gone = !marked;
        const before = asked.get(thread.id);
        // Once the page and the server agree, the next change asks afresh.
        if (gone === Boolean(thread.originalGone)) { asked.delete(thread.id); continue; }
        if (gone && !seen.has(thread.id) || before?.gone === gone && before.times >= ASKS) continue;
        asked.set(thread.id, { gone, times: before?.gone === gone ? before.times + 1 : 1 });
        ask = true;
      }
      if (ask) state.timer = window.setTimeout(read, SERVER_HOLDS_MS);
    };
    // The block changes this tab made to the page, on their way, are saved
    // first, and the text written with or after them has its moment to follow
    // (lib/textBehindBlockChanges.ts): a read before then spends an ask on the
    // page as the server had it, however long a slow server takes to save.
    const read = () => {
      state.timer = 0;
      state.reading = true;
      const ahead = blockChangesOnTheirWay(pageId);
      if (ahead.length) {
        void Promise.all(ahead.map((change) => change.saved)).then(() => {
          state.reading = false;
          state.timer = window.setTimeout(read, SERVER_HOLDS_MS);
        });
        return;
      }
      void service.load(pageId, true).catch(() => {}).finally(() => { state.reading = false; state.recheck?.(); });
    };
    // Looked at once the frame a change draws is painted: a key pressed in the
    // page paints first, whatever the page's discussions are.
    const schedule = () => {
      if (!frame && !after) frame = window.requestAnimationFrame(() => { frame = 0; after = window.setTimeout(check); });
    };
    state.recheck = schedule;
    // Whatever changes in the page's editor, wherever it is drawn and however
    // often it is drawn anew. Each of the page's blocks carries the page's id
    // (BlockFrame), so a root found by it was the first block alone, and words
    // taken out of any other were seen only when something else looked again
    // (2026-12-02: 2 of 6 cards stayed by their emptied words).
    const editor = `[data-editor-page="${CSS.escape(pageId)}"]`;
    const observer = new MutationObserver((records) => {
      if (records.some(({ target }) => (target instanceof Element ? target : target.parentElement)?.closest(editor))) schedule();
    });
    observer.observe(document.body, { childList: true, subtree: true, characterData: true, attributes: true, attributeFilter: ["data-comment-id"] });
    schedule();
    return () => {
      observer.disconnect();
      if (frame) window.cancelAnimationFrame(frame);
      if (after) window.clearTimeout(after);
      if (state.recheck === schedule) state.recheck = undefined;
    };
  }, [comments, pageId, service]);
}
