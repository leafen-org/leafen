import i18next from "i18next";
import type { CommentPageSnapshot, NativeComment } from "@/lib/commentService";
import { keepGoneThreadRepliesBy } from "@/lib/commentThreadHandover";
import type { ProductStatusSink } from "@/lib/productStatus";
import type { TextSpan } from "@/lib/types";
import { dropNewCommentKept, keptCommentDraftStore } from "./commentDraftsKept";
import { commentDraftEmpty } from "./commentModel";

/**
 * Words written in a thread's reply box outlive the thread deleted elsewhere
 * meanwhile — by another person, in another tab, by an agent — whether the
 * page's comments were read again as they were being written, the box going
 * with its thread (and with the discussion under the title, when it was the
 * last), or as the reply went and was refused: the words, kept in the
 * reply's draft (commentDraftsKept.ts), would stay where nothing shows them
 * again. They go instead
 * - to the box of the discussion going on, when only its first comment was
 *   deleted and its first reply leads it now (the server's
 *   comment_thread_handover.go), which opens if theirs was open
 *   (onReplyMoved);
 * - else to the page's own "댓글 추가" field, after any words in it, the
 *   page's discussion under its title showing that field and saying so
 *   (onPageCommentFieldAsked).
 * A thread deleted on this screen takes its reply's words with it, as asked,
 * and brings them back with it when that is taken back (⌘Z) or refused.
 * Watched where a page's comments change (CommentService publish, through
 * lib/commentThreadHandover.ts), so it holds whatever screen is drawn when
 * they do.
 */

/** Whose words came: a reply whose discussion was deleted, or a new comment whose block was. */
type Came = "reply" | "comment";
type Listener = (came: Came) => void;
/** The words and files of the replies being written that went with a thread deleted here, by thread. */
const wentAlong = new Map<string, { words: TextSpan[]; files: ReturnType<ReturnType<typeof keptCommentDraftStore>["files"]["get"]> }>();
const pageFieldAsks = new Map<string, Set<Listener>>();
const replyMoves = new Set<(from: string, to: string) => void>();

/** Calls `listener` when words come into the page's field from a reply box whose thread was deleted elsewhere. */
export function onPageCommentFieldAsked(pageId: string, listener: Listener) {
  const listeners = pageFieldAsks.get(pageId) ?? new Set<Listener>();
  pageFieldAsks.set(pageId, listeners.add(listener));
  return () => {
    listeners.delete(listener);
    if (!listeners.size) pageFieldAsks.delete(pageId);
  };
}

/** A page's discussion under its title: it shows its field and says the words came there (`say`, when given). */
export function pageCommentFieldAsked(pageId: string, show: () => void, say?: ProductStatusSink) {
  return onPageCommentFieldAsked(pageId, (came) => {
    show();
    say?.(cameToPageField(came), "error");
  });
}

const cameToPageField = (came: Came) => i18next.t(came === "reply" ? "commentsPanel:errors.replyKeptInPageField" : "commentsPanel:errors.commentKeptInPageField");

/**
 * The words and files of a new comment whose block was deleted, by this person
 * or anyone, go to the page's field in the same way, and `say` tells it where no
 * discussion under the title does. Whether there were any.
 */
export function keepGoneBlockComment(userId: string, pageId: string, blockId: string, say?: ProductStatusSink) {
  const from = keptCommentDraftStore(userId, { block: blockId, on: pageId }), into = keptCommentDraftStore(userId, { page: pageId });
  const words = from.get(), files = from.files.get().filter((file) => file.fileId);
  if (commentDraftEmpty(words) && !files.length) return false;
  dropNewCommentKept(userId, pageId, blockId);
  if (!commentDraftEmpty(words)) into.set(joined(into.get(), words));
  into.files.take(files);
  const listeners = [...pageFieldAsks.get(pageId) ?? []];
  for (const listener of listeners) listener("comment");
  if (!listeners.length) say?.(cameToPageField("comment"), "error");
  return true;
}

/** Calls `listener` when a reply's words go to the discussion that took over from its deleted first comment. */
export function onReplyMoved(listener: (from: string, to: string) => void) {
  replyMoves.add(listener);
  return () => { replyMoves.delete(listener); };
}

const joined = (before: TextSpan[], added: TextSpan[]) => commentDraftEmpty(before) ? added : commentDraftEmpty(added) ? before : [...before, { text: "\n" }, ...added];

function moveWords(userId: string, threadId: string, to: { page: string } | { reply: string }) {
  const from = keptCommentDraftStore(userId, { reply: threadId }), words = from.get();
  const files = from.files.get().filter((file) => file.fileId);
  if (commentDraftEmpty(words) && !files.length) return false;
  from.files.clear();
  from.set([]);
  const into = keptCommentDraftStore(userId, to);
  if (!commentDraftEmpty(words)) into.set(joined(into.get(), words));
  into.files.take(files);
  return true;
}

/**
 * The words of a reply refused as its thread was deleted, put back in its
 * box, the page's comments read again since (`comments`): kept in the page's
 * field as above. Says whether they were kept so, and whether a discussion
 * under the title said it (else its caller says it).
 */
export function keepGoneThreadReply(userId: string, pageId: string, threadId: string, comments: readonly NativeComment[]) {
  if (comments.some((comment) => comment.id === threadId) || !moveWords(userId, threadId, { page: pageId })) return { kept: false, said: false };
  const listeners = [...pageFieldAsks.get(pageId) ?? []];
  for (const listener of listeners) listener("reply");
  return { kept: true, said: listeners.length > 0 };
}

// The page's comments as `change` leaves them, holding them all (read whole,
// not reading), keep the reply words of the threads it takes away; a change
// made by a deletion here (`pendingDeletion` with it) takes them away with the
// thread, unless a reply took it over.
keepGoneThreadRepliesBy((userId, pageId, before: CommentPageSnapshot, change) => {
  const next = { ...before, ...change };
  for (const { id } of wentAlong.size && change.comments || []) {
    const along = wentAlong.get(id);
    if (!along || !wentAlong.delete(id)) continue;
    const into = keptCommentDraftStore(userId, { reply: id });
    into.set(joined(along.words, into.get()));
    into.files.take(along.files);
  }
  if (!change.comments || next.loading || next.hasMore || !before.comments.length) return;
  const now = new Map(next.comments.map((comment) => [comment.id, comment]));
  const deletedHere = "pendingDeletion" in change;
  let asked = false;
  for (const thread of before.comments) {
    if (thread.parentId || now.has(thread.id)) continue;
    const successor = before.comments.find((comment) => comment.parentId === thread.id && now.get(comment.id)?.parentId === null);
    if (successor) {
      if (moveWords(userId, thread.id, { reply: successor.id })) for (const listener of [...replyMoves]) listener(thread.id, successor.id);
    } else if (deletedHere) {
      const left = keptCommentDraftStore(userId, { reply: thread.id }), words = left.get(), files = left.files.get().filter((file) => file.fileId);
      if (!commentDraftEmpty(words) || files.length) wentAlong.set(thread.id, { words, files });
      left.files.clear();
      left.set([]);
    } else {
      asked = moveWords(userId, thread.id, { page: pageId }) || asked;
    }
  }
  // Told once the page's comments show as they are now, its field among them.
  if (asked) queueMicrotask(() => { for (const listener of [...pageFieldAsks.get(pageId) ?? []]) listener("reply"); });
});
