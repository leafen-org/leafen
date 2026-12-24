// The frames a page of Leafen's draws that hold someone else's page — an
// app's screen, a site embedded in a page, a player —, as what keeps the
// person's presses and keys theirs sees them: over a window of Leafen's
// (pressGuard.ts) and where they write (typingKept.ts). A frame Leafen's own
// code runs in, shut off for what it opens there, says so (data-own-frame):
// the Hangul editor's.

/**
 * Whether the focus is in such a frame, `frame` being what has it on this
 * page: the frame itself, or one in a page of Leafen's own that it frames.
 */
export function focusInOthers(frame: Element | null): frame is HTMLIFrameElement {
  if (frame?.tagName !== "IFRAME" || frame.hasAttribute("data-own-frame")) return false;
  const page = (frame as HTMLIFrameElement).contentDocument;
  return !page || focusInOthers(page.activeElement);
}

/** A frame that takes the focus unasked more often than it may in so long goes on taking it. */
const takesWithin = 10_000;

/** Counts a frame's takings of the focus: `took` answers whether it goes on taking it, having done so more than `most` times; `pressed`, that the last was the person's own press. */
export function countTakes(most: number): { took: (frame: HTMLIFrameElement) => boolean; pressed: (frame: HTMLIFrameElement) => void } {
  const taken = new WeakMap<HTMLIFrameElement, number[]>();
  return {
    took: (frame) => {
      const now = performance.now();
      const lately = [...(taken.get(frame) ?? []).filter((at) => now - at < takesWithin), now];
      const goesOn = lately.length > most;
      taken.set(frame, goesOn ? [] : lately);
      return goesOn;
    },
    pressed: (frame) => void taken.get(frame)?.pop(),
  };
}

/** Told on a frame let go for going on taking the focus: what draws an app's says so in its place. */
const LET_GO = "leafen:frame-let-go";

/** Lets go of a frame that goes on taking the focus: whoever draws it says so in its place, else it goes blank. */
export function letGoOfFrame(frame: HTMLIFrameElement): void {
  if (frame.dispatchEvent(new Event(LET_GO, { bubbles: true, cancelable: true }))) frame.src = "about:blank";
}

/** Hears when the frame it names is let go; returns what ends it. */
export function onFrameLetGo(frame: () => HTMLIFrameElement | null, told: () => void): () => void {
  const heard = (event: Event) => {
    if (event.target !== frame()) return;
    event.preventDefault();
    told();
  };
  document.addEventListener(LET_GO, heard);
  return () => document.removeEventListener(LET_GO, heard);
}
