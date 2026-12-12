import type { Dispatch, SetStateAction } from "react";
import type { DatabaseRowPageLockForMeInput, DatabaseRowPageSnapshot } from "@/databaseRowPageWire.generated";
import { heldInAnotherTab, noteUnlockedInThisTab, unlockToEnd } from "./pageUnlockSession";

/**
 * Unlocking a locked page for oneself ("잠금 해제") or locking it again for
 * oneself ("다시 잠금") shows at the press. The server is told
 * after, and one it refuses goes back to what showed before the press, the
 * caller saying so (a press answers on the next
 * frame, the server is reconciled last). Of presses made on one page before
 * the server answered, the last one decides what shows, and a lock again a
 * later press overtook isn't sent. Locking again leaves an unlock another tab
 * holds standing, and names the unlock it ends by when it was made — this
 * tab's own, or one a closed tab left — so one made meanwhile elsewhere, in
 * another session or by an agent, stands (pageUnlockSession.ts; asking the
 * other tabs takes a moment, and such an unlock arriving then was ended).
 * Every place that offers it goes through here: a page's (usePageLockState.ts)
 * and a database page's (databaseRowPageService.ts, StandaloneRowPage.tsx,
 * DatabaseTemplateEditor.tsx), from the top bar, a phone's lock band and the
 * phone's "페이지 사용자 지정" sheet alike.
 */

// Each page's last press, numbered across pages so a number is never reused.
const presses = new Map<string, number>();
let pressed = 0;

/** What a lock again names: the unlock it ends, by when it was made (nothing for an unlock). */
export type LockForMeEnding = { unlockedAt?: number };

export type LockForMeChange<T> = {
  /** Shows the page unlocked for the person, or locked again for them. */
  show(unlocked: boolean): void;
  /** Tells the server, a lock again naming the unlock it ends. */
  write(ending: LockForMeEnding): Promise<T>;
  /** What the server answered, while this is still the page's last press. */
  settle?(answer: T): void;
};

// Those waiting for each page's presses to land (lockForMeSettled).
const settledWaiters = new Map<string, Array<() => void>>();

/** Whether a press of the page's lock for me is on its way to the server: a read meanwhile doesn't say what it leaves. */
export function lockForMePending(pageId: string) {
  return presses.has(pageId);
}

/** Resolves once no press of the page's lock for me is on its way (lockForMePending). */
export function lockForMeSettled(pageId: string): Promise<void> {
  if (!presses.has(pageId)) return Promise.resolve();
  return new Promise((resolve) => settledWaiters.set(pageId, [...(settledWaiters.get(pageId) ?? []), resolve]));
}

// When an answer says the person's unlock was made.
function unlockTime(answer: unknown) {
  const at = (answer as { unlockedAt?: unknown } | null)?.unlockedAt;
  return typeof at === "number" && at > 0 ? at : 0;
}

/** Changes the person's own unlock of `pageId`, shown first; true once the server has it and no later press came. */
export async function lockForMeShownFirst<T>(pageId: string, unlocked: boolean, change: LockForMeChange<T>) {
  const press = ++pressed;
  presses.set(pageId, press);
  const last = () => presses.get(pageId) === press;
  const ending: ReturnType<typeof unlockToEnd> = unlocked ? { own: false } : unlockToEnd(pageId);
  // The tab's own unlock lasts as long as the tab (pageUnlockSession.ts).
  const show = (value: boolean, at = 0) => {
    noteUnlockedInThisTab(pageId, value, at);
    change.show(value);
  };
  show(unlocked);
  try {
    if (!unlocked && (await heldInAnotherTab(pageId) || !last())) return last();
    const answer = await change.write(ending.unlockedAt ? { unlockedAt: ending.unlockedAt } : {});
    if (last()) {
      if (unlocked && unlockTime(answer)) noteUnlockedInThisTab(pageId, true, unlockTime(answer));
      change.settle?.(answer);
    }
    return last();
  } catch (error) {
    // What showed before: unlocked again for its own, locked for one a closed tab left.
    if (last()) show(!unlocked && ending.own, ending.unlockedAt);
    throw error;
  } finally {
    if (last()) {
      presses.delete(pageId);
      const waiting = settledWaiters.get(pageId) ?? [];
      settledWaiters.delete(pageId);
      for (const resolve of waiting) resolve();
    }
  }
}

/** A database page's snapshot showing it unlocked for the person, or locked again for them. */
export function withUnlockedForMe<S extends { row: { locked: boolean; unlockedForMe: boolean } }>(snapshot: S, unlocked: boolean): S {
  const unlockedForMe = snapshot.row.locked && unlocked;
  return snapshot.row.unlockedForMe === unlockedForMe ? snapshot : { ...snapshot, row: { ...snapshot.row, unlockedForMe } };
}

/** The same for a database page drawn from its snapshot held as a component's state; `write` sends what it is given. */
export function lockForMeShownFirstIn(
  setSnapshot: Dispatch<SetStateAction<DatabaseRowPageSnapshot | null>>, rowId: string, unlocked: boolean,
  write: (input: DatabaseRowPageLockForMeInput) => Promise<unknown>,
) {
  return lockForMeShownFirst(rowId, unlocked, {
    show: (value) => setSnapshot((current) => (current?.row.id === rowId ? withUnlockedForMe(current, value) : current)),
    write: (ending) => write({ unlocked, ...ending }),
  });
}
