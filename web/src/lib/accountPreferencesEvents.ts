import { rested } from "../../../shared-web/src/comingBack";
import { hearServer } from "../../../shared-web/src/openOnServer";
import { onDesktopWindowEvent } from "./desktopMenuCommands";

// The person's own preferences changed elsewhere — their language or their
// display preferences, by their agent, on another device or in another tab —
// while their screen is open: its change socket says so
// (useWorkspaceChangeFollow.ts; account_preferences_follow.go), or the one a
// screen with no workspace holds (hearAccountPreferences), or the screen
// comes back in view with what it may have missed, and what shows them reads
// them again (accountLanguageFollow.ts, displayPreferences.ts).

const ACCOUNT_PREFERENCES_CHANGED_EVENT = "leafen:account-preferences-changed";

/** Says the person's preferences may have changed elsewhere. */
export function announceAccountPreferencesChanged() {
  if (typeof window === "undefined") return;
  window.dispatchEvent(new Event(ACCOUNT_PREFERENCES_CHANGED_EVENT));
}

/** Hears that the person's preferences may have changed elsewhere, until the returned stop. */
export function onAccountPreferencesChanged(listener: () => void): () => void {
  if (typeof window === "undefined") return () => {};
  window.addEventListener(ACCOUNT_PREFERENCES_CHANGED_EVENT, listener);
  return () => window.removeEventListener(ACCOUNT_PREFERENCES_CHANGED_EVENT, listener);
}

// One reading for all of a while: the socket opens again each time the person comes back to the screen.
const readAgain = rested(announceAccountPreferencesChanged);

/**
 * Has the person's preferences changed anywhere announced here, for a screen
 * that holds no workspace's change socket, which tells the pages so — the
 * start screen, the account's: as the server says it on the socket it holds
 * instead (openOnServer.ts), or as that opens again, for what changed while
 * it wasn't open; and in the Leafen app's window as a page of the server's in
 * one of its tabs read another language than the window speaks
 * (desktop/window_tabs_language.go), which a page out of sight hears too.
 * Answers how to stop.
 */
export function hearAccountPreferences(): () => void {
  const stopServer = hearServer("account", (why) => {
    if (why === "changed") announceAccountPreferencesChanged();
    else if (why === "opened") readAgain.ask();
  });
  const stopApp = onDesktopWindowEvent("leafen:language-spoken", announceAccountPreferencesChanged);
  return () => {
    stopServer();
    stopApp();
  };
}
