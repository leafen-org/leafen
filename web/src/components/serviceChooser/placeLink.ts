import { useMemo, useSyncExternalStore } from "react";
import { followScreenKind, phoneScreen } from "@/lib/screenKind";
import { ownPlaceLink } from "../../../../shared-web/src/ownPlaces";

/** A link an icon of the service chooser's is drawn as: its address, and the tab of its own it opens in. */
export type PlaceLink = ReturnType<typeof ownPlaceLink>;

/** The link to a place of the server's, or null where its icon is a button that opens it through the chooser's one way to a place. */
export type LinkTo = (path: string) => PlaceLink | null;

/**
 * What an icon of the service chooser's is — the pages', a service's beside
 * them, an installed app's —, decided here for all of them. In a computer's
 * browser it is a link that opens the service in a tab of its own, with no
 * hold on this one, so the chooser stays in the tab it is in, and the
 * browser's own ways with a link (a background tab, a window, its menu) work
 * on it as on any other; no script opens the tab, so no popup blocker stops
 * it. The app's window, which opens a service in this computer's browser
 * logged in, and a phone's browser, where a tab beside is out of sight, keep
 * the chooser's one way (ServiceChooser openPath). A phone is what
 * lib/screenKind.ts calls one; a tablet, an iPad's Safari among them, is
 * none there and has its tabs in sight, so it has the link.
 */
export function useLinkTo(inApp: boolean): LinkTo {
  const phone = useSyncExternalStore(followScreenKind, phoneScreen, () => false);
  return useMemo(() => (path) => (inApp || phone ? null : ownPlaceLink(path)), [inApp, phone]);
}
