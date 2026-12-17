// The packaged client's page runs only as the app's window, or in a frame of
// one of its own pages. The window shows other sites in frames — a web page a
// page embeds — and such a site can frame the app's page in turn, at an
// address it chose: there the page would run signed in, reach the app through
// the window's runtime as its own pages do (the runtime takes their requests
// for its own pages'), and take presses under the site's cover. The Mac's and
// the iPhone's web views draw a page of the app's own scheme in any frame,
// whatever its answer says of frames, so the page itself stops: imported
// first by main.tsx, before anything starts, it leaves the frame empty and
// goes no further. A server's page in a browser is framed as the server
// allows (its own headers), so this holds for the app's page alone.

import { isPackagedClient } from "./packagedOrigins";

/** Whether a frame of another site holds this page, anywhere above it. */
export function framedByAnotherSite(): boolean {
  if (window.top === window) return false;
  const own = window.location.origin;
  const ancestors = window.location.ancestorOrigins;
  if (ancestors) return Array.from(ancestors).some((origin) => origin !== own);
  for (let above: Window = window.parent; ; above = above.parent) {
    try {
      if (above.location.origin !== own) return true;
    } catch {
      return true;
    }
    if (above === above.parent) return false;
  }
}

if (isPackagedClient() && framedByAnotherSite()) {
  document.documentElement.replaceChildren();
  throw new Error("The app's page doesn't run in another site's frame.");
}
