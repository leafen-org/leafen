/**
 * A page's lock this tab changed, for everyone or for the person alone. The
 * server closes the page's room so its editors reconnect under the new lock
 * (page_lock_policy.go), as it closes the sockets of a page this tab moved to
 * or out of the trash, which turned it read-only or editable
 * (ygo_access_recheck.go); this tab already shows the change, so its own
 * editor's reconnect is no return from being away. It doesn't ask what
 * changed in the workspace, read the room's storage state or the page's
 * comments again, and catches up on the page with one read of what changed
 * since it showed it rather than the whole page (2026-11-13: one lock pressed
 * sent 12 to 19 requests). Locking for everyone leaves
 * every personal unlock as it was, this tab's own known here. But a change of
 * the lock made elsewhere in that same moment — "다시 잠금" from another
 * session ending this tab's unlock — closed the same room, unseen beside this
 * tab's own, and the room's return reads the person's lock once
 * (onOwnLockFlipBack, usePageLockState.ts): a tab whose own unlock press met
 * one ended elsewhere stayed unlocked (2026-12-01, four runs of five).
 */

// Long enough for the change to reach the server and the room to open again.
const FLIP_WAIT_MS = 15_000;

const flips = new Map<string, number>();

/** Notes that this tab changed the page's lock. */
export function noteOwnLockFlip(pageId: string) {
  flips.set(pageId, Date.now() + FLIP_WAIT_MS);
}

/** Whether this tab changed the page's lock a moment ago. */
export function ownLockFlip(pageId: string): boolean {
  const until = flips.get(pageId);
  if (until === undefined) return false;
  if (until >= Date.now()) return true;
  flips.delete(pageId);
  return false;
}

const backListeners = new Map<string, Set<() => void>>();

/** Whether this tab changed the page's lock a moment ago; the room that opened again under it ends the note, and says so. */
export function takeOwnLockFlip(pageId: string): boolean {
  const own = ownLockFlip(pageId);
  flips.delete(pageId);
  if (own) for (const listener of [...(backListeners.get(pageId) ?? [])]) listener();
  return own;
}

/** Follows the page's room back from this tab's own lock change (takeOwnLockFlip). */
export function onOwnLockFlipBack(pageId: string, listener: () => void): () => void {
  const listeners = backListeners.get(pageId) ?? new Set<() => void>();
  backListeners.set(pageId, listeners.add(listener));
  return () => {
    listeners.delete(listener);
    if (!listeners.size && backListeners.get(pageId) === listeners) backListeners.delete(pageId);
  };
}
