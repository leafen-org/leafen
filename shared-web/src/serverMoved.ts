// The server's address changed under an open page: its earlier one forwards a
// request to the same place at the new one for a while
// (internal/app/server_address_forwarding.go), and a browser leaves its
// sign-in behind on the way, which would read as signed out. So a request
// answered so goes again where the server now answers, and the page's next ones
// go there at once (serverOrigin.ts noteServerMovedTo). Its live connections
// are for pages of the server's own address, so the page itself opens there
// soon: in a browser by itself, as nobody is at it, loaded again at the earlier
// address, which takes the sign-in along; in a tab of the Leafen app's, by the
// app. What this device keeps for the server stays at the address it was
// written at, where no page is any more after that: it is all sent first
// (sendsFirst.ts), as by a page opened there later.
import { inAppWindow } from "./appWindow";
import { loadSession } from "./authSessionStore";
import { forwardedTo, signInMayGoTo } from "./forwardedAddress";
import { unsentInServices } from "./keptByServices";
import { answersHere, leftNoted, sendsFirstHere } from "./sendsFirstHere";
import { noteServerMovedTo, serverChosenForPage } from "./serverOrigin";
import { holdsTab } from "./tabRest";

/**
 * Whether an answer came by the server's earlier address, so that the request
 * is to go again: the page's requests go to the new one from then on. The
 * Leafen app's own page, pointed at its server by its profile, goes by that.
 */
export function followsServer(asked: string, response: Response): boolean {
  const moved = response.redirected && !serverChosenForPage() ? forwardedTo(asked, response.url) : null;
  if (!moved || !signInMayGoTo(moved)) return false;
  goesThere(moved.origin);
  return true;
}

const senders = new Set<() => Promise<unknown>>();

/** Names how a service puts on the server what this device keeps for it (writtenHere.ts), beside what it sends by itself; returns the way to stop. */
export function sendsWhatWaits(send: () => Promise<unknown>): () => void {
  senders.add(send);
  return () => void senders.delete(send);
}

const sends = () => Promise.all([...senders].map((send) => send().catch(() => undefined)));

async function allThere(): Promise<boolean> {
  const user = loadSession()?.user.id;
  if (!user) return true;
  await sends();
  return await unsentInServices(user).catch(() => 1) === 0;
}

const LOAD_AGAIN_MS = 10_000;
// Its code comes from the earlier address, which answers for it once told that this browser still sends from there.
function goesOnOnceSent(): void {
  answersHere();
  void import("./sendsFirst").then((loaded) => loaded.goesOnOnceSent(sends), () => window.setTimeout(goesOnOnceSent, LOAD_AGAIN_MS));
}

/** How long a tab of the app's holds on to the earlier address for what waits here to be sent. */
const SENDS_FIRST_MS = 20_000;
let leaving = false;

function goesThere(origin: string): void {
  noteServerMovedTo(origin);
  if (leaving) return;
  leaving = true;
  // The app brings along what is on this device by itself, whichever service's it is, once no page of the address is open
  // (writtenCarried.ts): there it is waited for a while only, to go the usual way.
  const until = inAppWindow() ? Date.now() + SENDS_FIRST_MS : Infinity;
  holdsTab(async () => !await allThere() && Date.now() < until);
  if (!inAppWindow()) goesOnOnceSent();
}

// What the earlier address still keeps of this browser's is said at the new one (leftAtEarlier.ts).
if (typeof window !== "undefined" && leftNoted()) void import("./leftAtEarlier").then((loaded) => loaded.saysWhatWasLeft(), () => undefined);
// Opened at the server's earlier address with something here still to send.
if (typeof window !== "undefined" && sendsFirstHere()) goesOnOnceSent();

// The Leafen app says so to a page in one of its tabs, once it followed the
// server there itself (desktop/window_tab_follows.go): the earlier address may
// answer nothing any more.
if (typeof window !== "undefined") {
  window.addEventListener("leafen:server-moved", (event) => {
    const origin = event instanceof CustomEvent ? (event.detail as unknown) : null;
    if (!inAppWindow() || typeof origin !== "string") return;
    try {
      const to = new URL(origin);
      if (to.origin !== window.location.origin && signInMayGoTo(to)) goesThere(to.origin);
    } catch {
      // Not an address.
    }
  });
}
