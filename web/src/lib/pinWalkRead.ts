import { localFirstProductCache } from "./localFirstProductCache";

/**
 * The person's pins as a walk over them reads them: bringing the kept pages
 * up to date (offlinePagePinFreshen.ts) and readying them again after a
 * page's read (offlinePagePinService.ts). Both walks start with the app a
 * moment apart and read the same list from the device's store, so one
 * walk's read serves the next walk that starts within a few seconds, once;
 * a pin set here meanwhile lets it go, as does a read that failed.
 */
const KEPT_MS = 5_000;
let kept: { userId: string; pins: Promise<Record<string, true>>; at: number } | null = null;

export function pinsForWalk(userId: string): Promise<Record<string, true>> {
  const handed = kept;
  kept = null;
  if (handed?.userId === userId && performance.now() - handed.at <= KEPT_MS) return handed.pins;
  const pins = localFirstProductCache.pins.getPins(userId);
  const entry = { userId, pins, at: performance.now() };
  kept = entry;
  pins.catch(() => { if (kept === entry) kept = null; });
  return pins;
}

/** Lets go of a walk's read, as a pin is set here. */
export function forgetPinsForWalk() {
  kept = null;
}
