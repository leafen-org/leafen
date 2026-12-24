// While a window or menu of Leafen's shuts the page under it, what the page
// frames — an app's screen, a site embedded in it — is shut with it: it
// takes neither the whole screen over the window nor the keys typed in it,
// and a window that came at an app's word, or by no press of the person's on
// Leafen, takes no press for a moment (shared-web pressGuard.ts). Held here
// for every window the shared layer draws (overlayLayer.ts, through
// modalFocus.ts and pageHoverShield.ts), so no window asks for it itself.
import { letGoOfFrame } from "../../../shared-web/src/framesOfOthers";
import { guardWindow, leaveFullScreen, type WindowGuard } from "../../../shared-web/src/pressGuard";
import { sinceOwnPress } from "./ownPress";

/** The frames of an app's screen: a page plugin's, and a service app's place in a page. */
const APP_FRAMES = "iframe[data-app-frame], iframe[data-app-place-frame], iframe[data-platform-seat-frame]";
/** A window that comes this long after the person's last press on Leafen didn't come by it. */
const OWN_PRESS_MS = 1_000;
/** How long a window an app asked for may take to show: its code may still be on its way. */
const COMING_MS = 3_000;

let coming = Number.NEGATIVE_INFINITY;
let standing: { window: Element; inside: readonly Element[]; guard: WindowGuard; held: number } | null = null;

/** The next window comes at an app's word: its presses wait a moment, whatever the person pressed before. */
export function windowFromApp() {
  coming = performance.now();
}

/** Holds the page's frames under a window — its own element first, then what it owns — until the returned call. */
export function holdFramesUnder(open: readonly Element[]): () => void {
  const window = open[0];
  if (!window) return () => {};
  if (standing?.window === window) {
    standing.inside = open;
  } else {
    standing?.guard.end();
    const waits = performance.now() - coming < COMING_MS || (sinceOwnPress() > OWN_PRESS_MS && document.querySelector(APP_FRAMES) !== null);
    coming = Number.NEGATIVE_INFINITY;
    const now = { window, inside: open, held: 0 };
    standing = { ...now, guard: guardWindow({ inside: () => (standing?.window === window ? standing.inside : open), waits, stop: letGoOfFrame }) };
  }
  const mine = standing;
  mine.held += 1;
  return () => {
    mine.held -= 1;
    // A window whose own parts changed is held again at once.
    queueMicrotask(() => {
      if (mine.held > 0) return;
      mine.guard.end();
      if (standing === mine) standing = null;
    });
  };
}

// A menu or a card floating over the page shuts it from the pointer alone;
// opened by a press on Leafen, only the whole screen is kept from the
// page's frames.
let floating: readonly Element[] | null = null;
const overFloating = () => {
  const whole = document.fullscreenElement;
  return floating !== null && whole?.tagName === "IFRAME" && !floating.some((part) => part.contains(whole));
};
const keepScreen = () => { if (overFloating()) leaveFullScreen(overFloating); };

/** Holds the page's frames out of the whole screen while these float over the page; null once none does. */
export function holdFramesUnderFloating(open: readonly Element[] | null) {
  if (!floating !== !open) {
    if (open) document.addEventListener("fullscreenchange", keepScreen);
    else document.removeEventListener("fullscreenchange", keepScreen);
  }
  floating = open;
}
