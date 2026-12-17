// Leaving the messenger for good on this computer — signing out: what is
// written but not on the server yet is put there first, and whether all of
// it is there says if the reader must be asked. Whatever holds something of
// the reader's only here registers how it is kept.
import { inAppWindow } from "@leafen/shared-web/appWindow";

import { settled, waiting } from "./api";
import { sendAllHeld } from "./deviceDrafts";

type Keeper = () => Promise<boolean> | boolean;
const keepers = new Set<Keeper>();

// The longest the reader waits for it.
const LONGEST_MS = 5000;

/** Registers how something written here is put on the server: it answers
 * whether it is there. The answer lets it go. */
export function onLeaving(keeper: Keeper): () => void {
  keepers.add(keeper);
  return () => void keepers.delete(keeper);
}

/** Puts everything written here on the server; whether all of it is there —
 * what this device kept of boxes left earlier too, once the open ones kept theirs. */
export async function keepAll(): Promise<boolean> {
  const open = [...keepers].map((keeper) => keeper());
  const all = Promise.all([settled(), ...open, sendAllHeld()]).then((kept) => kept.every(Boolean));
  return Promise.race([all, new Promise<boolean>((done) => window.setTimeout(() => done(false), LONGEST_MS))]);
}

// Whether something asked to be kept, as the page was asked last, didn't get there.
let unkept = false;

// Asked whether the page holds something unsent, the way a browser closing it
// asks (its beforeunload), whatever waits to be kept goes at once; in the
// Leafen app's window, whose title bar asks so before it takes the page away
// (back to the services, or opened on the web) and goes once it says nothing
// twice, the page holds while any of it is on its way or didn't get there. A
// browser closing it asks nothing more of the reader than before.
window.addEventListener("beforeunload", (event) => {
  let holds = false;
  const sent: Promise<boolean>[] = [];
  for (const keeper of keepers) {
    const kept = keeper();
    if (kept === false) holds = true;
    else if (kept !== true) sent.push(kept);
  }
  void Promise.all(sent).then((kept) => (unkept = !kept.every(Boolean)));
  if (inAppWindow() && (holds || unkept || waiting())) event.preventDefault();
});
