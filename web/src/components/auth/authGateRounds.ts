import { authErrorCodes, type AuthMFAChallenge } from "@/authWire.generated";
import type { AuthText } from "@/lib/authLine";
import type { Session } from "@/types";
import { errorField } from "@/lib/errorField";

// What the sign-in screen (AuthGate) reads off the server's answers, and its
// round of signing in through the system's browser.

export const EMAIL_RE = /^[^\s@]+@[^\s@]+\.[^\s@]+$/u;

export function isMFAChallenge(result: Session | AuthMFAChallenge): result is AuthMFAChallenge {
  return "mfaRequired" in result;
}

/** The code a sign-in's failure carries, read as errorField reads it; "" for none. */
export function authFailureCode(caught: unknown): string {
  const code = errorField(caught, "code");
  return typeof code === "string" ? code : "";
}

export function isSessionCapacity(error: unknown) {
  return authFailureCode(error) === authErrorCodes.sessionCapacity;
}

export function deadResetLink(caught: unknown) {
  const code = authFailureCode(caught);
  return code === authErrorCodes.authTokenInvalid || code === authErrorCodes.authTokenConsumed;
}

// The round begun last, whose line and failure the screen shows.
let latestRound = 0;

/**
 * One sign-in through the system's browser (the app's own way, app_sign_in.go
 * and a provider's): the browser opens and the screen stays usable; once it
 * brings the sign-in back the screen is busy while it is exchanged and
 * finished. Nothing coming back leaves the screen as it was; a failure says why.
 * A way pressed again, or another pressed, ends the round before it: that one
 * ends in silence, the screen saying what the new one waits for.
 */
export async function signInThroughBrowserRound<T>(round: {
  open: () => Promise<{ code: string; verifier: string } | null>;
  exchange: (code: string, verifier: string) => Promise<T>;
  finish: (result: T) => Promise<void>;
  setBusy: (busy: boolean) => void;
  setNotice: (notice: AuthText) => void;
  fail: (caught: unknown) => void;
}) {
  latestRound += 1;
  const mine = latestRound;
  try {
    const returned = await round.open();
    if (!returned) {
      if (mine === latestRound) round.setNotice("");
      return;
    }
    round.setBusy(true);
    await round.finish(await round.exchange(returned.code, returned.verifier));
  } catch (caught) {
    if (mine === latestRound) {
      round.setNotice("");
      round.fail(caught);
    }
    round.setBusy(false);
  }
}
