// At the server's new address, what this browser still keeps at the earlier one
// is said, as no page here can reach it: what of a person's didn't go before
// the browser went on (sendsFirst.ts), noted by the page that took it in here
// (internal/app/address_handoff_pages.go). The earlier address opens for it
// from the card, and stays open there till all has gone. A note naming an
// address the server doesn't call its own earlier one says nothing: a page
// elsewhere could have sent the browser here with it. In the Leafen app's window
// it is what the app couldn't bring along by itself (writtenCarried.ts).
import { inAppWindow } from "./appWindow";
import { loadSession } from "./authSessionStore";
import { saysWhatWasLeftAt } from "./earlierAddressCards";
import { forgetLeft, leftNoted } from "./sendsFirstHere";
import { readRuntimeConfig } from "./serverOrigin";

/** On the earlier address, opens what waits there rather than going on (address_handoff_sends_first.go). */
const STAYS = "#leafen-stays";
const SETTINGS_WITHIN_MS = 10_000;

export async function saysWhatWasLeft(): Promise<void> {
  if (window.parent !== window) return;
  const note = leftNoted();
  if (!note || note.app !== inAppWindow()) return;
  if (!note.app) {
    const earlier = (await readRuntimeConfig(SETTINGS_WITHIN_MS))?.earlierAddresses;
    // Not forwarding any more, it opens nothing: what is there can't be reached by anyone.
    if (!Array.isArray(earlier) || !earlier.includes(note.from)) return;
  }
  let card: (() => void) | null = null;
  const follow = () => {
    const now = leftNoted(), user = loadSession()?.user.id;
    const says = now !== null && now.from === note.from && user !== undefined && (now.users.length > 0 || now.over.includes(user));
    if (says === (card !== null)) return;
    card?.();
    // The Leafen app tries again by itself as it starts: nothing is opened there.
    const opens = note.app ? null : () => window.location.assign(`${note.from}/${STAYS}`);
    card = says ? saysWhatWasLeftAt(note.from, opens, () => { forgetLeft(); follow(); }) : null;
  };
  follow();
  // Signed in, put away or sent since, in any tab.
  window.addEventListener("storage", follow);
}
