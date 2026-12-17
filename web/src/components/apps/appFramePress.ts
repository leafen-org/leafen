// Whether the person has just pressed something inside one app's frame — the
// one a call came from — and not in Leafen around it or in another app's
// frame. An action whose app marks it pressApproves runs at such a press
// without Leafen's approval window (appCalls.ts, docs/apps.md "Actions and
// approvals"). Leafen can't see into a frame, so it reads only what the
// browser tells its own page: that a press happened within the last few
// seconds (navigator.userActivation — a press inside a frame activates the
// page around it too), that focus is in that frame (a press in Leafen or in
// another frame takes focus there), and that Leafen's own page saw no press
// of its own lately (one that kept focus in the frame). What the frame says
// of itself counts for nothing. A browser that can't tell asks as before.
// Printing asks less: that the person has used the page at all (pageUsed).
//
// A press in a frame reaches Leafen's page in parts that needn't come in
// order: a frame with no origin may run in a process of its own (Chrome's
// does), so the press's activation, focus moving into the frame and the call
// its click sent each come their own way, and the call may come first — a
// tap sends them all at its end. So a call that comes before what its press
// brings is judged once that is in, or as made with no press after
// FOCUS_LATE_MOST_MS.

/** Longer than a browser keeps a press's activation (Chrome: five seconds),
 * and no longer: opening the app from Leafen's sidebar is a press here. */
const OWN_PRESS_GAP_MS = 6_000;

/** How long a press's activation and focus may come after the call it sent:
 * a few milliseconds as a rule, far more on a busy computer. A call made with
 * no press in its frame is refused after this long. */
const FOCUS_LATE_MOST_MS = 1_000;

/** How often a waiting call looks again: focus moving from one frame to
 * another tells Leafen's page nothing, so it is looked for. */
const FOCUS_LOOK_MS = 10;

let ownPressAt = Number.NEGATIVE_INFINITY;

if (typeof window !== "undefined") {
  const own = (event: Event) => {
    if (event.isTrusted) ownPressAt = performance.now();
  };
  // Seen first, before anything in Leafen's page can stop it.
  window.addEventListener("pointerdown", own, true);
  window.addEventListener("keydown", own, true);
}

/** The person's press inside this frame set off what it asks now. */
export function pressedInFrame(frame: HTMLIFrameElement | null | undefined): Promise<boolean> {
  if (!frame || typeof navigator === "undefined" || !navigator.userActivation) return Promise.resolve(false);
  const page = frame.ownerDocument;
  return comesSoon(
    () => navigator.userActivation?.isActive === true && page.activeElement === frame,
    () => performance.now() - ownPressAt <= OWN_PRESS_GAP_MS,
  );
}

/** The person has used the page — pressed in it or in a frame of it, the
 * press that set this call off too — or the browser can't tell. */
export function pageUsed(): Promise<boolean> {
  if (typeof navigator === "undefined" || !navigator.userActivation) return Promise.resolve(true);
  return comesSoon(() => navigator.userActivation?.hasBeenActive === true, () => false);
}

// Whether what a press brings holds, now or within FOCUS_LATE_MOST_MS, unless
// something says first that it won't.
function comesSoon(holds: () => boolean, never: () => boolean): Promise<boolean> {
  if (never()) return Promise.resolve(false);
  if (holds()) return Promise.resolve(true);
  const asked = performance.now();
  return new Promise((resolve) => {
    const look = () => {
      if (never()) resolve(false);
      else if (holds()) resolve(true);
      else if (performance.now() - asked >= FOCUS_LATE_MOST_MS) resolve(false);
      else setTimeout(look, FOCUS_LOOK_MS);
    };
    setTimeout(look, FOCUS_LOOK_MS);
  });
}
