// What the page holds of the person's that leaving it would lose — files
// uploading, a ZIP being made ready to download, an import's archives on
// their way, signing fields placed and not kept —: a window closed or taken
// elsewhere meanwhile cuts it off with nothing said. While the page holds any
// of it, it asks first, the way a browser closing it asks (its
// beforeunload); so does the Leafen app's window, whose title bar asks so
// before it takes the page away; and a place of Leafen's own the window would
// go to opens in the browser instead (openPlace).

import { losesTab } from "@leafen/shared-web/tabRest";
import { tellTab } from "@leafen/shared-web/tabState";

const held = new Set<string>();

/** Says that the page holds something, or no longer does, by a name of its own; the tab it is in hears of files going up. */
export function holds(what: string, on: boolean): void {
  if (on) held.add(what);
  else held.delete(what);
  tellTab({ uploading: held.has("uploads") || held.has("imports") });
}

/** Whether the page holds anything leaving it would lose. */
export function holdsAny(): boolean {
  return held.size > 0;
}

window.addEventListener("beforeunload", (event) => {
  if (held.size) event.preventDefault();
});
// Files going up the tab asks about itself (tabState.ts).
losesTab(() => [...held].some((what) => what !== "uploads" && what !== "imports"));
