import { useEffect, useRef } from "react";
import { isSignInAddress, isSignUpAddress, NEXT_PARAM, SIGN_IN_PATH, SIGNUP_PATH } from "./commonSignIn";

/**
 * The sign-up step's own address, as a sign-up page has its own: pressed
 * from the sign-in screen's start — the plain "/" or the sign-in's own
 * address, no page waiting behind it — the address becomes /signup, and
 * leaving the step puts the one it came from back, so a reload, a bookmark
 * or a link sent on opens the same step; where sign-up is closed, that is
 * its notice of who may still come in. The place the sign-in's address
 * names to come back to (commonSignIn.ts) goes with it both ways. Opened at
 * /signup, the screen goes to the step once it is ready to sign in; a
 * signed-in browser there goes on to that place, else home
 * (initialAuthEntry.ts). The address changes in place, adding no step to the
 * browser's history.
 */
export function isSignupAddress(pathname: string): boolean {
  return isSignUpAddress(pathname);
}

/** Keeps the address with the sign-up step on the sign-in screen that has the page to itself (`own`). */
export function useSignupAddress(step: string, openSignup: () => void, own: boolean) {
  const openedThere = useRef(own && typeof window !== "undefined" && isSignupAddress(window.location.pathname));
  useEffect(() => {
    // Not ready to say anything yet, or waiting for the server: the address waits too.
    if (!own || step === "checking" || step === "server-away") return;
    if (openedThere.current) {
      openedThere.current = false;
      if (step === "signin") {
        openSignup();
        return;
      }
    }
    const { pathname, search, hash } = window.location;
    if (step === "signup" && (pathname === "/" || isSignInAddress(pathname))) {
      window.history.replaceState(window.history.state, "", `${SIGNUP_PATH}${search}${hash}`);
    } else if (step !== "signup" && isSignupAddress(pathname)) {
      // A place to come back to belongs to the sign-in's address: the root's search names one of the pages instead (lib/pagesEntrance.ts).
      const back = new URLSearchParams(search).has(NEXT_PARAM) ? SIGN_IN_PATH : "/";
      window.history.replaceState(window.history.state, "", `${back}${search}${hash}`);
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps -- the step decides; openSignup is the screen's own switch
  }, [step, own]);
}
