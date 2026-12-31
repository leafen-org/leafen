// An app its person just opened by a press has the keys: its screen the focus,
// and the caret in the field it opens with, so what they type next goes in with
// no second press (docs/platform-apps.md "Where the keys go as the app opens").
// A browser gives a sealed frame none of that by itself: Chrome keeps the
// frame's code from the focus till the person is in it, and none has a frame's
// autofocus take it. So this page gives the focus, and Leafen's own script in
// the app's page puts it in the field (internal/appframe/focus_opened.go).
//
// Only as a press of theirs opened the app (shared-web openedByPress.ts), on its
// own page. It is taken from nowhere else they are: a tab behind waits for its
// first look, a page whose window is behind another, or whose address bar is
// typed in, for them to come to it, and what has the focus here — a button they
// are to press first, a window over the screen — keeps it. Not on a touch
// screen, where a field with the focus raises the keyboard.
import { focusGiven } from "@leafen/shared-web/appFiles";
import { workedInAt } from "@leafen/shared-web/framePresses";
import { openedByPress } from "@leafen/shared-web/openedByPress";
import { TOUCH_SCREEN_QUERY } from "@leafen/shared-web/touchScreen";

/** In the name of a frame its page tells of itself in: this page may give it the focus. */
const NAME = "leafen-opened";

export type OpenedFocus = {
  /** The screen is opened anew: what was typed as it had nothing to take it is no use of the app. */
  anew: () => void;
  /** A line stands over the screen, which the keys are not to go to under it; and the screen is seen. */
  covered: () => void;
  seen: () => void;
};

/** An app's frame that is given no focus. */
export const unfocused: OpenedFocus = { anew: () => {}, covered: () => {}, seen: () => {} };

/** Gives an app's frame, not in the page yet, the focus once its page is there, where its person opened it by a press just now. */
export function focusAsOpened(frame: HTMLIFrameElement): OpenedFocus {
  if (!openedByPress() || window.matchMedia(TOUCH_SCREEN_QUERY).matches) return unfocused;
  frame.name = `${NAME} ${frame.name}`.trim();
  // Since it was opened last.
  let since = Number.NEGATIVE_INFINITY;
  const used = () => workedInAt(frame) > since;
  let there = false, left = false;
  const give = () => {
    if (!there || document.visibilityState !== "visible" || !document.hasFocus()) return;
    there = false;
    const on = document.activeElement;
    if (used() || document.querySelector("dialog[open]") || (on !== null && on !== document.body && on !== frame)) return;
    // The page the frame had before this one took the focus with it, though the frame has it still.
    if (on === frame) frame.blur();
    focusGiven(frame, used);
    frame.focus({ preventScroll: true });
    frame.contentWindow?.postMessage({ leafen: "focus" }, "*");
  };
  // Its page is there: one drawn again before they used it, or gone on to by itself, too.
  window.addEventListener("message", (event) => {
    if (event.source !== frame.contentWindow || (event.data as { leafen?: unknown } | null)?.leafen !== "opens") return;
    there = true;
    give();
  });
  window.addEventListener("focus", give);
  document.addEventListener("visibilitychange", give);
  return {
    anew: () => {
      since = performance.now();
      there = left = false;
    },
    covered: () => {
      if (document.activeElement !== frame) return;
      frame.blur();
      left = true;
    },
    seen: () => {
      there ||= left;
      left = false;
      give();
    },
  };
}
