import { useEffect } from "react";
import { desktopLandingHere } from "@/lib/desktopLanding";
import { withLoadDeadline } from "@/lib/lazyScreen";
import { chooserAtRoot } from "@/lib/pagesEntrance";
import { fetchAhead } from "@/lib/startSettled";
/**
 * The signed-in product's code, downloaded only once someone is signed in or
 * a way in has drawn (SignedInCodeAhead), so the sign-in screen and public
 * pages never wait for it. The session layer and
 * the product start downloading together rather than one after the other; a
 * download that fails is tried again the next time it is asked for.
 */
function loadOnce<T>(load: () => Promise<T>) {
  let pending: Promise<T> | null = null;
  return () => (pending ??= load().catch((error: unknown) => {
    pending = null;
    throw error;
  }));
}

// Bounded as a screen's code is (lib/lazyScreen.ts), so a stalled load is asked again.
export const loadAuthenticatedProduct = loadOnce(() => withLoadDeadline(import("../product/AuthenticatedProduct")));
const loadSessionModule = loadOnce(() => withLoadDeadline(import("./AuthenticatedSession")));

export function loadAuthenticatedSession() {
  void loadAuthenticatedProduct().catch(() => undefined);
  return loadSessionModule();
}

/**
 * The session's code with the server's service chooser's, where this client
 * shows the chooser — a browser's root, a Mac or Windows app window
 * (lib/pagesEntrance.ts, lib/desktopLanding.ts) — for a way in that may land
 * on it (a first setup, a sign-in at the root): the chooser then draws in the
 * same pass as the step before it, with no loading screen between them while
 * its code comes.
 */
export function loadSessionWithChooser() {
  return loadAuthenticatedSession().then(async (module) => {
    if (chooserAtRoot() || desktopLandingHere()) await module.preloadServiceChooser();
    return module;
  });
}

/**
 * Drawn beside a way in (the log-in, invitation or setup screen): once that
 * screen's start has settled, the signed-in product's code — and the service
 * chooser's, where this client shows it — comes ahead, while
 * the person types, so that signing in doesn't wait for it. Its words alone
 * no longer bring it with them (start-chunks.mjs), and an invitation's name
 * screen otherwise showed its "Join" in 2.0 s and then waited 2.2 s for the
 * next screen over an 11 Mbps link.
 */
export function SignedInCodeAhead() {
  useEffect(() => {
    fetchAhead(() => void loadSessionWithChooser().catch(() => undefined));
  }, []);
  return null;
}
