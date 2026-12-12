import { deviceValue, storeDeviceValue } from "./browserStorage";
import { isPackagedClient } from "./packagedClient";

/**
 * The desktop app shows the person's notices from its menu bar, so one
 * computer shows each once: the app opens this server's pages in the
 * person's browser with a mark of its own for the computer (`leafenComputer`
 * in the address, a random value the app made, nothing of the person), the
 * browser keeps it and gives it with its push subscription, and while that
 * app shows a workspace's notices the server sends this browser no push of
 * them. A browser the app never opened has no mark and is pushed as ever.
 * By the same mark the server gives a browser the app opened on its own
 * computer that computer's folders for its backups (serverFolders.ts).
 */

/** The address's part the app puts its mark in. */
export const APP_COMPUTER_MARK_PARAM = "leafenComputer";
const MARK_KEY = "leafen:desktop-app-computer";
const MARK_PATTERN = /^[A-Za-z0-9_-]{16,64}$/u;

/** Takes the app's mark out of the address it opened, before routing, and keeps it. */
export function absorbAppComputerMark(): void {
  if (typeof window === "undefined") return;
  const url = new URL(window.location.href);
  const mark = url.searchParams.get(APP_COMPUTER_MARK_PARAM);
  if (mark === null) return;
  url.searchParams.delete(APP_COMPUTER_MARK_PARAM);
  window.history.replaceState(window.history.state, "", `${url.pathname}${url.search}${url.hash}`);
  if (isPackagedClient() || !MARK_PATTERN.test(mark)) return;
  storeDeviceValue(MARK_KEY, mark);
}

/** The mark of the desktop app on this browser's computer, "" for none. */
export function appComputerMark(): string {
  const mark = deviceValue(MARK_KEY) ?? "";
  return MARK_PATTERN.test(mark) ? mark : "";
}
