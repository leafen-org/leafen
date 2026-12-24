// Leaving the messenger for good on this computer — signing out: what is
// written but not on the server yet is put there first, and whether all of
// it is there says if the reader must be asked. Whatever holds something of
// the reader's only here registers how it is kept.
import { inAppWindow } from "@leafen/shared-web/appWindow";
import { signInEnded } from "@leafen/shared-web/commonSignIn";
import { sendsWhatWaits } from "@leafen/shared-web/serverMoved";
import { losesTab } from "@leafen/shared-web/tabRest";

import { settled, waiting } from "./api";
import { sendAllHeld } from "./deviceDrafts";
import { allSent } from "./outgoing";

type Keeper = () => Promise<boolean> | boolean;
const keepers = new Set<Keeper>();
// Whether leaving loses nothing of each, for those who can say so at once: this device keeps it too (deviceDrafts.ts),
// or there is nothing.
const onDevice = new Map<Keeper, () => boolean>();

// The longest the reader waits for it.
const LONGEST_MS = 5000;

/** Registers how something written here is put on the server: it answers
 * whether it is there; `kept`, whether this device has it meanwhile, or
 * there is nothing. The answer lets it go. */
export function onLeaving(keeper: Keeper, kept?: () => boolean): () => void {
  keepers.add(keeper);
  if (kept) onDevice.set(keeper, kept);
  return () => {
    keepers.delete(keeper);
    onDevice.delete(keeper);
  };
}

const hereAlone = () => [...keepers].some((keeper) => !(onDevice.get(keeper)?.() ?? keeper() !== false));

// Its tab in the app's window closed, only what isn't on the device either is lost: waited for a moment where it is on
// its way.
losesTab(async () => {
  const here = [...keepers].filter((keeper) => !onDevice.get(keeper)?.()).map((keeper) => keeper());
  if (here.includes(false)) return true;
  return (await Promise.all(here)).every(Boolean) ? false : true;
});

/** Puts everything written here on the server; whether all of it is there —
 * what this device kept of boxes left earlier too, once the open ones kept
 * theirs, and the messages sent that wait for those before them. One that
 * says at once it can't be put there answers at once, the rest going on. */
export async function keepAll(): Promise<boolean> {
  const open = [...keepers].map((keeper) => keeper());
  const all = Promise.all([settled(), ...open, sendAllHeld(), allSent()]).then((kept) => kept.every(Boolean), () => false);
  if (open.includes(false)) return false;
  return Promise.race([all, new Promise<boolean>((done) => window.setTimeout(() => done(false), LONGEST_MS))]);
}

sendsWhatWaits(keepAll);

// Whether something asked to be kept, as the page was asked last, didn't get there.
let unkept = false;

// Asked whether the page holds something unsent, the way a browser closing it
// asks (its beforeunload), whatever waits to be kept goes at once; in the
// Leafen app's window, whose title bar asks so before it takes the page away
// (back to the services, or opened on the web) and goes once it says nothing
// twice, the page holds while any of it is on its way or didn't get there. A
// browser closing it asks nothing more of the reader than before. Gone to sign
// in anew, its sign-in ended, nothing reaches the server: what this device
// keeps is in its box once the same person is back, and only what is here
// alone holds the page. The page asking so of itself, as it may open again by
// itself (shared-web tabRest.ts mayOpenAnew), holds as the window's asking does.
window.addEventListener("beforeunload", (event) => {
  if (signInEnded()) {
    if (inAppWindow() && hereAlone()) event.preventDefault();
    return;
  }
  let holds = false;
  const sent: Promise<boolean>[] = [];
  for (const keeper of keepers) {
    const kept = keeper();
    if (kept === false) holds = true;
    else if (kept !== true) sent.push(kept);
  }
  void Promise.all(sent).then((kept) => (unkept = !kept.every(Boolean)));
  if ((inAppWindow() || !event.isTrusted) && (holds || unkept || waiting())) event.preventDefault();
});
