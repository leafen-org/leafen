// The time an app gives a reading of where its person is, less the time they
// take over the question whether Leafen may know it. Chromium counts a
// reading's timeout from the call, its question's too: an app that gave it
// fifteen seconds heard "timed out" while the person still read the question,
// and their yes came to nothing. So till one was answered in this page the
// time is counted here, while no question stands.
import { inAppWindow } from "./appWindow";
import { isPackagedClient } from "./packagedOrigins";

const lookMs = 200;
/** The longest a browser that goes on saying it would ask is believed to be asking, the page in front of its person. */
const askingMs = 60_000;

let status: PermissionStatus | undefined;
let answered = false;

/** Follows what the browser says of Leafen's asking; called before the first reading. */
export async function followLocationAsk(): Promise<void> {
  if (status || typeof navigator === "undefined") return;
  status = await navigator.permissions?.query({ name: "geolocation" }).catch(() => undefined);
}

/** Says that a reading in this page came back let, with a position or with none found: the next has no question before it. One refused may be asked about anew. */
export function locationAnswered(): void {
  answered = true;
}

/** Whether a question to the person may come before a reading made now, or stand already. */
export const mayAskLocation = (): boolean => !answered && status?.state !== "granted";

/** An app's web view: the window's, a tab's, and the app's own pages. */
const inApp = () => inAppWindow() || isPackagedClient();

/**
 * Whether one stands now. The app's is a window over the page, which is without the keys meanwhile, and its web views say
 * they would ask whatever was answered; a browser says so itself till it is answered.
 */
export const asksLocation = (): boolean => mayAskLocation() && (inApp() ? !document.hasFocus() : status?.state === "prompt");

/** Counts `ms` down while no question stands, and calls `late` at its end; returns what stops it. */
export function countUnasked(ms: number, late: () => void): () => void {
  let left = ms, asking = askingMs, at = performance.now();
  const timer = window.setInterval(() => {
    const now = performance.now(), passed = now - at;
    at = now;
    if (asksLocation() && asking > 0) {
      if (document.hasFocus()) asking -= passed;
      return;
    }
    left -= passed;
    if (left > 0) return;
    window.clearInterval(timer);
    late();
  }, lookMs);
  return () => window.clearInterval(timer);
}
