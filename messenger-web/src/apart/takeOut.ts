// A window of an app's, or a workflow's form, taken out of the page into a
// browser window of its own ("Open in new window" at its head), what is written
// in it going along. Its address holds a key this page makes up and nothing
// else; what the window is of is handed to the server under that key, which
// gives it once, to a page of the same sign-in (ApartPage.tsx).
import { inAppWindow, windowGoesItself } from "@leafen/shared-web/appWindow";
import { bytesHex, randomBytes } from "@leafen/shared-web/browserCrypto";

import { sayCant, sayWhy } from "../act";
import { callMethod } from "../api";
import { listen } from "../liveBus";
import { narrow } from "../phone";
import type { Words } from "../words";

const PLACE = "/messenger/window/";
const SIZE = "popup,width=560,height=760";
// How long the new window has to take it, before it stays here after all.
const WAIT_MS = 20_000;

/** The key a page's address holds: "" for a window taken already, null for any other page. */
export const apartKey = (path = window.location.pathname): string | null =>
  path === PLACE.slice(0, -1) || path === PLACE ? "" : path.startsWith(PLACE) ? path.slice(PLACE.length) : null;

/** Whether a window here may be taken out: not one that was, not on a phone, nor in an older app's window. */
export const takesOut = (): boolean => apartKey() === null && !narrow() && !windowGoesItself();

// How often this page looks whether the new window is still there.
const LOOK_MS = 1000;

// Opened by the press itself: one opened after an answer is one the browser stops. The app gives a place of its own a
// tab; a window opened empty and pointed there is one of the app's own, as the browser's.
function openWindow(place: string): Window | null {
  if (!inAppWindow()) return window.open(place, "_blank", SIZE);
  const opened = window.open("", "_blank", SIZE);
  if (opened) opened.location.href = new URL(place, window.location.href).href;
  return opened;
}

// Refused where it was sent in or closed there already, which is as it should be.
async function closeLeft(method: string, args: Record<string, string>) {
  const answer = await callMethod(method, args);
  if (!answer.ok && answer.error !== "view_not_found" && answer.error !== "already_answered") sayWhy(answer.error);
}

/**
 * Takes a window out, as it is pressed. It leaves this page at once (hide), comes back where the new one never took it
 * (show), and is this page's no more once it did (gone). left is what closes it, called once the new window is no longer
 * there: it says so itself as it goes, as far as it can, and this page after it.
 */
export async function takeOut(t: Words, what: Record<string, string>, on: {
  hide: () => void; show: () => void; gone: () => void; left?: [method: string, args: Record<string, string>];
}): Promise<void> {
  const key = bytesHex(randomBytes(32));
  const opened = openWindow(PLACE + key);
  if (!opened) return sayCant(t("apartStopped"));
  opened.opener = null;
  const gone = () => {
    on.gone();
    const look = window.setInterval(() => {
      if (!opened.closed) return;
      window.clearInterval(look);
      if (on.left) window.setTimeout(() => void closeLeft(...on.left!), LOOK_MS);
    }, LOOK_MS);
  };
  on.hide();
  let over = false;
  const end = (then: () => void) => {
    if (over) return;
    over = true;
    off();
    then();
  };
  const off = listen((event) => event.type === "window_taken" && event.key === key && end(gone));
  const answer = await callMethod("windows.handOver", { ...what, key });
  if (!answer.ok) {
    opened.close();
    return end(() => (on.show(), sayWhy(answer.error)));
  }
  await new Promise((done) => window.setTimeout(done, WAIT_MS));
  if (over) return;
  // Taken meanwhile, with nothing heard of it, it is gone all the same.
  const back = await callMethod("windows.takeBack", { key });
  end(back.ok || back.error !== "window_not_found" ? () => (on.show(), sayCant(t("apartNotOpened"))) : gone);
}
