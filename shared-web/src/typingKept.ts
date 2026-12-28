// What the person types goes where they write: a frame that holds someone
// else's page — an app's box in a page, a site embedded in one, a preview in
// a message — has the focus only once they press in it, go into it with Tab,
// or Leafen's own page gives it. One whose code takes it while they write has
// it taken back before the next key, the caret and what was chosen as they
// were; one that goes on taking it is let go (framesOfOthers.ts). Every
// service's screens have this from their first file (main.tsx), for every
// field they draw, and scripts/check-web-app-boundaries.mjs sees that they do.
//
// A browser may keep a frame's code from the focus itself, which leaves even a
// letter being composed as it is: Chrome does for a sealed frame, and for any
// other whose `allow` says so (focusNotTaken). Leafen's own script in an app's
// page does the same where the browser doesn't (internal/appframe/focus.go).
// The rest is done here, by what the page can tell of a person's going in:
//   - the page's own giving is told on the frame itself (focusin), and a Tab
//     is a key of the page's;
//   - an app's frame tells of each press in it (framePresses.ts), and has the
//     focus again should that be told late; Safari has any frame :active while
//     it is pressed;
//   - of another site's frame Chrome tells the page nothing: a mouse that
//     pressed in it was last seen on its way there;
//   - no hand comes to a frame between two keys.
// What comes in where the frame's code couldn't have taken it is the person's
// own way there, however little is told of it: a screen reader's, say.
import { focusKeptByBrowser, followFramePresses, onFramePress, pressedInAt, tellsPresses } from "./framePresses";
import { countTakes, focusInOthers, letGoOfFrame } from "./framesOfOthers";
import { keepsOwnFocusOutOfSight, outOfSight } from "./outOfSight";

/** For a frame's `allow`: its code doesn't take the focus unless the person just pressed in it, or it has it already. */
export const focusNotTaken = "focus-without-user-activation 'none'";

/** A key pressed on Leafen's page this lately: the person goes by the keys, wherever they lead. */
const byKeysMs = 10_000;
/** A Tab leads into a frame at once. */
const tabMs = 500;
/** A press in a frame has the focus go there within this. */
const pressMs = 1_000;
/** Between two keys: a hand comes from the keys to a frame no sooner than this. */
const betweenKeysMs = 400;
/** After its last press in a frame, Chrome lets the frame's code take the focus this long. */
const lastPressMs = 6_000;
/** After a press on the page a finger isn't in a frame yet. */
const fingerMs = 1_000;
/** When the focus is looked for once it went into a frame: in a page of Leafen's own there, one it frames has it, and tells of a press in it, a moment later. */
const lookAfter = [0, 10, 30, 80], lookAfterOwn = [4, 10, 30, 80];
/** How often the focus is looked for while the page's window is behind others, when no taking of it is told. */
const lookEvery = 250;

const typed = /^(?:text|search|email|url|tel|password|number|date|time|datetime-local|month|week|)$/u;

/** Whether keys write in it: a text, a field, or a table's cell, which takes the first letter typed on it. */
function writtenIn(place: Element | null): place is HTMLElement {
  if (!(place instanceof HTMLElement)) return false;
  return place.isContentEditable || place instanceof HTMLTextAreaElement || (place instanceof HTMLInputElement && typed.test(place.type))
    || place.matches('[role="gridcell"], [role="textbox"], [role="searchbox"], [role="combobox"]');
}

/** Whether the page hears of every press in a frame as the frame being :active: Safari's engine, on a Mac, an iPhone or an iPad. */
const pressTold = () => /AppleWebKit/u.test(navigator.userAgent) && !/Chrome|Chromium|Edg\/|Android/u.test(navigator.userAgent);

// Before anything else that waits its turn on the page: each moment the focus is away, a key may go with it.
const soon = (run: () => void): void => {
  const { scheduler } = window as Window & { scheduler?: { postTask?: (run: () => void, how: { priority: string }) => Promise<unknown> } };
  if (scheduler?.postTask) void scheduler.postTask(run, { priority: "user-blocking" });
  else window.setTimeout(run);
};

let keeping = false;

/** Keeps what is typed on this page where it is written, from now on. */
export function keepTyping(): void {
  if (keeping || typeof window === "undefined") return;
  keeping = true;
  keepsOwnFocusOutOfSight();
  // Fewer than in a window: each may cost the person the letter they were putting together.
  const takes = countTakes(3);
  let keyAt = Number.NEGATIVE_INFINITY, tabbed = false;
  // The pointer as last told: where, how far it came since it was told before, and whether it moved since its last press, went out of the window, and is a mouse.
  let pointer: { at: number; x: number; y: number; step: number; moved: boolean; away: boolean; mouse: boolean } | null = null;
  // When the person was last in a frame, as they went in and as they came back from it.
  const inAt = new WeakMap<HTMLIFrameElement, number>();
  let within: HTMLIFrameElement | null = null;
  // The last press on Leafen's page, a key's or the pointer's: a press in a frame before it is over with.
  let ownAt = Number.NEGATIVE_INFINITY;
  let taken: { frame: HTMLIFrameElement; at: number } | null = null;
  // What has the focus on Leafen's page, and what had it as the page's window hears that the focus left.
  let has: HTMLElement | null = null, had: HTMLElement | null = null, leftAt = Number.NEGATIVE_INFINITY;
  let looking = 0;

  const key = (event: KeyboardEvent) => {
    if (!event.isTrusted || /^(?:Shift|Control|Alt|Meta|CapsLock)$/u.test(event.key)) return;
    keyAt = ownAt = performance.now();
    tabbed = event.key === "Tab";
  };
  const point = (event: PointerEvent) => {
    if (!event.isTrusted) return;
    const { clientX: x, clientY: y } = event, pressed = event.type === "pointerdown" || event.type === "pointerup";
    const mouse = event.pointerType === "mouse", away = mouse && event.type === "pointerout" && event.relatedTarget === null;
    // What moves under a pointer at rest tells of it too: only its own move counts.
    if (!pressed && pointer?.x === x && pointer.y === y && pointer.away === away) return;
    pointer = { at: performance.now(), x, y, step: pointer ? Math.hypot(x - pointer.x, y - pointer.y) : 0, moved: !pressed, away, mouse };
    if (event.type === "pointerdown") ownAt = pointer.at;
  };

  // Whether an app's frame told of a press in it that had the focus go there.
  const pressedIn = (frame: HTMLIFrameElement): boolean => {
    const at = pressedInAt(frame) ?? Number.NEGATIVE_INFINITY;
    return at > ownAt && performance.now() - at < pressMs;
  };
  // Whether the frame's code could take the focus now: not an app's, whose page runs Leafen's script; of another site's,
  // Safari's only once the person was in it, Chrome's only as they just were. An older browser keeps nothing back.
  const couldTake = (frame: HTMLIFrameElement): boolean => {
    if (!focusKeptByBrowser() && !pressTold()) return true;
    if (tellsPresses(frame)) return false;
    const at = inAt.get(frame);
    return at !== undefined && (pressTold() || performance.now() - at < lastPressMs);
  };
  // Whether the person went into the frame themselves, as far as the page can tell.
  const wentIn = (frame: HTMLIFrameElement): boolean => {
    const now = performance.now();
    if (tabbed && now - keyAt < tabMs) return true;
    if (frame.matches(":active") || pressedIn(frame)) return true;
    if (now - keyAt < betweenKeysMs && (pointer === null || pointer.at < keyAt)) return false;
    if (!couldTake(frame)) return true;
    if (tellsPresses(frame) || pressTold()) return false;
    if (pointer === null || pointer.away) return true;
    if (!pointer.mouse) return now - pointer.at > fingerMs;
    // A mouse goes into a frame from where it was told last: no farther than it was going, and not from where it rests since its press.
    const { x, y } = pointer, box = frame.getBoundingClientRect(), reach = Math.max(24, 3 * pointer.step);
    return pointer.moved && x > box.left - reach && x < box.right + reach && y > box.top - reach && y < box.bottom + reach;
  };
  const isIn = (frame: HTMLIFrameElement) => {
    within = frame;
    inAt.set(frame, performance.now());
  };
  // Whether what they type is at stake: they write somewhere, or go by the keys — not where they just opened the app
  // itself or another place to work in (data-work-frame), or a box of its own such as a cell's editor.
  const atStake = (frame: HTMLIFrameElement, from: HTMLElement | null): boolean => {
    if (writtenIn(from) && from.isConnected) return true;
    if (performance.now() - keyAt > byKeysMs || frame.matches("[data-app-frame], [data-work-frame]")) return false;
    const box = frame.closest('[role="dialog"], [role="menu"]');
    return !box || Boolean(from?.isConnected && box.contains(from));
  };
  const takeBack = (frame: HTMLIFrameElement, to: HTMLElement | null) => {
    taken = { frame, at: performance.now() };
    // One out of sight goes by itself, once what it is open for is done.
    if (!outOfSight(frame) && takes.took(frame)) letGoOfFrame(frame);
    if (to?.isConnected) to.focus({ preventScroll: true });
    // Nowhere to go back to: the page itself has it. Safari leaves a frame with it that is only told to give it up.
    if (document.activeElement === frame) {
      const page = document.createElement("span");
      page.tabIndex = -1;
      document.body.append(page);
      page.focus({ preventScroll: true });
      page.remove();
    }
  };

  const focused = (event: FocusEvent) => {
    has = event.target instanceof HTMLElement ? event.target : null;
    if (within && has !== within) {
      inAt.set(within, performance.now());
      within = null;
    }
    if (has?.tagName === "IFRAME") isIn(has as HTMLIFrameElement);
  };
  const unfocused = (event: FocusEvent) => {
    if (event.target !== has) return;
    had = has;
    leftAt = performance.now();
    has = null;
  };
  // Heard on the page's window once the focus went out of it: into a frame, or to another window.
  const left = (event: FocusEvent) => {
    if (event.target !== window) return;
    const from = has ?? (performance.now() - leftAt < 50 ? had : null), frame = document.activeElement;
    window.clearInterval(looking);
    if (frame?.tagName !== "IFRAME") {
      // Another window has the keys: a frame that takes the focus meanwhile would have them as this one comes back.
      if (writtenIn(from)) looking = window.setInterval(() => {
        const now = document.activeElement;
        if (document.hasFocus()) window.clearInterval(looking);
        else if (outOfSight(now) || focusInOthers(now)) takeBack(now, from);
      }, lookEvery);
      return;
    }
    const taker = frame as HTMLIFrameElement, unseen = outOfSight(taker);
    // Nobody goes into one out of sight.
    if (!unseen && (!atStake(taker, from) || wentIn(taker))) return isIn(taker);
    const after = taker.contentDocument && !unseen ? lookAfterOwn : lookAfter;
    const look = (turn: number) => {
      // Given by Leafen's page, the frame said so right after (focusin); pressed in, it may have told only now.
      if (has === taker || document.activeElement !== taker || pressedIn(taker)) return;
      if (unseen || focusInOthers(taker)) takeBack(taker, from);
      else if (turn + 1 < after.length) window.setTimeout(look, after[turn + 1], turn + 1);
    };
    if (after[0]) window.setTimeout(look, after[0], 0);
    else soon(() => look(0));
  };

  followFramePresses();
  onFramePress((frame) => {
    if (taken?.frame !== frame || performance.now() - taken.at > pressMs) return;
    taken = null;
    takes.pressed(frame);
    isIn(frame);
    frame.focus({ preventScroll: true });
    frame.contentWindow?.focus();
  });
  window.addEventListener("keydown", key, true);
  for (const type of ["pointerdown", "pointerup", "pointermove", "pointerover", "pointerout"] as const) window.addEventListener(type, point, { capture: true, passive: true });
  window.addEventListener("focusin", focused, true);
  window.addEventListener("focusout", unfocused, true);
  window.addEventListener("blur", left);
  has = document.activeElement instanceof HTMLElement && document.activeElement !== document.body ? document.activeElement : null;
}

keepTyping();
