// The drive's places of Leafen's own — an editor, a file's page, a signing
// page, an installed app — open as every service's do (shared-web
// ownPlaces.ts): in a browser a new tab, as the original does; in the Leafen
// app's window the window itself, and the way back returns to the drive. What
// the drive adds: its own pages are its routes, shown without leaving the
// page; and while the page holds something leaving it would lose
// (holding.ts), the app's window stays and the place opens in the browser, as
// a new window does, so nothing is cut off and nothing is asked.
import { windowGoesItself } from "@leafen/shared-web/appWindow";
import { leaveForOwnPlace, openOwnPlace, openOwnPlaceLater } from "@leafen/shared-web/ownPlaces";
import { go } from "../router";
import { holdsAny } from "./holding";

/** Opens a place of Leafen's own, by its path. */
export function openPlace(path: string): void {
  if (windowGoesItself() && path.startsWith("/drive/")) go(path);
  else openOwnPlace(path, holdsAny);
}

/**
 * Takes the page itself to another place of Leafen's own. A browser asks
 * first while the page holds something; the app's window keeps the page and
 * opens the place in the browser instead.
 */
export function leaveFor(path: string): void {
  leaveForOwnPlace(path, holdsAny);
}

/** A tab opened by the press itself for a place still to be made; the app's window goes there itself once it is, as leaveFor does. */
export function openPlaceLater(): { to: (path: string) => void; no: () => void } {
  return openOwnPlaceLater(holdsAny);
}
