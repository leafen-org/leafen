// The windows Leafen draws over a frame that holds someone else's page — an
// app's screen, a site embedded in a page — are answered by the person's own
// hand, on what they see: guardWindow keeps it so for every such window, the
// app platform's (platform-web/src/appWindow.ts) and the documents'
// (web/src/lib/framesBehind.ts) alike.
//
// - A press counts only where it began on the window, once the window had
//   stood a moment: one meant for what stood there before — the second of two
//   quick presses, a key still held down — never answers it.
// - A frame doesn't take the whole screen while a window stands: the page
//   leaves full screen at once, and the window's presses wait anew from then.
// - The focus stays in the window: a frame that takes it has it taken back
//   before the next key, and what goes on taking it is let go (stop).
import { fieldEnter, imeComposing } from "./fieldKeyBoundary";
import { countTakes, focusInOthers } from "./framesOfOthers";

/** How long a window's presses wait once it shows, or shows again. */
const settling = 600;
/** And, where presses meant for what stood there go on, how long from the last of them. */
const pause = 400;
/** The most the page's presses wait for a frame to go as another page takes its place. */
const goingMost = 1_000;
/** And the most once it went, where presses go on without a pause. */
const goneMost = 5_000;
/** How often the focus is looked for: a frame takes it with no word to the page while the page's own window is behind others. */
const lookEvery = 100;

export type WindowGuard = {
  /** The window asks something else now: its presses wait anew. */
  settle: () => void;
  /** Whether they wait now. */
  waits: () => boolean;
  end: () => void;
};

export type Guarded = {
  /** What answers the person while the window stands: the window first, and what it owns. */
  inside: () => readonly Element[];
  /** Whether its presses wait as it comes: it came by no press of the person's on Leafen's own page. */
  waits: boolean;
  /** Where the focus goes back where the window held none yet. */
  first?: () => HTMLElement | null | undefined;
  /** Lets go of a frame that goes on taking the focus. */
  stop: (frame: HTMLIFrameElement) => void;
};

/** Whether this key presses what has the focus: Enter and Space do, but where they are written — and Enter in a one-line field sends its form. */
function presses(event: KeyboardEvent): boolean {
  if (imeComposing(event) || (event.key !== "Enter" && event.key !== " ")) return false;
  const at = event.target;
  if (!(at instanceof HTMLElement)) return true;
  if (at.isContentEditable || at.tagName === "TEXTAREA") return false;
  return fieldEnter(event) || at.tagName !== "INPUT" || /^(button|checkbox|radio|submit|reset|file|color|image)$/u.test((at as HTMLInputElement).type);
}

// Chrome on a phone that is told to leave full screen while it is still going into it stays in it with no page having
// asked to: it is told once it has.
const goingIn = 400;

/** Leaves full screen while `still` says a frame has it. */
export function leaveFullScreen(still: () => boolean): void {
  const leave = () => { if (still()) void document.exitFullscreen().catch(() => undefined); };
  if (window.matchMedia("(pointer: coarse)").matches) window.setTimeout(leave, goingIn);
  else leave();
}

/** Guards a window that stands now, until the returned guard ends. */
export function guardWindow({ inside, waits, first, stop }: Guarded): WindowGuard {
  let ready = 0, timer = 0;
  // Whether the press down now began on the window once it waited no more, and the keys that did.
  let began = !waits;
  const keys = new Set<string>();
  let covered = false;
  let last: HTMLElement | null = null;
  const takes = countTakes(12);
  const holds = (node: Element) => inside().some((part) => part.contains(node));
  const cover = () => {
    const whole = document.fullscreenElement;
    return whole?.tagName === "IFRAME" && !holds(whole);
  };
  const waiting = () => performance.now() < ready || cover();
  // Said of the whole window while it waits: to the eye (data-presses-wait), and to whoever reads or presses it otherwise.
  let marked: Element | undefined;
  const mark = (on: boolean) => {
    marked = on ? inside()[0] : marked;
    marked?.toggleAttribute("data-presses-wait", on);
    if (on) marked?.setAttribute("aria-disabled", "true");
    else marked?.removeAttribute("aria-disabled");
  };
  const wait = (ms: number) => {
    ready = Math.max(ready, performance.now() + ms);
    mark(true);
    window.clearTimeout(timer);
    timer = window.setTimeout(() => mark(false), ready - performance.now());
  };
  const settle = () => {
    began = false;
    keys.clear();
    wait(settling);
  };
  const refuse = (event: Event) => {
    event.preventDefault();
    event.stopImmediatePropagation();
  };
  const press = (event: MouseEvent) => {
    if (!event.isTrusted) return;
    if (event.type === "pointerdown") {
      began = !waiting();
      if (!began) wait(pause);
    }
    // A click with no press before it is a screen reader's, or a key's, judged as the key came.
    if (waiting() || (!began && event.detail > 0)) refuse(event);
  };
  const key = (event: KeyboardEvent) => {
    if (!event.isTrusted || !presses(event)) return;
    if (waiting() || (waits && event.repeat && !keys.has(event.code))) {
      if (waiting() && !event.repeat) wait(pause);
      refuse(event);
    } else if (!event.repeat) keys.add(event.code);
  };
  const lift = (event: KeyboardEvent) => { keys.delete(event.code); };
  const screen = () => {
    const now = cover();
    if (now || covered) settle();
    covered = now;
    if (now) leaveFullScreen(cover);
  };
  const focused = (event: FocusEvent) => {
    if (event.target instanceof HTMLElement && holds(event.target)) last = event.target;
  };
  const keepFocus = () => {
    const frame = document.activeElement;
    if (!focusInOthers(frame) || holds(frame)) return;
    const back = last?.isConnected ? last : first?.();
    if (!back) return;
    if (takes.took(frame)) stop(frame);
    back.focus({ preventScroll: true });
  };
  // The focus has moved once the page's window has heard that it left it.
  const left = () => { window.setTimeout(keepFocus); };
  if (document.activeElement instanceof HTMLElement && holds(document.activeElement)) last = document.activeElement;
  // Heard before anything of the page's own, wherever the window is drawn.
  const pointer = ["pointerdown", "mousedown", "click"] as const;
  for (const type of pointer) window.addEventListener(type, press, true);
  window.addEventListener("keydown", key, true);
  window.addEventListener("keyup", lift, true);
  window.addEventListener("focusin", focused, true);
  window.addEventListener("blur", left);
  document.addEventListener("fullscreenchange", screen);
  const looking = window.setInterval(keepFocus, lookEvery);
  if (waits) settle();
  screen();
  return {
    settle,
    waits: waiting,
    end: () => {
      window.clearTimeout(timer);
      window.clearInterval(looking);
      mark(false);
      for (const type of pointer) window.removeEventListener(type, press, true);
      window.removeEventListener("keydown", key, true);
      window.removeEventListener("keyup", lift, true);
      window.removeEventListener("focusin", focused, true);
      window.removeEventListener("blur", left);
      document.removeEventListener("fullscreenchange", screen);
    },
  };
}

/**
 * The page's own presses wait a moment too where a frame had Leafen open
 * another of its pages: until a while after the frame has gone, as the page
 * that takes its place shows, and while presses go on — one meant for where
 * the frame was lands on nothing there.
 */
export function pressesWaitPast(frame: Element | null | undefined): void {
  if (!frame) return;
  const guard = guardWindow({ inside: () => [], waits: true, stop: () => undefined });
  const asked = performance.now();
  const look = () => {
    if (frame.isConnected && performance.now() - asked < goingMost) {
      guard.settle();
      window.setTimeout(look, 50);
    } else {
      guard.settle();
      const gone = performance.now();
      const last = () => {
        if (guard.waits() && performance.now() - gone < goneMost) window.setTimeout(last, 50);
        else guard.end();
      };
      last();
    }
  };
  look();
}
