import { authErrorCodes } from "@/authWire.generated";
import { authLine, type AuthLine } from "@/lib/authLine";
import { errorField } from "@/lib/errorField";
import { joinSentences } from "@/lib/sentenceGap";
import { linkOrigin } from "@/lib/serverOrigin";

// A device code is twelve digits on every server, so one a person got from
// another server (a server on each computer, one at work) reads as a wrong
// code here. The server says which it can tell (its
// account_device_code_refusal.go): a code it gave that ended — used, run
// out, or its window closed — carries ENDED and says just that; any other
// may be another server's, so its line names this server's address first —
// as the window showing a code names its server under the QR — and the
// code's step shows it too (DeviceCodeHint). Every place a code is typed
// says it here: the sign-in screen's code step, a code's link, and the
// app's sign-in for an agent (agentCodeSignIn.ts).

/** The cause a refusal of a code this server gave that ended carries. */
const ENDED = "deviceCodeEnded";

/** Whether a failure is the server refusing a code it gave that ended. */
export function deviceCodeEnded(error: unknown): boolean {
  return errorField(error, "code") === authErrorCodes.deviceCodeInvalid && errorField(error, "causeKey") === ENDED;
}

/** This server's address as the window showing a code names it under the QR: the host of the address its links are made at. */
export function thisServerHost(): string {
  try {
    return new URL(linkOrigin()).host;
  } catch {
    return "";
  }
}

/** What a refused device code says, or null for any other failure. */
export function deviceCodeRefusalLine(error: unknown): AuthLine | null {
  // The refusal of a code as typed; the code's other refusals (an account turned off, no code at all) say their own words.
  if (errorField(error, "code") !== authErrorCodes.deviceCodeInvalid || errorField(error, "status") !== 400) return null;
  const fields = errorField(error, "fields");
  if (Array.isArray(fields) && fields.length) return null;
  if (deviceCodeEnded(error)) {
    return authLine((t) => joinSentences([String(t("authGate:deviceCodeEnded")), String(t("productErrors:correctable.deviceCodeNext"))]));
  }
  const address = thisServerHost();
  if (!address) return null;
  return authLine((t) => joinSentences([
    String(t("authGate:deviceCodeElsewhere", { address })),
    String(t("authGate:deviceCodeElsewhereNext")),
  ]));
}
