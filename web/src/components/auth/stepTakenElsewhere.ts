import { useEffect, useRef, useState } from "react";
import type { AuthenticatedAccountGateTransport } from "@/lib/authenticatedAccountGateState";
import { hearTabs, tellTabs } from "@/lib/followAcrossTabs";
import { endSharedReads } from "@/lib/sameTaskReads";
import type { Session } from "@/types";

/** A step the server holds an account to, which shows over what it opens. */
export type HeldStep = "password" | "twoStep" | "language";

/**
 * A step the server holds an account to — choosing its password, turning on
 * 2-step verification, its language — may be taken on another screen of the
 * app signed in to the same account, which this one doesn't hear: under the
 * desktop app's tabs the start screen follows the account used last, so an
 * account added in a page's tab showed there the step that tab went on to
 * take, and kept showing it until the start screen was loaded again. While a
 * step shows, the server is asked whether it is done as another of the app's
 * screens says it took one of the account's (tellStepTaken), out of sight
 * too, so that the screen is ready before it is seen; and each time the
 * screen is seen again — its tab back in view, its window back in front —,
 * for a screen that couldn't say so. The count this returns goes up once it
 * is done, for the screen to read its steps anew. An answer that doesn't come
 * leaves the step, and nothing on it changes before then, so what is typed
 * into it stays. The language step says itself to the others already
 * (AuthenticatedAccountGates.tsx).
 */
export function useStepTakenElsewhere(step: HeldStep | null, transport: AuthenticatedAccountGateTransport, session: Session): number {
  const [count, setCount] = useState(0);
  const asked = useRef({ transport, session });
  asked.current = { transport, session };
  const userId = session.user.id;
  useEffect(() => {
    if (!step) return undefined;
    let asking: AbortController | null = null;
    // Told again while it asks — a window shown and focused says so twice —, it asks once more after, not at once.
    let again = false;
    const ask = () => {
      if (asking) {
        again = true;
        return;
      }
      const controller = new AbortController();
      asking = controller;
      // Told a step was taken, or seen again: the account's state is read
      // anew, not from an answer given before (lib/sameTaskReads.ts).
      endSharedReads();
      void stepTaken(step, asked.current.transport, asked.current.session, controller.signal).then((done) => {
        if (done && !controller.signal.aborted) setCount((before) => before + 1);
        return done;
      }, () => false).then((done) => {
        if (asking !== controller) return;
        asking = null;
        if (again && !done) {
          again = false;
          ask();
        }
      });
    };
    const seenAgain = () => {
      if (document.visibilityState === "visible") ask();
    };
    document.addEventListener("visibilitychange", seenAgain);
    window.addEventListener("focus", seenAgain);
    const stopHearing = hearTabs(takenTopic(userId), (_value, here) => {
      if (!here) ask();
    });
    return () => {
      asking?.abort();
      asking = null;
      stopHearing();
      document.removeEventListener("visibilitychange", seenAgain);
      window.removeEventListener("focus", seenAgain);
    };
  }, [step, userId]);
  return count;
}

// What the person's screens of the app tell each other of an account's steps (lib/followAcrossTabs.ts).
const takenTopic = (userId: string) => `account-step-taken:${userId}`;

/** Tells the person's other screens of the app that a step of the account was taken here. */
export function tellStepTaken(userId: string): void {
  tellTabs(takenTopic(userId), Date.now());
}

async function stepTaken(step: HeldStep, transport: AuthenticatedAccountGateTransport, session: Session, signal: AbortSignal): Promise<boolean> {
  if (step === "language") {
    const language = await transport.readLanguageState(session, signal);
    return language.languageOnboardingCompleted && Boolean(language.languagePreference);
  }
  const password = await transport.readPasswordState(session, signal);
  return step === "password" ? !password.mustChangePassword : !(password.twoStepRequired || password.twoStepConfirmRequired);
}
