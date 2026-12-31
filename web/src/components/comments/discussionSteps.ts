import i18next from "i18next";
import { commentErrorCodes, type CommentBody, type CommentReaction } from "@/commentWire.generated";
import { noteChangeStep } from "@/components/editor/pageChangeSteps";
import type { SuggestionDecision } from "@/lib/commentPatches";
import { ReactionsResolvedElsewhere } from "@/lib/commentReactions";
import type { CommentService, CommentToSend, NativeComment } from "@/lib/commentService";
import { errorField } from "@/lib/errorField";
import { newId } from "@/lib/ids";
import type { ProductStatusSink } from "@/lib/productStatus";
import { isReactionThread, keptCommentBody } from "./commentModel";
import { commentChangeRefusal } from "./commentRefusal";

// What a person does to a discussion — sends a comment or a reply, deletes
// one, edits it or takes a file off it, resolves or reopens the thread,
// accepts or rejects a suggestion — and the reactions they give, to a comment,
// to words or to the page, wherever its button is — its card in the margin,
// under the title, in the list or its own view —, is one step of the history
// ⌘Z takes from (pageChangeSteps.ts): ⌘Z after a ✓ opens it again and ⌘⇧Z
// resolves it, each shown at the key. Not a step, the ✓ stayed and ⌘Z took the
// words typed before it, often out of sight, with nothing said.
//
// It takes back what was done here alone. A discussion since opened,
// resolved anew, edited or deleted elsewhere stays as it is, said so, and the
// step goes, so the next ⌘Z takes the one before. Refused for good it goes
// too; the server out of reach, it stands for the next ⌘Z.

type Where = { service: CommentService; target: string; say: ProductStatusSink };
type Thread = Where & { id: string };
type Turning = {
  /** What turns it one way or the other, as things are now, or why it isn't to be turned. */
  now: (forward: boolean) => string | (() => Promise<unknown>);
  /** Why the server will never take this step, said for a refusal that isn't of the moment. */
  never?: (error: unknown, forward: boolean) => string | undefined;
};
type Turn = Pick<Turning, "never"> & {
  /** Why the comment, as it is now, isn't to be turned, if it isn't as this left it. */
  stays: (comment: NativeComment, forward: boolean) => string | undefined;
  /** Turns it one way or the other, as the server takes it. */
  turn: (comment: NativeComment, forward: boolean) => Promise<unknown>;
  /** What brings a comment that isn't there back, where that is what the step does. */
  back?: (forward: boolean) => (() => Promise<unknown>) | undefined;
};

/** The refusals that asking again meets again; a page locked or in the trash, or a server out of reach, may take it later. */
const FOR_GOOD = new Set<unknown>([400, 403, 404, 422]);

function noteTurning({ target, say }: Where, saving: Promise<unknown>, { now, never }: Turning) {
  const gone = (message: string, tone: "default" | "error") => { noted?.drop(); say(message, tone); return false; };
  const noted = noteChangeStep(target, saving, async (forward) => {
    for (let readAgain = false; ; readAgain = true) {
      const turn = now(forward);
      if (typeof turn === "string") return gone(turn, "default");
      try {
        await turn();
        return true;
      } catch (error) {
        const code = errorField(error, "code"), status = errorField(error, "status");
        // Changed since this window read it, it has been read again (commentService.ts): looked at once more as it is now.
        if (!readAgain && (code === commentErrorCodes.revisionConflict || code === commentErrorCodes.notFound)) continue;
        const final = never?.(error, forward);
        if (final || FOR_GOOD.has(status)) return gone(final ?? commentChangeRefusal(error), "error");
        say(commentChangeRefusal(error), "error");
        return false;
      }
    }
  }, { shown: true });
}

const commentNow = ({ service, target, id }: Thread) => service.getSnapshot(target).comments.find((one) => one.id === id);

function noteTurn(thread: Thread, saving: Promise<unknown>, { stays, turn, back, never }: Turn) {
  noteTurning(thread, saving, {
    now: (forward) => {
      const comment = commentNow(thread);
      return comment ? stays(comment, forward) ?? (() => turn(comment, forward)) : back?.(forward) ?? i18next.t("commentsPanel:errors.gone");
    },
    never,
  });
}

/** What is said of a thread resolved, or opened, elsewhere. */
const turnedMeanwhile = (comment: NativeComment) =>
  i18next.t(comment.resolved ? "commentsPanel:errors.resolvedMeanwhile" : "commentsPanel:errors.reopenedMeanwhile");

/** A thread resolved or reopened; its words edited meanwhile are nothing to it. */
export function noteResolvedStep(thread: Thread, resolved: boolean, saving: Promise<unknown>) {
  const { service, target, id } = thread;
  noteTurn(thread, saving, {
    stays: (comment, forward) => comment.resolved === (forward === resolved) || !service.leftHere(target, id) ? turnedMeanwhile(comment) : undefined,
    turn: (comment, forward) => service.update(target, comment, { resolved: forward === resolved }),
  });
}

/**
 * Accepts or rejects a suggestion as such a step: ⌘Z puts its words, its
 * blocks and its card back as they were, around whatever others wrote since,
 * and ⌘⇧Z settles it anew. The server takes one back only for who settled it
 * and only as they left it: settled anew elsewhere, or its words suggested on
 * since, nothing changes, said so. `settled` hears each as the server has it.
 */
export function settleAsStep(thread: Thread, comment: NativeComment, decision: SuggestionDecision, settled: () => void) {
  const { service, target } = thread;
  let requestId = newId();
  const settle = (shown: NativeComment) => service.settle(target, shown, decision, requestId).then(settled);
  const saving = settle(comment);
  noteTurn(thread, saving, {
    stays: (shown, forward) => shown.resolved === forward ? turnedMeanwhile(shown) : undefined,
    turn: (shown, forward) => {
      if (!forward) return service.takeBackSettling(target, shown, requestId).then(settled);
      requestId = newId();
      return settle(shown);
    },
    never: (error, forward) => {
      const code = errorField(error, "code");
      const changed = code === commentErrorCodes.suggestionTextChanged || code === commentErrorCodes.revisionConflict || errorField(error, "status") === 400;
      return !changed ? undefined : i18next.t(forward ? "commentsPanel:errors.changed" : "commentsPanel:errors.settlingStays");
    },
  });
  return saving;
}

/** What a comment says and holds, for whether it is still as this window left it. */
const saysNow = (body: unknown) => {
  const { rich, attachmentIds = [] } = keptCommentBody(body);
  return JSON.stringify([rich.map(({ text }) => text).join(""), attachmentIds]);
};
const changedMeanwhile = () => i18next.t("commentsPanel:errors.changedMeanwhile");

/** Edits a comment, or takes a file off it, as such a step: ⌘Z writes what it replaced. */
export function editAsStep(thread: Thread, comment: NativeComment, body: CommentBody) {
  const { service, target } = thread, before = keptCommentBody(comment.body);
  const saving = service.update(target, comment, { body });
  noteTurn(thread, saving, {
    stays: (shown, forward) => saysNow(shown.body) === saysNow(forward ? before : body) ? undefined : changedMeanwhile(),
    turn: (shown, forward) => service.update(target, shown, { body: forward ? body : before }),
  });
  return saving;
}

/** Why a deleted comment doesn't come back: nothing is left of the discussion it answered, or the server, restarted or a day on, keeps it no more. */
const deletedForGood = ({ service, target, id }: Thread, error: unknown) => errorField(error, "status") !== 404 ? undefined
  : i18next.t(service.discussionGone(target, id) ? "commentsPanel:errors.gone" : "commentsPanel:errors.deletedStays");

/**
 * A comment sent (`sent`) or deleted, as such a step: ⌘Z after a deletion
 * brings it back as it was — its place, its replies' too, its files, reactions
 * and times — and ⌘⇧Z deletes it again; after one was sent, the other way
 * round. The server keeps a deleted one a while, for whoever deleted it alone,
 * and tells no one of it twice (comment_restore.go). One edited or resolved
 * elsewhere since stays, said so.
 */
function noteThereStep(thread: Thread, saving: Promise<unknown>, sent: boolean, left: () => Pick<NativeComment, "body" | "resolved">, deletedBy = "") {
  const { service, target, id } = thread;
  let undoes = deletedBy;
  noteTurn(thread, saving, {
    stays: (comment, forward) => {
      const was = left();
      return forward === sent || saysNow(comment.body) !== saysNow(was.body) ? changedMeanwhile()
        : Boolean(comment.resolved) !== Boolean(was.resolved) ? turnedMeanwhile(comment) : undefined;
    },
    turn: (comment) => service.remove(target, comment, { requestId: undoes = newId(), undoable: true }),
    back: (forward) => forward === sent && undoes ? () => service.restore(target, id, undoes) : undefined,
    never: (error, forward) => forward === sent ? deletedForGood(thread, error) : undefined,
  });
}

/** Sends a comment or a reply as such a step. */
export function sendAsStep(where: Where, input: CommentToSend) {
  const id = newId(), saving = where.service.create(where.target, input, id);
  let left: Pick<NativeComment, "body" | "resolved"> = { body: input.body, resolved: false };
  saving.then((sent) => { left = { body: sent.body, resolved: false }; }, () => undefined);
  noteThereStep({ ...where, id }, saving, true, () => left);
  return saving;
}

/** Deletes a comment as such a step. */
export function deleteAsStep(thread: Thread, comment: NativeComment) {
  const requestId = newId(), left = { body: comment.body, resolved: comment.resolved };
  const saving = thread.service.remove(thread.target, comment, { requestId, undoable: true });
  noteThereStep(thread, saving, false, () => left, requestId);
  return saving;
}

const reactedBy = (reactions: readonly CommentReaction[], emoji: string, userId: string) =>
  reactions.some((one) => one.emoji === emoji && one.userIds.includes(userId));

/**
 * The person's emoji on a comment, put on or taken off as such a step. The
 * last one taken off a thread a reaction to words began, with no replies,
 * takes the thread with it, and put on again brings it back.
 */
function reactionTurns(thread: Thread, emoji: string) {
  const { service, target, id, say } = thread;
  let undoes = "", turns = 0;
  const put = async (comment: NativeComment, on: boolean) => {
    const turn = turns += 1, next = await service.react(target, comment, emoji, on);
    // One put on again since keeps the thread.
    if (on || turn !== turns || !isReactionThread(next) || next.reactions.length > 0) return;
    if (service.getSnapshot(target).comments.some((one) => one.parentId === id)) return;
    undoes = newId();
    await service.remove(target, next, { requestId: undoes, undoable: true }).catch((error: unknown) => say(commentChangeRefusal(error), "error"));
  };
  return {
    put,
    back: () => undoes ? async () => {
      const restored = service.restore(target, id, undoes), comment = commentNow(thread);
      await Promise.all([restored, comment ? put(comment, true) : restored.then((there) => put(there, true))]);
    } : undefined,
  };
}

function noteReactedStep(thread: Thread, { put, back }: ReturnType<typeof reactionTurns>, userId: string, emoji: string, reacted: boolean, saving: Promise<unknown>) {
  noteTurn(thread, saving, {
    stays: ({ reactions }, forward) => reactedBy(reactions, emoji, userId) === (forward === reacted) ? changedMeanwhile() : undefined,
    turn: (comment, forward) => put(comment, forward === reacted),
    back: (forward) => forward === reacted ? back() : undefined,
    never: (error, forward) => forward === reacted && !commentNow(thread) ? deletedForGood(thread, error) : undefined,
  });
}

/** An emoji of theirs picked again is no step: ⌘Z would take off the one given before, ahead of all done since. */
export function reactAsStep(thread: Thread, comment: NativeComment, userId: string, emoji: string, reacted: boolean) {
  const already = reactedBy((commentNow(thread) ?? comment).reactions, emoji, userId) === reacted;
  const turns = reactionTurns(thread, emoji), saving = turns.put(comment, reacted);
  if (!already) noteReactedStep(thread, turns, userId, emoji, reacted, saving);
  return saving;
}

/** Begins a thread on words with a reaction alone, both one such step: ⌘Z takes the reaction, and the thread with it unless others joined it. */
export function reactToWordsAsStep(where: Where, input: CommentToSend, userId: string, emoji: string) {
  const { service, target } = where, id = newId(), thread = { ...where, id }, turns = reactionTurns(thread, emoji);
  const made = service.create(target, input, id), reacted = turns.put(commentNow(thread)!, true);
  const saving = made.then((comment) => reacted.catch(async (error: unknown) => {
    await service.remove(target, comment).catch(() => {});
    throw error;
  }), (error: unknown) => { reacted.catch(() => {}); throw error; });
  noteReactedStep(thread, turns, userId, emoji, true, saving);
  return saving;
}

/** The person's emoji on the page itself, as such a step; picked again, none (reactAsStep). */
export function reactToPageAsStep(where: Where, userId: string, emoji: string, reacted: boolean) {
  const { service, target } = where, shown = () => reactedBy(service.getSnapshot(target).pageReactions, emoji, userId);
  const already = shown() === reacted, saving = service.reactToPage(target, emoji, reacted);
  if (!already) noteTurning(where, saving, {
    now: (forward) => shown() === (forward === reacted)
      ? i18next.t("commentsPanel:errors.reactionsChangedMeanwhile") : () => service.reactToPage(target, emoji, forward === reacted),
  });
  return saving;
}

/** Who reacted with what, whatever the order. */
const givenBy = (reactions: readonly CommentReaction[]) => JSON.stringify(reactions.flatMap(({ emoji, userIds }) => userIds.map((id) => [emoji, id])).sort());

/** The page's reactions resolved together, as such a step: ⌘Z brings those back beside any given since, and ⌘⇧Z resolves them again while they are all there is. */
export function resolvePageReactionsAsStep(where: Where) {
  const { service, target } = where, shown = () => service.getSnapshot(target);
  let { pageReactions, pageReactionPlaces } = shown(), brought = "";
  let saving = service.resolvePageReactions(target);
  const changed = () => i18next.t("commentsPanel:errors.reactionsChangedMeanwhile");
  noteTurning(where, saving, {
    now: (forward) => {
      if (forward && givenBy(shown().pageReactions) !== brought) return changed();
      return () => {
        if (forward) {
          ({ pageReactions, pageReactionPlaces } = shown());
          return saving = service.resolvePageReactions(target);
        }
        const sent = service.reopenPageReactions(target, { pageReactions, pageReactionPlaces }, saving);
        brought = givenBy(shown().pageReactions);
        return sent;
      };
    },
    never: (error) => error instanceof ReactionsResolvedElsewhere ? changed() : undefined,
  });
  return saving;
}
