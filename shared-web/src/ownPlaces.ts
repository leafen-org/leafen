// Opening a place of Leafen's own that the original opens beside the one
// shown, in a tab of its own — the account, the server's settings, another
// service's page, an editor, a file's page —: in a browser a new tab, as the
// original does, and so in a tab of the Leafen app's window; where that
// window has no tabs, the window itself goes there, its way back returning here. A new tab or window the
// person asks for by name ("Open in new tab") and what is outside Leafen go
// to the browser either way: the app hands a new window to it, signed in.
// Every service opens its own places here, so that the drive, the office and
// the messenger keep one rule.
import { windowGoesItself, windowHasTabs } from "./appWindow";

/**
 * Whether the page holds something leaving it would lose and keeps it rather
 * than ask (the drive's uploads): the app's window then stays where it is and
 * the place opens in the browser instead, as a new window does. A page that
 * asks before it is left (its beforeunload) needs none: the window asks.
 */
export type Stays = () => boolean;

/** Opens a place of ours beside this page: in a browser a new tab, in the app's window the window itself. */
export function openOwnPlace(address: string, stays?: Stays): void {
  if (windowGoesItself()) leaveForOwnPlace(address, stays);
  else window.open(address, "_blank", "noopener");
}

/** Takes the page itself to a place of ours; in the app's window, a page that `stays` opens it in the browser instead. */
export function leaveForOwnPlace(address: string, stays?: Stays): void {
  if (windowGoesItself() && stays?.()) window.open(address, "_blank", "noopener");
  else window.location.assign(address);
}

/**
 * A link to a place of ours that opens as openOwnPlace does: in a browser a new tab, in the app's window the
 * window itself. A press for a new tab (⌘, the middle button) still opens the browser there.
 */
export function ownPlaceLink(address: string): { href: string; target?: "_blank"; rel?: string } {
  return windowGoesItself() ? { href: address } : { href: address, target: "_blank", rel: "noopener" };
}

/** Opens a place of ours in a new tab or window the person asked for by name: the browser's, from the app's window too. */
export function openNewTab(address: string): void {
  window.open(address, "_blank", "noopener");
}

/**
 * A tab opened by the press itself for a place still to be made (a file, a copy), as one opened after it is made is
 * one the browser stops: `to` shows the place in it, `no` closes it. The app's window opens no tab blank first: it
 * goes to the place itself once it is made, as leaveForOwnPlace does.
 */
export function openOwnPlaceLater(stays?: Stays): { to: (address: string) => void; no: () => void } {
  if (windowGoesItself()) return { to: (address) => leaveForOwnPlace(address, stays), no: () => undefined };
  // The app opens a tab once its place is known, and stops none.
  if (windowHasTabs()) return { to: (address) => void window.open(address, "_blank", "noopener"), no: () => undefined };
  const tab = window.open("", "_blank");
  return {
    to: (address) => {
      if (!tab) return;
      tab.opener = null;
      tab.location.replace(address);
    },
    no: () => tab?.close(),
  };
}
