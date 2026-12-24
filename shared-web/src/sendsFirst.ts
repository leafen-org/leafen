// A browser opened at its server's earlier address while it still keeps
// something there that no server has — lines typed on a page with the server
// away, a message's words, a file changed offline — goes on to the new address
// only once that has gone: what a browser keeps lies at the address it was
// written at, and no page of the new one reaches it. The server answers this
// browser at the earlier address as before for that while, by a cookie naming
// the address (internal/app/address_handoff_sends_first.go), so the place that
// was asked for opens there, in use, and its screens send what they keep as
// they do at every start. What the other services keep, their own screens send,
// opened beside this one out of sight. Once nothing is left and nobody is at
// the page, the browser goes on by itself; with something that doesn't go — a
// file whose editor has to be opened for it, a change the server refuses — it
// stays, and a card says so and lets the person go on without it
// (earlierAddressCards.ts).
//
// The Leafen app brings along what its tabs keep by itself
// (desktop/window_tab_carries.go).
import { inAppWindow } from "./appWindow";
import { loadSession } from "./authSessionStore";
import { saysWhatStays } from "./earlierAddressCards";
import { unsentByService, type KeepsHere } from "./keptByServices";
import { answersHere, goesOnNow } from "./sendsFirstHere";
import { mayOpenAnew, readTabRest, TAB_REST_MARK, TAB_RESTS_EVENT } from "./tabRest";

const LOOK_EVERY_MS = 3_000;
/** How long what is here has to go before the card says that some of it stays. */
const GOES_WITHIN_MS = 20_000;
const PAGES_ANSWER_MS = 8_000;

/** Where something of the person's is kept, and by which place each part of Leafen opens. */
export type Keeps = "pages" | KeepsHere;
const OPENS: Record<Keeps, string> = { pages: "/pages/home", messenger: "/messenger/", drive: "/drive/", office: "/office/" };
type Left = Record<Keeps, number>;

/** What a page of the pages' knows of its own: how many changes wait, and whether nobody is at it. */
export type OwnChanges = { waits: () => Promise<number>; rests: () => Promise<boolean> };

/** The part of Leafen a page is of, null for one that keeps nothing itself (an installed app's). */
function placeOf(path: string): Keeps | null {
  const first = path.split("/")[1];
  if (first === "messenger" || first === "drive" || first === "office") return first;
  return first === "apps" ? null : "pages";
}

const wait = (ms: number) => new Promise<void>((next) => { window.setTimeout(next, ms); });

/** Goes on to the new address, whatever is still here: the page there says what that is. */
function goesOn(): void {
  goesOnNow();
  window.location.reload();
}

/** A part of Leafen opened out of sight, for its screen to send what it keeps. */
function opensBeside(place: Keeps): HTMLIFrameElement {
  const frame = document.createElement("iframe");
  frame.src = OPENS[place];
  frame.title = "";
  frame.tabIndex = -1;
  frame.inert = true;
  frame.setAttribute("aria-hidden", "true");
  frame.style.cssText = "position:fixed;left:-2000px;top:0;width:1000px;height:700px;border:0;visibility:hidden";
  document.body.append(frame);
  return frame;
}

let asks = 0;
/** Whether the pages, opened beside, say that nothing of theirs waits, as they say a tab of theirs may rest (tabRest.ts). */
async function nothingWaitsIn(frame: HTMLIFrameElement): Promise<boolean> {
  const page = frame.contentWindow as (Window & typeof globalThis) | null;
  const root = frame.contentDocument?.documentElement;
  if (!page || !root) return false;
  const ask = (asks -= 1);
  page.dispatchEvent(new page.CustomEvent(TAB_RESTS_EVENT, { detail: ask }));
  for (let waited = 0; waited < PAGES_ANSWER_MS; waited += 250) {
    const said = readTabRest(root.getAttribute(TAB_REST_MARK), ask);
    if (said) return said.may;
    await wait(250);
  }
  return false;
}

let running: (() => void) | null = null;

/**
 * Has this page go on to the server's new address once this browser keeps
 * nothing here: a service's page as it opens (`send` puts what it keeps on the
 * server), the pages' once someone is signed in, with what they know of their
 * own changes. The later asked takes the place of the one before.
 */
export function goesOnOnceSent(send: () => Promise<unknown>, own?: OwnChanges): () => void {
  const place = placeOf(window.location.pathname);
  // A page out of sight sends what it keeps, and goes nowhere itself.
  const beside = window.parent !== window;
  if (inAppWindow() || (place === "pages" && !own && !beside)) return () => undefined;
  running?.();
  let live = true, clear = false, card: (() => void) | null = null, told = "";
  const since = Date.now(), frames = new Map<Keeps, HTMLIFrameElement>();

  const has = (one: Keeps, open: boolean) => {
    const frame = frames.get(one);
    if (open && !frame) frames.set(one, opensBeside(one));
    else if (!open && frame) {
      frame.remove();
      frames.delete(one);
    }
  };
  const left = async (user: string): Promise<Left> => {
    const services = await unsentByService(user);
    if (own) return { ...services, pages: await own.waits() };
    // What the pages keep only they can tell: asked once they are open beside, till they say there is none.
    const pages = frames.get("pages");
    clear ||= pages !== undefined && await nothingWaitsIn(pages);
    return { ...services, pages: clear ? 0 : 1 };
  };
  const look = async () => {
    const user = loadSession()?.user.id;
    // Nobody signed in: whoever logs in here sends what is theirs then.
    if (!user) return;
    answersHere();
    await send();
    const now = await left(user);
    if (!live) return;
    for (const one of Object.keys(OPENS) as Keeps[]) if (one !== place) has(one, now[one] > 0);
    const some = Object.values(now).some((count) => count > 0);
    if (!some && await (own?.rests ?? mayOpenAnew)() && live) return goesOn();
    // What keeps it here, once that didn't go within a while: said anew only as that changes.
    const stays = some && Date.now() - since > GOES_WITHIN_MS ? (Object.keys(OPENS) as Keeps[]).filter((one) => now[one] > 0) : [];
    if (told === stays.join()) return;
    told = stays.join();
    card?.();
    card = stays.length ? saysWhatStays(stays.filter((one) => one !== place), OPENS, goesOn) : null;
  };
  const stop = () => {
    live = false;
    card?.();
    for (const one of [...frames.keys()]) has(one, false);
    if (running === stop) running = null;
  };
  running = stop;
  void (async () => {
    while (live) {
      // What can't be read now is unknown, never none: it is looked at again.
      await (beside ? send() : look()).catch(() => undefined);
      await wait(LOOK_EVERY_MS);
    }
  })();
  return stop;
}
