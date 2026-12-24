// What an app's call needs of the person's hand. An action whose app marks it
// pressApproves runs at a press inside that app's frame without Leafen's
// approval window (appCalls.ts, docs/apps.md "Actions and approvals"), and a
// file is given there too: whether there was one, and not in Leafen around it
// or in another app's frame, is held in one place for every app
// (shared-web/src/appPress.ts). Printing asks less: that the person has used
// the page at all (pageUsed) — which the browser may tell after the call it
// set off, as a frame with no origin may run in a process of its own.

export { pressedInFrame } from "../../../../shared-web/src/appPress";

/** How long the browser's word of a press may come after the call it sent: a
 * few milliseconds as a rule, far more on a busy computer. */
const TOLD_LATE_MOST_MS = 1_000;

/** How often a waiting call looks again. */
const LOOK_MS = 10;

/** The person has used the page — pressed in it or in a frame of it, the
 * press that set this call off too — or the browser can't tell. */
export function pageUsed(): Promise<boolean> {
  if (typeof navigator === "undefined" || !navigator.userActivation) return Promise.resolve(true);
  const used = () => navigator.userActivation?.hasBeenActive === true;
  if (used()) return Promise.resolve(true);
  const asked = performance.now();
  return new Promise((resolve) => {
    const look = () => {
      if (used() || performance.now() - asked >= TOLD_LATE_MOST_MS) resolve(used());
      else setTimeout(look, LOOK_MS);
    };
    setTimeout(look, LOOK_MS);
  });
}
