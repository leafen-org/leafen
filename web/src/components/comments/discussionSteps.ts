import i18next from "i18next";
import { commentErrorCodes, type CommentBody } from "@/commentWire.generated";
import { noteChangeStep } from "@/components/editor/pageChangeSteps";
import type { SuggestionDecision } from "@/lib/commentPatches";
import type { CommentService, NativeComment } from "@/lib/commentService";
import { errorField } from "@/lib/errorField";
import { newId } from "@/lib/ids";
import type { ProductStatusSink } from "@/lib/productStatus";
import { keptCommentBody } from "./commentModel";
import { commentChangeRefusal } from "./commentRefusal";

// What a person does to a discussion — resolves or reopens it, accepts or
// rejects a suggestion, edits a comment or takes a file off it, reacts, or
// deletes one —, wherever its button is — its card in the margin, under the
// title, in the list or its own view —, is one step of the history ⌘Z takes
// from (pageChangeSteps.ts): ⌘Z after a ✓ opens it again and ⌘⇧Z resolves it,
// each shown at the key. Not a step, the ✓ stayed and ⌘Z took the words
// typed before it, often out of sight, with nothing said.
//
// It takes back what was done here alone. A discussion since opened,
// resolved anew, edited or deleted elsewhere stays as it is, said so, and the
// step goes, so the next ⌘Z takes the one before. Refused for good it goes
// too; the server out of reach, it stands for the next ⌘Z.

type Thread = { service: CommentService; target: string; id: string; say: ProductStatusSink };
type Turn = {
  /** Why the comment, as it is now, isn't to be turned, if it isn't as this left it. */
  stays: (comment: NativeComment, forward: boolean) => string | undefined;
  /** Turns it one way or the other, as the server takes it. */
  turn: (comment: NativeComment, forward: boolean) => Promise<unknown>;
  /** Why the server will never take this step, said for a refusal that isn't of the moment. */
  never?: (error: unknown, forward: boolean) => string | undefined;
};

/** The refusals that asking again meets again; a page locked or in the trash, or a server out of reach, may take it later. */
const FOR_GOOD = new Set<unknown>([400, 403, 404, 422]);

function noteTurn({ service, target, id, say }: Thread, saving: Promise<unknown>, { stays, turn, never }: Turn) {
  const gone = (message: string, tone: "default" | "error") => { noted?.drop(); say(message, tone); return false; };
  const noted = noteChangeStep(target, saving, async (forward) => {
    for (let readAgain = false; ; readAgain = true) {
      const comment = service.getSnapshot(target).comments.find((one) => one.id === id);
      if (!comment) return gone(i18next.t("commentsPanel:errors.gone"), "default");
      const kept = stays(comment, forward);
      if (kept) return gone(kept, "default");
      try {
        await turn(comment, forward);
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

/** The person's emoji put on a comment or taken off: ⌘Z does the other. `react` does either. */
export function noteReactedStep(thread: Thread, userId: string, emoji: string, reacted: boolean, saving: Promise<unknown>,
  react: (comment: NativeComment, reacted: boolean) => Promise<unknown>) {
  noteTurn(thread, saving, {
    stays: ({ reactions }, forward) => reactions.some((one) => one.emoji === emoji && one.userIds.includes(userId)) === (forward === reacted)
      ? changedMeanwhile() : undefined,
    turn: (comment, forward) => react(comment, forward === reacted),
  });
}

/** A comment deleted, which the server keeps no words of: ⌘Z says so and takes nothing, and the next one goes on. */
export function noteDeletedStep({ target, say }: Pick<Thread, "target" | "say">, saving: Promise<unknown>) {
  const noted = noteChangeStep(target, saving, () => {
    noted?.drop();
    say(i18next.t("commentsPanel:errors.deletedStays"), "default");
    return Promise.resolve(false);
  }, { shown: true });
}
