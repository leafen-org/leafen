import type { CommentApi } from "@/commentApi";
import type { CommentReaction, CommentRecord } from "@/commentWire.generated";
import type { Session } from "@/types";
import type { NativeComment } from "./commentService";
import { sendInOrder } from "./ownWritesInFlight";

/**
 * What the comment service lends its reaction writes: the page's comments and
 * reactions as shown, and the way to show a change (commentService.ts).
 */
export type CommentReactionStore = {
  readonly session: Session;
  readonly transport: CommentApi;
  /** Stops a read on its way, whose older answer would undo the change shown. */
  supersedeRead(pageId: string): void;
  comments(pageId: string): readonly NativeComment[];
  pageReactions(pageId: string): PageReactionList;
  /** Shows a comment in place of the one with its id. */
  replace(pageId: string, comment: NativeComment): NativeComment;
  /** Shows a comment as the server answered it. */
  land(pageId: string, record: CommentRecord): NativeComment;
  showPageReactions(pageId: string, reactions: readonly CommentReaction[], places?: readonly string[]): void;
};

/**
 * A page's own reactions with the places of its emoji: every emoji in order,
 * told only while one keeping its place is held by no one.
 */
export type PageReactionList = {
  readonly pageReactions: readonly CommentReaction[];
  readonly pageReactionPlaces?: readonly string[];
};

/**
 * Every emoji with a place among the reactions, in order: those told and any
 * shown since. An emoji taken back goes back to its place when used again.
 */
export function reactionPlaces(reactions: readonly CommentReaction[], told: readonly string[] = []): string[] {
  return [...told, ...reactions.map((reaction) => reaction.emoji).filter((emoji) => !told.includes(emoji))];
}

/** The reactions after one person adds or takes back an emoji. */
export function reactionsAfter(
  reactions: readonly CommentReaction[],
  emoji: string,
  userId: string,
  reacted: boolean,
  places: readonly string[] = [],
): CommentReaction[] {
  const next = reactions
    .map((reaction) => {
      if (reaction.emoji !== emoji || reaction.userIds.includes(userId) === reacted) return reaction;
      return {
        emoji,
        userIds: reacted ? [...reaction.userIds, userId] : reaction.userIds.filter((id) => id !== userId),
      };
    })
    .filter((reaction) => reaction.userIds.length > 0);
  if (reacted && !next.some((reaction) => reaction.emoji === emoji)) {
    const place = places.indexOf(emoji);
    const after = place < 0 ? -1 : next.findIndex((reaction) => places.indexOf(reaction.emoji) > place);
    next.splice(after < 0 ? next.length : after, 0, { emoji, userIds: [userId] });
  }
  return next;
}

/**
 * The page's reactions after one person adds or takes back an emoji. Once no
 * one reacts there, its next reaction starts a new order.
 */
export function pageReactionsAfter(
  before: PageReactionList, emoji: string, userId: string, reacted: boolean,
): PageReactionList {
  const places = reactionPlaces(before.pageReactions, before.pageReactionPlaces);
  const next = reactionsAfter(before.pageReactions, emoji, userId, reacted, places);
  return { pageReactions: next, pageReactionPlaces: next.length > 0 ? reactionPlaces(next, places) : undefined };
}

/**
 * Adds or takes back the person's emoji on a comment. The comment shows
 * the change at once and the server's answer when it comes; a refusal
 * puts back what it showed before.
 */
export async function reactToComment(
  store: CommentReactionStore, pageId: string, comment: NativeComment, emoji: string, reacted: boolean,
) {
  store.supersedeRead(pageId);
  const current = store.comments(pageId).find((item) => item.id === comment.id) ?? comment;
  const places = reactionPlaces(current.reactions, current.reactionPlaces);
  const reactions = reactionsAfter(current.reactions, emoji, store.session.user.id, reacted, places);
  store.replace(pageId, { ...current, reactions, reactionPlaces: reactionPlaces(reactions, places) });
  try {
    // In the order pressed, so a ⌘Z right after isn't there before what it takes back.
    const response = await sendInOrder(pageId, () => store.transport.setCommentReaction(store.session, pageId, comment.id, { emoji, reacted }));
    return store.land(pageId, response.comment);
  } catch (error) {
    const latest = store.comments(pageId).find((item) => item.id === comment.id);
    if (latest) store.replace(pageId, { ...latest, reactions: current.reactions, reactionPlaces: current.reactionPlaces });
    throw error;
  }
}

/**
 * Adds or takes back the person's emoji on the page itself, as on a
 * comment: shown at once, the server's answer when it comes, and what was
 * shown before back on a refusal.
 */
export async function reactToPage(store: CommentReactionStore, pageId: string, emoji: string, reacted: boolean) {
  store.supersedeRead(pageId);
  const before = store.pageReactions(pageId);
  const after = pageReactionsAfter(before, emoji, store.session.user.id, reacted);
  store.showPageReactions(pageId, after.pageReactions, after.pageReactionPlaces);
  try {
    const response = await store.transport.setPageReaction(store.session, pageId, { emoji, reacted });
    store.showPageReactions(pageId, response.reactions, response.reactionPlaces);
  } catch (error) {
    store.showPageReactions(pageId, before.pageReactions, before.pageReactionPlaces);
    throw error;
  }
}

/**
 * Resolves the page's reactions together: they leave at once, and come back
 * on a refusal.
 */
export async function resolvePageReactions(store: CommentReactionStore, pageId: string) {
  store.supersedeRead(pageId);
  const before = store.pageReactions(pageId);
  store.showPageReactions(pageId, []);
  try {
    const response = await store.transport.resolvePageReactions(store.session, pageId);
    store.showPageReactions(pageId, response.reactions, response.reactionPlaces);
  } catch (error) {
    store.showPageReactions(pageId, before.pageReactions, before.pageReactionPlaces);
    throw error;
  }
}
