import type { CommentApi } from "@/commentApi";
import type { CommentDeletionRecord, CommentRecord } from "@/commentWire.generated";
import type { Session } from "@/types";
import type { NativeComment } from "./commentService";
import { commentsAfterDelete, commentsAfterRestore, handedOver } from "./commentThreadHandover";
import { newId } from "./ids";
import { sendInOrder } from "./ownWritesInFlight";

/** A comment deleted here: as it was, what the server has said of it since, and the comments of its discussion. */
export type GoneComment = { comment: NativeComment; thread: readonly string[] };

/** What the comment service lends its deletions and their taking back (commentService.ts). */
export type CommentRemovalStore = {
  readonly session: Session;
  readonly transport: CommentApi;
  /** The comments deleted here, by ID, until they come back. */
  readonly gone: Map<string, GoneComment>;
  /** Stops a read on its way, whose older answer would undo the change shown. */
  supersedeRead(pageId: string): void;
  comments(pageId: string): readonly NativeComment[];
  /** Shows the page's comments; with `deletedHere`, the threads they lose were deleted here. */
  show(pageId: string, comments: readonly NativeComment[], deletedHere?: boolean): void;
  /** Keeps what the server says of a comment, shown or gone. */
  land(pageId: string, record: CommentRecord): NativeComment;
  /** The server handed a discussion over to a comment, or back from it, and moved its revision on. */
  movedOn(pageId: string, commentId: string | undefined): void;
  deleting(pageId: string, deletion: CommentDeletionRecord): void;
  /** Reads the page's comments again where a refusal asks for it, and throws it. */
  refused(pageId: string, error: unknown): Promise<never>;
};

/** The comment as last known, shown or gone. */
const known = (store: CommentRemovalStore, pageId: string, id: string) =>
  store.comments(pageId).find((comment) => comment.id === id) ?? store.gone.get(id)?.comment;

function takeOff(store: CommentRemovalStore, pageId: string, comment: NativeComment) {
  const comments = store.comments(pageId), first = comment.parentId ?? comment.id;
  const gone: GoneComment = { comment, thread: comments.filter(({ id, parentId }) => id !== comment.id && (id === first || parentId === first)).map(({ id }) => id) };
  const after = commentsAfterDelete(comments, comment.id);
  store.gone.set(comment.id, gone);
  store.show(pageId, after, true);
  return { gone, handed: handedOver(comments, after) };
}

function putBack(store: CommentRemovalStore, pageId: string, gone: GoneComment) {
  const comments = store.comments(pageId), after = commentsAfterRestore(comments, gone);
  store.gone.delete(gone.comment.id);
  store.show(pageId, after);
  return handedOver(comments, after);
}

/**
 * Deletes a comment alone, its replies staying in their discussion. It goes at
 * once and to the server in the order of the page's other comment changes —
 * one just sent after it was sent —, and comes back on a refusal. `undoable`:
 * the server keeps it for a while for whoever deleted it, under `requestId`.
 */
export async function removeComment(
  store: CommentRemovalStore, pageId: string, comment: NativeComment, { requestId = newId(), undoable = false } = {},
) {
  store.supersedeRead(pageId);
  const { gone, handed } = takeOff(store, pageId, known(store, pageId, comment.id) ?? comment);
  try {
    const response = await sendInOrder(pageId, async () => {
      const now = known(store, pageId, comment.id);
      // Refused as it was sent, there is none to delete.
      return now ? store.transport.deleteComment(store.session, pageId, comment.id, {
        requestId, expectedRevision: now.revision, ...(undoable ? { undoable } : {}),
      }) : null;
    });
    if (!response) return;
    // Only now: a change to it sent before this goes with the revision it had.
    store.movedOn(pageId, handed);
    store.deleting(pageId, response.deletion);
  } catch (error) {
    if (store.gone.get(comment.id) === gone) putBack(store, pageId, gone);
    return store.refused(pageId, error);
  }
}

/**
 * Takes back the person's own deletion of a comment, by the request that
 * deleted it: it shows again at once, in its place in its discussion as that
 * stands now, and goes again if the server refuses.
 */
export async function restoreComment(store: CommentRemovalStore, pageId: string, commentId: string, undoes: string) {
  store.supersedeRead(pageId);
  const gone = store.gone.get(commentId), handed = gone && putBack(store, pageId, gone);
  try {
    const response = await sendInOrder(pageId, () =>
      store.transport.restoreComment(store.session, pageId, commentId, { requestId: newId(), undoes }));
    store.movedOn(pageId, handed);
    return store.land(pageId, response.comment);
  } catch (error) {
    const shown = store.comments(pageId).find(({ id }) => id === commentId);
    if (shown) takeOff(store, pageId, shown);
    return store.refused(pageId, error);
  }
}
