import { useState } from "react";
import { api } from "@/api";
import { authBounds, authErrorCodes } from "@/authWire.generated";
import { authWords, type AuthErrorContext, type AuthText } from "@/lib/authErrorPresentation";
import { authFailureCode } from "./authGateRounds";
import type { AuthGateStep } from "./authGateStep";

/** A mail with a link the login screen asks for by an address. */
export type LoginMailKind = "password_reset" | "verification";

/**
 * The mails the login screen asks for by an address: a password reset, and a
 * sign-up's confirmation. The server answers every address alike and sends
 * one a minute at most without saying when it sent none, so the screen keeps
 * when each address may be asked for again (`againAt`) and doesn't offer it
 * sooner.
 */
export function useLoginMail({ email, validEmail, run, setNotice, setStep }: {
  email: string;
  validEmail(): boolean;
  run(load: () => Promise<unknown>, publish: () => void, context: AuthErrorContext): Promise<void>;
  setNotice(notice: AuthText): void;
  setStep(step: AuthGateStep): void;
}) {
  const [waits, setWaits] = useState<Record<string, number>>({});
  const address = email.trim().toLowerCase();

  // Asked again within the minute, no other mail went: the wait is the first one's.
  function asked(kind: LoginMailKind) {
    const place = `${kind} ${address}`, now = Date.now();
    setWaits((kept) => (kept[place] > now ? kept : { ...kept, [place]: now + authBounds.mailIntervalSeconds * 1000 }));
  }

  /** The account waits for its address to be proven: the mail's link finishes it. */
  function confirmationAsked() {
    asked("verification");
    setNotice(authWords("authGate:signupConfirmationSent", { email: address }));
    setStep("verification-sent");
  }

  return {
    againAt: (kind: LoginMailKind) => waits[`${kind} ${address}`] ?? 0,
    confirmationAsked,
    async askReset() {
      if (!validEmail()) return;
      await run(() => api.requestPasswordReset(address), () => {
        asked("password_reset");
        setNotice(authWords("authGate:passwordResetSent"));
      }, "auth.passwordResetRequest");
    },
    askConfirmation: () => run(() => api.requestEmailVerification(address), confirmationAsked, "auth.emailVerification"),
    /** A login refused because its address isn't proven yet: the step its mail is asked for again on. */
    takeUnconfirmed(caught: unknown) {
      if (authFailureCode(caught) !== authErrorCodes.emailVerificationRequired) return false;
      setNotice(authWords("authGate:emailNotConfirmed", { email: address }));
      setStep("verification-sent");
      return true;
    },
  };
}

export type LoginMail = ReturnType<typeof useLoginMail>;
