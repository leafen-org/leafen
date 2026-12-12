import { useCallback, useEffect, useState } from "react";
import { api } from "@/api";
import { onRoomReturn } from "@/lib/commentRefreshEvents";
import { lockForMePending, lockForMeSettled, lockForMeShownFirst } from "@/lib/lockForMeShownFirst";
import { heldInAnotherTab, noteUnlockedInThisTab, ownUnlockTime, unlockedInThisTab, unlockLeftBehind } from "@/lib/pageUnlockSession";
import { noteOwnLockFlip, onOwnLockFlipBack, ownLockFlip } from "@/lib/ownLockFlips";
import { useShowPageLockedForMe } from "@/lib/pageLockedForMe";
import { setDatabaseRowPageLockForMe } from "@/databaseRowPageApi";
import type { Page, Session } from "@/types";

/**
 * Whether a read of the page's lock, or the answer to a press, shows this
 * tab's own unlock: the server has it, or the page is unlocked for everyone
 * meanwhile, which keeps it for the lock coming back (page_unlock_for_me.go),
 * the list still showing the page locked a moment.
 */
function ownUnlockShows(pageId: string, state: { locked: boolean; unlockedForMe: boolean }) {
  return (!state.locked || state.unlockedForMe) && unlockedInThisTab(pageId);
}

/**
 * The selected page's lock as it applies to this person: a locked page takes
 * no edits in the app unless they unlocked it for themselves. The personal
 * unlock is read when the page is locked and lasts as long as the tab that made
 * it (pageUnlockSession.ts), through the page being unlocked and locked
 * again for everyone — by another person, in another tab or in this one;
 * the tab shows its own at once as the
 * lock comes back, the server keeping it too (page_lock_policy.go). Changing
 * it shows at the press (lockForMeShownFirst.ts). An unlock this tab didn't
 * make shows only in the tab that made it: one a closed tab left ends, one
 * made elsewhere since the tab showed the page stands (unlockLeftBehind).
 *
 * A change of the lock made elsewhere — by another person, in another tab or
 * by an agent, for everyone or for the person alone — closes the page's room
 * (page_lock_policy.go), and the lock is read again as the room comes back
 * (onRoomReturn), and as it comes back from this tab's own change, which hid
 * one made in the same moment (onOwnLockFlipBack): the open page, and an app
 * window opened from it (useAppFileEditAccess), stop taking edits then, not
 * at a refused save. The page list alone missed the person's own unlock ended
 * by "다시 잠금" from the API, the page staying locked.
 */
export function usePageLockState(session: Session | null, page: Pick<Page, "id" | "isLocked"> | null) {
  const pageId = page?.id ?? "";
  const locked = Boolean(page?.isLocked);
  const [unlockedForMe, setUnlockedForMe] = useState(() => locked && unlockedInThisTab(pageId));
  // How many times the page's room came back since it opened: each reads the lock again.
  const [returned, setReturned] = useState({ pageId: "", count: 0 });
  const returns = returned.pageId === pageId ? returned.count : 0;
  const readAgain = useCallback(() => setReturned((now) => ({ pageId, count: now.pageId === pageId ? now.count + 1 : 1 })), [pageId]);
  useEffect(() => {
    if (!pageId) return undefined;
    const stopReturns = onRoomReturn(pageId, readAgain), stopOwnReturns = onOwnLockFlipBack(pageId, readAgain);
    return () => { stopReturns(); stopOwnReturns(); };
  }, [pageId, readAgain]);

  // The lock as it comes, or another page, shows this tab's own unlock of it
  // until the read: a renewed sign-in reads the unlock again and shows the one
  // known meanwhile, as the page shown locked would let go text its room still
  // takes (lib/refusedTextLetGo.ts).
  useEffect(() => setUnlockedForMe(locked && unlockedInThisTab(pageId)), [locked, pageId]);
  useEffect(() => {
    if (!session || !pageId || !locked) return;
    // Locked from this tab for everyone, which left every personal unlock as
    // it was: this tab's own shows; its room's return reads it (lib/ownLockFlips.ts).
    if (ownLockFlip(pageId)) return;
    const controller = new AbortController();
    api.pageLock(session, pageId, { signal: controller.signal })
      .then(async (state) => {
        // Changed here meanwhile: what was pressed shows, not what was read before it.
        if (controller.signal.aborted || ownLockFlip(pageId)) return;
        // Read as a press here was on its way: read again once it lands.
        if (lockForMePending(pageId)) {
          void lockForMeSettled(pageId).then(() => { if (!controller.signal.aborted) readAgain(); });
          return;
        }
        // This tab's unlock ended elsewhere — "다시 잠금" from the API — and
        // is no longer held here either; the page unlocked for everyone
        // meanwhile leaves it held, for the lock coming back.
        if (unlockedInThisTab(pageId) && state.locked && !state.unlockedForMe) noteUnlockedInThisTab(pageId, false);
        // Its own, landed as the page was unlocked for everyone, says when it was made once the lock is back: a lock again names it.
        if (unlockedInThisTab(pageId) && state.locked && state.unlockedForMe && state.unlockedAt && !ownUnlockTime(pageId)) {
          noteUnlockedInThisTab(pageId, true, state.unlockedAt);
        }
        setUnlockedForMe(ownUnlockShows(pageId, state));
        // One a tab since closed or reloaded left is locked again for the
        // person too, unless another tab still holds it open — that one alone,
        // by when it was made, so one made meanwhile stands.
        if (!unlockLeftBehind(pageId, state) || await heldInAnotherTab(pageId) || controller.signal.aborted) return;
        noteUnlockedInThisTab(pageId, false);
        const ending = state.unlockedAt ? { unlockedAt: state.unlockedAt } : {};
        // A database item's page — a library window's on one of its files (useAwayPageLockedForMe) — by the item's own route.
        await (state.databaseRow ? setDatabaseRowPageLockForMe(session, pageId, { unlocked: false, ...ending })
          : api.setPageLockForMe(session, pageId, false, ending));
      })
      .catch(() => {});
    return () => controller.abort();
  }, [locked, pageId, readAgain, returns, session]);

  const changeForMe = useCallback(async (unlocked: boolean) => {
    if (!session || !pageId) return;
    noteOwnLockFlip(pageId);
    await lockForMeShownFirst(pageId, unlocked, {
      show: setUnlockedForMe,
      write: (ending) => api.setPageLockForMe(session, pageId, unlocked, ending),
      // An unlock made elsewhere meanwhile, which a lock again here left standing, stays out of this tab.
      settle: (state) => setUnlockedForMe(ownUnlockShows(pageId, state)),
    });
  }, [pageId, session]);

  // Its databases' rows' own pages read it (pageLockedForMe.ts).
  useShowPageLockedForMe(pageId, locked && !unlockedForMe);
  return { lockedForMe: locked && !unlockedForMe, unlockedForMe, changeForMe };
}
