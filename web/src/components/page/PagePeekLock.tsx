import { useTranslation } from "react-i18next";
import type { PageLockForMe } from "@/components/RowMenu";
import { useProductToast } from "@/lib/productToast";
import type { Page } from "@/types";
import { TopBarLock } from "./TopBarLock";
import { heldRefusalReason } from "@/lib/productErrorHeldMeaning";
import { useOpenedAloneDatabaseLock } from "@/components/database/openedAloneDatabaseLock";

/**
 * A locked page's "잠금" in its peek's bar, after "⤢", as Notion's side and
 * center peeks have it (seen 2026-11-30 in Chrome): the page's own top bar's
 * — "잠금 해제" for the reader alone, "모든 사용자에 대해 잠금 해제", and
 * "다시 잠금" once unlocked, the page bar's chip — on this tab's unlock of the
 * page, which the peek and the page opened whole share (usePageLockState).
 */
export function PagePeekLock({ page, lock, canEdit, place, onUnlockForEveryone }: {
  page: Page;
  lock: PageLockForMe;
  /** Whether the reader may change the page, and so unlock it. */
  canEdit: boolean;
  /** Where the page bar's chip stands in the peek's bar. */
  place?: string;
  /** Unlocks the page for everyone; false or a throw when it couldn't. */
  onUnlockForEveryone?: () => Promise<unknown>;
}) {
  const { t } = useTranslation("rowMenu");
  const { notify } = useProductToast();
  const changeForMe = async (unlocked: boolean) => {
    try {
      await lock.change(unlocked);
    } catch (error) {
      notify(heldRefusalReason(error) || t("rowMenu:toast.couldntChangeLockForMe"), "error");
    }
  };
  const unlockForEveryone = async () => {
    try {
      if (await onUnlockForEveryone?.() === false) throw new Error("Page lock mutation failed.");
    } catch {
      notify(t("rowMenu:toast.couldntChangePageLock"), "error");
    }
  };
  return (
    <TopBarLock place={place} pageId={page.id} unlockedForMe={lock.unlockedForMe} lockedBy={page.lockedBy}
      onUnlockForMe={canEdit ? () => void changeForMe(true) : undefined}
      onLockAgain={() => void changeForMe(false)}
      onUnlockForEveryone={canEdit && onUnlockForEveryone ? () => void unlockForEveryone() : undefined} />
  );
}

/**
 * A locked inline database's "잠금" in the bar of the peek showing it alone,
 * after "⤡", in place of its toolbar's, as Notion's side and center peeks have
 * it (openedAloneDatabaseLock.ts): its toolbar's chip, menu and "다시 잠금",
 * the page bar's look. The database drawn in the peek says its lock. Unlocked
 * here, its name takes the caret at its end (`onUnlocked`), as Notion's (seen
 * 2026-12-08 in Chrome: "잠금 해제" in the peek's bar, a letter typed after
 * it landing at the name's end; unlocked on its page or opened alone, the
 * letter went nowhere).
 */
export function PeekedDatabaseLock({ blockId, place, onUnlocked }: { blockId: string; place?: string; onUnlocked?: () => void }) {
  const shown = useOpenedAloneDatabaseLock();
  if (shown?.blockId !== blockId || !shown.lock.locked) return null;
  const { lock } = shown;
  const unlocking = (unlock?: () => void) => unlock && (() => { unlock(); onUnlocked?.(); });
  return (
    <TopBarLock place={place} unlockedForMe={lock.unlockedForMe} onLockAgain={lock.relock}
      onUnlockForMe={unlocking(lock.unlockForMe)} onUnlockForEveryone={unlocking(lock.unlockForEveryone)} />
  );
}
