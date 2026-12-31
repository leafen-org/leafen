// The sign-in an app's page goes by, as it changes while the app's screen is
// open. The screen may hold what its person is writing, which the frame can't
// keep, so the page stays wherever it may:
// - They signed in anew in another tab, as after a password changed there: the
//   page goes on with that sign-in, and nothing is said. Each of the screen's
//   calls was refused till the page was loaded again (2026-12-30).
// - The server no longer takes the sign-in — ended from another device, a
//   password changed there —: a band over the screen says so, with the way to
//   sign in again in a tab of its own. The app's calls are refused meanwhile as
//   from someone who isn't logged in (refusals.ts), and go on after it.
// - They logged out themselves, or someone else signed in: the page is loaded
//   again, for whoever uses this browser next.
import { windowGoesItself } from "@leafen/shared-web/appWindow";
import { followStoredSession, loadSession } from "@leafen/shared-web/authSessionStore";
import type { Session } from "@leafen/shared-web/authWire.generated";
import { leaveForSignIn, signInAddress } from "@leafen/shared-web/commonSignIn";
import { signedOutByHand } from "@leafen/shared-web/signedOutByHand";
import { signInAnewOnceEnded } from "@leafen/shared-web/signedInRequests";
import { serverPath } from "@leafen/shared-web/serverOrigin";
import { element } from "./parts";
import { wordsIn } from "./words";

// A new sign-in made as the old one was ended reaches this tab a moment after.
const comesAnew = 1000;

let band: HTMLElement | undefined;
let tab: Window | null = null;
let said: (() => void) | undefined;

/** Follows the sign-in this browser holds for the page's (`held`), which goes on in the one that replaces it. */
export function followSignIn(held: Session | null): void {
  followStoredSession(() => held, (next) => {
    if (held && next?.user.id === held.user.id) {
      // The page's own calls and all its windows go by this one object.
      Object.assign(held, next);
      goesOn();
    } else if (held && !next && said && !signedOutByHand(held)) said();
    else window.location.reload();
  });
}

/** From now on the page stays where its sign-in ended, an app's screen drawn in it, and says so in `language`. */
export function staysSignedOut(held: Session, language: string): void {
  said = () => sayOver(language);
  signInAnewOnceEnded({ onlyOpening: true, stays: () => window.setTimeout(() => { if (loadSession()?.token === held.token) said?.(); }, comesAnew) });
}

function sayOver(language: string): void {
  if (band) return;
  band = element("div", undefined, "server-band");
  band.setAttribute("role", "alert");
  band.dataset.signedOut = "";
  const button = element("button", wordsIn(language, "login").connect);
  button.type = "button";
  button.addEventListener("click", () => {
    // The app's window with no tabs goes there itself.
    if (!windowGoesItself()) tab = window.open(serverPath(signInAddress(window.location.pathname + window.location.search + window.location.hash)), "_blank");
    if (!tab) leaveForSignIn(true);
  });
  band.append(element("p", wordsIn(language, "refusals").unauthorized), button);
  document.body.prepend(band);
}

function goesOn(): void {
  band?.remove();
  band = undefined;
  // Signed in there, its tab has nothing more to show.
  tab?.close();
  tab = null;
}
