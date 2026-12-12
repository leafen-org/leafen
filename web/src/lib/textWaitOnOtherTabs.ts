/**
 * How long a page's text written here waits on what another tab here keeps:
 * the store its outbox is read from (deviceStoreLock.ts,
 * pageTextBehindKeptChanges.ts), or the page's text itself, open there or
 * sent from there (pageTextOpenLock.ts). One rule for both: a tab keeping
 * either may never let go — stopped in the debugger, its renderer stuck,
 * busy at length — and the text can't wait on it, so once what it waits on
 * stayed kept KEPT_WAIT_MS on end it goes on without. A wait asks again
 * every few seconds, each ask itself waiting a while for the store; asks
 * that found it kept count as one stretch while they come within
 * KEPT_GAP_MS of one another, and a longer gap may have found it free
 * meanwhile, so the stretch starts again.
 */
const KEPT_WAIT_MS = 10_000;
const KEPT_GAP_MS = 10_000;

export interface KeptStretch {
  /** Notes an ask that found it kept; whether it stayed so KEPT_WAIT_MS on end. */
  kept(): boolean;
  /** Notes an ask that found it free: the stretch ends. */
  free(): void;
}

export function keptStretch(): KeptStretch {
  // Since when it was found kept, and when last.
  let stretch: { since: number; last: number } | null = null;
  return {
    kept() {
      const now = Date.now();
      stretch = stretch && now - stretch.last <= KEPT_GAP_MS ? { since: stretch.since, last: now } : { since: now, last: now };
      return now - stretch.since >= KEPT_WAIT_MS;
    },
    free() {
      stretch = null;
    },
  };
}
