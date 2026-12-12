import { useCallback, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { useTranslation } from "react-i18next";
import { LockIcon, Pencil, UnlockIcon, type LeafenIconSize } from "@/icons/leafen";
import { placeAround, popoverBackdropStyle, popoverPlacementStyle, popoverRectOf, usePopoverPlacement } from "@/lib/popoverPlacement";
import { NativeActionMenu, NativeActionMenuItem } from "@/lib/nativeActionMenu";
import { useOpenedFromKeyboard } from "@/lib/nativeMenu";
import { personName } from "@/lib/peopleDirectory";
import { styles } from "./topBarStyles";
import { Backdrop } from "@/lib/overlayLayer";

// Above a database page open over the page (its panel's layer is 60).
const MENU_LAYER = 130;

export type TopBarLockProps = {
  /** Where the page bar's chip stands in another bar, its look kept (a peek's bar). */
  place?: string;
  /** Its lock's size: the page bar's 16, a database toolbar's 20. */
  markSize?: LeafenIconSize;
  /** Its lock alone, its word its name: a database toolbar narrowed to its few tools. */
  wordless?: boolean;
  /** Who locked the page, by ID. */
  lockedBy?: string;
  onLockAgain?: () => void;
  onUnlockForEveryone?: () => void;
  onUnlockForMe?: () => void;
  unlockedForMe: boolean;
};

/**
 * A locked page's "Locked" beside its name in the top bar: it opens "Unlock", for the reader alone, and "Unlock for
 * everyone"; unlocked for the reader, it reads "Re-lock" and locks it again
 * for them. A reader who can change neither sees it as the page's state.
 * Its filled lock is 16 in a page's bar and 20 in a database's toolbar, the
 * word 4 after it either way.
 * Pointed at, its tip names who locked it, over "click to unlock" in gray
 * for one who can. On a phone it stands in the bar too, its
 * lock alone, with no band under the bar, beside its name. A database toolbar narrowed to its
 * few tools keeps its lock alone, named by its word: 32 by 24, "다시 잠금"
 * 33 on its blue line. In a narrow window the bar's keeps its
 * lock alone too, named by its word (TopBarLock.module.css).
 */

export function TopBarLock({ place: placing, markSize = "small", wordless = false, ...lock }: TopBarLockProps) {
  const { lockedBy, onLockAgain, onUnlockForEveryone, onUnlockForMe, unlockedForMe } = lock;
  const { t } = useTranslation("topBar");
  // Its first row starts highlighted only when opened from the keyboard.
  const fromKeyboard = useOpenedFromKeyboard();
  const [open, setOpen] = useState(false);
  const triggerRef = useRef<HTMLButtonElement>(null);
  const menuRef = useRef<HTMLDivElement>(null);
  // Right under "Locked", or over it where only that side has room.
  const place = usePopoverPlacement(menuRef, open ? (size, viewport) => placeAround(
    popoverRectOf(triggerRef.current) ?? { top: 0, bottom: 0, left: 0, right: 0 }, size, viewport, { gap: 0 },
  ) : null, [open], undefined, { kind: "menu", onEscape: () => setOpen(false), onOutsidePress: () => setOpen(false) });
  const close = useCallback(() => {
    setOpen(false);
  }, []);

  const chip = placing ? `${styles.lockPill} ${placing}` : styles.lockPill;
  if (unlockedForMe) {
    return (
      <button type="button" className={chip} data-page-lock-again disabled={!onLockAgain} data-lock-worded={wordless ? undefined : ""}
        aria-label={t("lockAgain")} onClick={onLockAgain}>
        <UnlockIcon size={markSize} weight="fill" aria-hidden="true" />
        {wordless ? null : <span>{t("lockAgain")}</span>}
      </button>
    );
  }
  const choose = (action?: () => void) => () => {
    setOpen(false);
    action?.();
  };
  // A name is written into the tip's own markup, so its stars and breaks go.
  const locker = personName(lockedBy ?? "").replace(/[*\n]/gu, " ").trim();
  const unlockable = Boolean(onUnlockForMe || onUnlockForEveryone);
  const tip = locker ? t("lockedTip", { name: locker }) : unlockable ? t("lockedTipUnlock") : undefined;
  return (
    <>
      <button ref={triggerRef} type="button" className={chip} data-page-lock-status data-lock-worded={wordless ? undefined : ""}
        aria-haspopup="menu" aria-expanded={open} disabled={!unlockable} aria-label={t("lockStatus")}
        data-icon-tip={open ? undefined : tip} data-tip-keys={locker && unlockable && !open ? t("lockedTipUnlock") : undefined}
        onClick={() => setOpen((value) => !value)}>
        <LockIcon size={markSize} weight="fill" aria-hidden="true" />
        {wordless ? null : <span>{t("lockStatus")}</span>}
      </button>
      {open && typeof document !== "undefined" ? createPortal((
        <>
          <Backdrop under="menu" className={styles.menuBackdrop} style={popoverBackdropStyle(place) ?? { zIndex: MENU_LAYER - 1 }} onClick={close} />
          {/* Each choice with its mark. */}
          <NativeActionMenu menuRef={menuRef} className={`${styles.crumbMenu} ${styles.lockMenu}`} autoFocus={fromKeyboard ? "first" : true}
            style={{ position: "fixed", zIndex: MENU_LAYER, ...popoverPlacementStyle(place) }}
            aria-label={t("lockStatus")}>
            {onUnlockForMe ? (
              <NativeActionMenuItem type="button" className={styles.menuItem} data-menu-item role="menuitem" data-page-unlock-for-me
                onClick={choose(onUnlockForMe)}>
                <Pencil size="regular" aria-hidden="true" /><span>{t("unlockForMe")}</span>
              </NativeActionMenuItem>
            ) : null}
            {onUnlockForEveryone ? (
              <NativeActionMenuItem type="button" className={styles.menuItem} data-menu-item role="menuitem" data-page-unlock-for-everyone
                onClick={choose(onUnlockForEveryone)}>
                <UnlockIcon size="regular" aria-hidden="true" /><span>{t("unlockForEveryone")}</span>
              </NativeActionMenuItem>
            ) : null}
          </NativeActionMenu>
        </>
      ), document.body) : null}
    </>
  );
}
