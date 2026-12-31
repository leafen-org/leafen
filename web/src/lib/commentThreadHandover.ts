import type { GoneComment } from "./commentRemovals";
import type { CommentPageSnapshot, NativeComment } from "./commentService";

/**
 * The parts of a first comment's body that are its discussion's: what it was
 * left on. They go to the reply that takes over (the server's
 * comment_thread_handover.go).
 */
const THREAD_BODY_KEYS = ["quote", "quoteStart", "quoteEnd", "quoteField", "quoteBlocks", "propertyId", "propertyName"] as const;

function earlier(left: NativeComment, right: NativeComment) {
  const leftAt = left.createdAt ?? "", rightAt = right.createdAt ?? "";
  if (leftAt !== rightAt) return leftAt < rightAt ? -1 : 1;
  return left.id < right.id ? -1 : left.id > right.id ? 1 : 0;
}

function bodyWithThreadParts(reply: unknown, former: unknown): unknown {
  if (!reply || typeof reply !== "object") return reply;
  const next: Record<string, unknown> = { ...reply };
  const kept: Record<string, unknown> = former && typeof former === "object" ? { ...former } : {};
  for (const key of THREAD_BODY_KEYS) {
    delete next[key];
    if (key in kept) next[key] = kept[key];
  }
  return next;
}

/**
 * A page's comments once one is deleted: the comment alone goes and its
 * replies stay in their
 * discussion. A first comment's first reply takes over the discussion — its
 * place, its quote, whether it is resolved and the reader's state of it —
 * and the other replies are its replies; a reply's own replies go to its
 * parent. The server does the same and moves the discussion's marks.
 */
export function commentsAfterDelete(comments: readonly NativeComment[], deletedId: string): NativeComment[] {
  const deleted = comments.find((item) => item.id === deletedId);
  const rest = comments.filter((item) => item.id !== deletedId);
  if (!deleted) return rest;
  const replies = rest.filter((item) => item.parentId === deletedId).sort(earlier);
  const takesOver = !deleted.parentId ? replies[0] : undefined;
  const newParent = takesOver?.id ?? deleted.parentId;
  return rest.map((item) => {
    if (item === takesOver) {
      return {
        ...item,
        parentId: null,
        blockId: deleted.blockId,
        resolved: deleted.resolved,
        body: bodyWithThreadParts(item.body, deleted.body),
        repliesMuted: deleted.repliesMuted,
        markedUnread: deleted.markedUnread,
      };
    }
    return item.parentId === deletedId ? { ...item, parentId: newParent ?? null } : item;
  });
}

/**
 * A page's comments once a deletion is taken back: the comment is where it
 * was in its discussion as that stands now. Said before every comment left
 * there, it is the first again and the one first meanwhile answers it, what
 * the discussion was left on going back with its place; else it answers the
 * first. The server settles it the same way (comment_restore.go).
 */
export function commentsAfterRestore(comments: readonly NativeComment[], { comment, thread }: GoneComment): NativeComment[] {
  const rest = comments.filter((item) => item.id !== comment.id), left = rest.filter((item) => thread.includes(item.id));
  const roots = new Set(left.map((item) => item.parentId ?? item.id));
  const first = rest.find((item) => item.id === comment.parentId && !item.parentId)
    ?? rest.filter((item) => roots.has(item.id) && !item.parentId).sort(earlier)[0];
  if (!first) return [...rest, comment].sort(earlier);
  if (comment.parentId === first.id) return [...rest, { ...comment, blockId: first.blockId }].sort(earlier);
  if (earlier(comment, first) > 0) {
    return [...rest, { ...comment, parentId: first.id, blockId: first.blockId, resolved: false, body: bodyWithThreadParts(comment.body, {}) }].sort(earlier);
  }
  const back = { ...comment, parentId: null, blockId: first.blockId, resolved: first.resolved, body: bodyWithThreadParts(comment.body, first.body),
    repliesMuted: first.repliesMuted, markedUnread: first.markedUnread };
  return [...rest.map((item) => {
    if (item === first) {
      return { ...item, parentId: comment.id, resolved: false, body: bodyWithThreadParts(item.body, {}),
        originalGone: undefined, repliesMuted: undefined, markedUnread: undefined };
    }
    return item.parentId === first.id ? { ...item, parentId: comment.id } : item;
  }), back].sort(earlier);
}

/** The comment that came to begin its discussion, or no longer does, between two states of a page's comments: the server moves its revision on. */
export function handedOver(before: readonly NativeComment[], after: readonly NativeComment[]): string | undefined {
  const began = new Map(before.map(({ id, parentId }) => [id, !parentId]));
  return after.find(({ id, parentId }) => began.has(id) && began.get(id) !== !parentId)?.id;
}

type GoneThreadRepliesKeeper = (userId: string, pageId: string, before: CommentPageSnapshot, change: Partial<CommentPageSnapshot>) => void;
let keepGoneThreadReplies: GoneThreadRepliesKeeper | null = null;

/** What keeps the reply words of the threads a page's comments lose (components/comments/goneThreadReplies.ts), once loaded. */
export function keepGoneThreadRepliesBy(keeper: GoneThreadRepliesKeeper) {
  keepGoneThreadReplies = keeper;
}

/** A page's comments as `change` leaves them, the reply words of threads it takes away kept (goneThreadReplies.ts). */
export function withGoneThreadRepliesKept(userId: string, pageId: string, before: CommentPageSnapshot, change: Partial<CommentPageSnapshot>) {
  keepGoneThreadReplies?.(userId, pageId, before, change);
  return { ...before, ...change };
}
