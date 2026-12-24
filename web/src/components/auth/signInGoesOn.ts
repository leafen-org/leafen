import { isServicePlace, openServicePlace, servicePathOf, signInAddress } from "./commonSignIn";
import { signedInAuthAddress } from "./initialAuthEntry";
import { api } from "@/api";
import { tokenSessionId } from "@/lib/authSessionStore";
import { isPackagedClient } from "@/lib/packagedOrigins";
import { errorField } from "@/lib/errorField";
import { signedInSignInAddressGoesTo } from "@/lib/reauthReturnPath";
import { isSignedOutResponse } from "@/lib/signedOutResponse";
import { standaloneConsentPath } from "@/lib/standaloneConsent";
import type { Session } from "@/types";

/**
 * How a sign-in kept here stands with the server: "ended", no longer taken;
 * "steps", with first steps still ahead — its password to choose or change,
 * 2-step verification to turn on, or this sign-in to confirm with its code;
 * "taken" otherwise, and where the server gives no answer. The documents ask
 * those steps before they open (AuthenticatedAccountGates.tsx); a service
 * beside them has no screen for them, and the server refuses it a sign-in its
 * organization holds to them, so whoever takes a sign-in on to one asks this
 * first and shows them (useFirstSteps.tsx).
 */
export function signInStanding(session: Session, signal?: AbortSignal): Promise<"taken" | "steps" | "ended"> {
  return api.readAccountState(session, signal).then(
    (state) => state.mustChangePassword || state.twoStepRequired || state.twoStepConfirmRequired ? "steps" : "taken",
    (caught: unknown) => isSignedOutResponse(errorField(caught, "status"), errorField(caught, "code")) ? "ended" : "taken",
  );
}

/**
 * Takes the address to where a sign-in goes on — a consent the address asks
 * for first — and says whether the documents go on there with it. A
 * service's place beside them (the messenger's, the drive's) opens instead as
 * a page of its own, in place of the sign-in's: the documents draw nothing
 * there (commonSignIn.ts). A sign-in with first steps ahead stays at the
 * sign-in's address for that place: the documents show the steps there and
 * go on to it (goOnSignedInToService). An app's window stays itself: signed in
 * and through those steps, the Mac and Windows app's goes to a service's place
 * itself (ServiceWindow.tsx, lib/serviceWindow.ts), and the phone's app opens
 * it in the phone's browser (AuthenticatedSession.tsx).
 */
export async function goOnAfterSignIn(session: Session, goOnAt: string): Promise<boolean> {
  const consent = standaloneConsentPath(window.location.href);
  if (!consent && isServicePlace(goOnAt) && !isPackagedClient()) {
    if (await signInStanding(session) !== "steps") {
      openServicePlace(goOnAt, true);
      return false;
    }
    window.history.replaceState(null, "", signInAddress(goOnAt));
    return true;
  }
  window.history.replaceState(null, "", consent ?? goOnAt);
  return true;
}

/**
 * The service's place the sign-in's own address goes on to for someone signed
 * in here (signedInAuthAddress), or null where it leads elsewhere: the
 * documents draw nothing there, and leave for it once the server says it
 * still takes the sign-in (goOnSignedInToService).
 */
export function servicePlaceAhead(pathname: string): string | null {
  const place = signedInAuthAddress(pathname) === "home" ? signedInSignInAddressGoesTo() : null;
  return place && isServicePlace(place) ? place : null;
}

// The service this tab was last sent on to from the sign-in's address, with
// the sign-in it went with: the same service sending it back so soon, the
// server still taking that sign-in, would go round between the two.
const SENT_ON_KEY = "leafen:v2:sent-on-to-service";
const SENT_BACK_WITHIN_MS = 60_000;

type SentOn = { service: string; signIn: string; at: number };

function readSentOn(): Partial<SentOn> | null {
  if (typeof window === "undefined") return null;
  try {
    return JSON.parse(window.sessionStorage.getItem(SENT_ON_KEY) ?? "null") as Partial<SentOn> | null;
  } catch {
    return null;
  }
}

// Read once, as the page loads: what this load itself sends on to is for the next one.
let sentOnBefore = readSentOn();

function sentBackBy(sent: SentOn): boolean {
  return sentOnBefore?.service === sent.service && sentOnBefore.signIn === sent.signIn
    && typeof sentOnBefore.at === "number" && Math.abs(sent.at - sentOnBefore.at) < SENT_BACK_WITHIN_MS;
}

function noteSentOn(sent: SentOn | null) {
  try {
    if (sent) window.sessionStorage.setItem(SENT_ON_KEY, JSON.stringify(sent));
    else window.sessionStorage.removeItem(SENT_ON_KEY);
  } catch {
    // Without the tab's storage no sign-in is kept here to go round with.
  }
}

// A refused sign-in still held here after this long was taking a new token as
// it was asked about (handOverSignIn), in this tab or another: asked again
// with that one. One that ended is let go well before.
const ASK_AGAIN_MS = 3_000;

/**
 * Goes on from the sign-in's own address to a service's place as the account
 * signed in here, asking the server first whether it still takes the sign-in:
 * a service whose requests were refused as signed out sends the person here,
 * and sent straight back they would be refused again, with no way to sign in.
 * A sign-in that ended leaves the address to the sign-in screen, which the
 * refusal itself opens (lib/signedOutResponse.ts) and which comes back to the
 * place. One with first steps still ahead goes through them first
 * (`showFirstSteps`), and is asked about again once they are over: the
 * service refuses it until then, and sends the person here for them
 * (shared-web/src/signedInRequests.ts). Where the server takes the sign-in
 * and the service still sent the person back here right after they were sent
 * on to it, `sentBack` is told instead of sending them round again. Without
 * an answer they go on, as the service says itself what it can't reach.
 * Answers the way to stop.
 */
export function goOnSignedInToService(session: Session, place: string,
  { showFirstSteps, sentBack }: { showFirstSteps: () => void; sentBack: () => void }): () => void {
  const leaving = new AbortController();
  const gone = () => leaving.signal.aborted;
  const ask = () => void signInStanding(session, leaving.signal).then((standing) => {
    if (gone()) return;
    if (standing === "ended") {
      window.setTimeout(() => { if (!gone()) ask(); }, ASK_AGAIN_MS);
      return;
    }
    if (standing === "steps") {
      // Sent back for these steps, they go on again once through them.
      sentOnBefore = null;
      showFirstSteps();
      return;
    }
    const sent = { service: servicePathOf(place), signIn: tokenSessionId(session.token) || session.user.id, at: Date.now() };
    if (sentBackBy(sent)) {
      noteSentOn(null);
      sentBack();
      return;
    }
    noteSentOn(sent);
    openServicePlace(place, true);
  });
  ask();
  return () => leaving.abort();
}
