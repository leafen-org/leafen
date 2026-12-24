// What an app's frame lets its screen ask the browser for: the features its
// manifest names (device), and none else — a person's screen (screen.ts) and a
// guest's (guest.ts) alike. The screen's page has no origin, and Firefox and
// Safari read a feature named alone as let to the origin of the frame's
// address, which such a page isn't: so filling the screen, which takes the
// person's press, and keeping it on are let to whatever the frame shows (*),
// which is nothing but the app's own files (keepFrameTo). Where the person is
// is let to no frame, whatever a server says: the browser's one answer to
// Leafen would do for every app. The app asks this page (location.ts).

import { withoutLocation } from "@leafen/shared-web/appLocation";

const toWhatItShows = new Set(["fullscreen", "screen-wake-lock"]);

/** The allow attribute of an app's frame. */
export const frameAllows = (device: string[] | null | undefined): string =>
  withoutLocation(device ?? []).filter((each) => /^[a-z-]+$/u.test(each)).map((each) => (toWhatItShows.has(each) ? `${each} *` : each)).join("; ");
