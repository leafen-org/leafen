import { useRef, type RefObject } from "react";
import { createPortal } from "react-dom";
import { useTranslation } from "react-i18next";
import { ArrowLeft, LightningIcon, RoundCloseIcon } from "@/icons/leafen";
import { placeAround, popoverPlacementStyle, popoverRectOf, usePopoverPlacement } from "@/lib/popoverPlacement";
import { readsRightToLeft } from "@/lib/readingDirection";
import { toolbarMenuColumn } from "./databaseToolbarModel";
import { toolbarButtonsEnd } from "./useDatabaseToolbarController";
import styles from "./DatabaseAutomationReaderPopover.module.css";

// The toolbar's "⚡" it opened from: its own database's, else the one whose menu is open. From the view
// settings it stands where the "⚡" would have opened it.
function openedFrom(toolbar?: RefObject<HTMLElement | null>) {
  return toolbar?.current?.querySelector<HTMLElement>('[data-database-toolbar-menu="automations"]')
    ?? document.querySelector<HTMLElement>('[data-database-toolbar-menu="automations"][aria-expanded="true"]');
}

/**
 * What a desktop reader's "⚡" opens on a database with no automations: a
 * 290×352 window 3px under the button, lined up across as the view settings
 * are (6px past the toolbar's end, no nearer than 12px to the window's
 * edge), holding a "×" and, in its middle, "⚡", "자동화" and why they can't
 * make one — not the list's panel with its head and search. Reached from the
 * view settings' "자동화", the same window holds a "←" back to them too. With
 * automations, a reader reads them in the list (DatabaseAutomationPanel).
 */
export function DatabaseAutomationReaderPopover({ onClose, onBack, toolbar }: {
  onClose(): void;
  /** Back to the view settings, where they led here. */
  onBack?(): void;
  /** Its database's toolbar, whose "⚡" it stands under. */
  toolbar?: RefObject<HTMLElement | null>;
}) {
  const { t } = useTranslation("databaseView");
  const panel = useRef<HTMLDivElement>(null);
  const placement = usePopoverPlacement(panel, (size, viewport) => {
    const button = openedFrom(toolbar);
    const rect = popoverRectOf(button) ?? { left: 0, right: 0, top: 0, bottom: 0 };
    const column = toolbarMenuColumn(rect, "view", viewport.width, button ? toolbarButtonsEnd(button) : undefined, undefined,
      button ? readsRightToLeft(button) : false);
    return placeAround({ ...rect, left: column.left, right: column.left }, size, viewport, { gap: column.gap, margin: column.margin });
  }, [], undefined, { kind: "picker", restoreFocus: false, onEscape: onClose, onOutsidePress: onClose, inside: () => [openedFrom(toolbar)] });
  return createPortal(
    <div ref={panel} className={styles.popover} role="dialog" aria-label={t("automationReaderTitle")} data-automation-reader-popover
      style={popoverPlacementStyle(placement)}>
      {onBack ? <button type="button" className={styles.back} aria-label={t("backToViewSettings")} onClick={onBack}>
        <ArrowLeft size="small" aria-hidden="true" />
      </button> : null}
      <button type="button" className={styles.close} aria-label={t("closeAutomations")} onClick={onClose}>
        <RoundCloseIcon size="tiny" aria-hidden="true" />
      </button>
      <div className={styles.note}>
        <LightningIcon size="large" aria-hidden="true" />
        <strong>{t("automationReaderTitle")}</strong>
        <p>{t("automationReaderDetail")}</p>
      </div>
    </div>,
    document.body,
  );
}
