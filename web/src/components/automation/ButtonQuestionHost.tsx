import { lazy, Suspense, useState, useSyncExternalStore } from "react";
import type { ButtonConfirmationChallenge } from "@/lib/buttonExecutionContract";

/**
 * What a button's run stops to ask before it goes on. It stands over the app, not in the page its button is on: a step
 * before it may have opened another page in that one's place, and the answer is still that run's, whose steps after it
 * and notice come where the person is by then.
 */
type ButtonQuestion = {
  challenge: ButtonConfirmationChallenge;
  /** Goes on with the run, or ends it there; the question stays up until it is settled (settleButtonQuestion). */
  answer(confirmed: boolean): Promise<void>;
};

let asked: ButtonQuestion | null = null;
const listeners = new Set<() => void>();

function ask(next: ButtonQuestion | null) {
  asked = next;
  for (const listener of [...listeners]) listener();
}

/** Asks for a run, in place of the question it answered. */
export const askButtonQuestion = (question: ButtonQuestion) => ask(question);

/** The run needs no answer any more: it went on to its end, was cancelled or taken back. */
export function settleButtonQuestion(executionId: string) {
  if (asked?.challenge.executionId === executionId) ask(null);
}

const loadDialog = () => import("./ButtonConfirmationDialog");
const Dialog = lazy(() => loadDialog().then((loaded) => ({ default: loaded.ButtonConfirmationDialog })));

/** Has the question's window at hand as a button that asks is pressed. */
export function readyButtonQuestion() { void loadDialog().catch(() => undefined); }

function subscribe(listener: () => void) {
  listeners.add(listener);
  return () => { listeners.delete(listener); };
}

export function ButtonQuestionHost() {
  const question = useSyncExternalStore(subscribe, () => asked, () => null);
  // The one being answered: its window waits, and the next question's doesn't.
  const [answering, setAnswering] = useState<ButtonQuestion | null>(null);
  if (!question) return null;
  const answer = (confirmed: boolean) => {
    setAnswering(question);
    void question.answer(confirmed).finally(() => setAnswering((current) => current === question ? null : current));
  };
  return <Suspense fallback={null}>
    <Dialog key={question.challenge.confirmationToken} challenge={question.challenge} busy={answering === question} onCancel={() => answer(false)} onConfirm={() => answer(true)} />
  </Suspense>;
}
