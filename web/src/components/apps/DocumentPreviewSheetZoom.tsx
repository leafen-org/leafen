import { type ReactNode, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { useTranslation } from "react-i18next";
import { CheckIcon, ChevronDown, ZoomInIcon, ZoomOutIcon } from "@/icons/leafen";
import { NativeMenuItem, useNativeMenu } from "@/lib/nativeMenu";
import { placeAround, popoverPlacementStyle, popoverRectOf, usePopoverPlacement } from "@/lib/popoverPlacement";
import styles from "./AppFileOpener.module.css";
import menuStyles from "./DocumentPreviewSheetZoom.module.css";

/** The percents an Excel or CSV file's preview offers to draw it at. */
const SHEET_ZOOMS = [50, 75, 90, 100, 125, 150, 200];
/** Zoom in goes on past the offered ones, up to the most. */
const SHEET_ZOOMS_IN = [...SHEET_ZOOMS, 250, 300, 400];

/** The percent zoom in goes to: the next one up. */
export function sheetZoomIn(percent: number) {
  return SHEET_ZOOMS_IN.find((value) => value > percent) ?? percent;
}

/** The percent zoom out goes to: the offered one under it, so one past them comes back to 200%. */
export function sheetZoomOut(percent: number) {
  return [...SHEET_ZOOMS].reverse().find((value) => value < percent) ?? percent;
}

/**
 * An Excel or CSV file's zoom in its preview's head, before "다운로드하기":
 * zoom out, the percent it is drawn at with the offered percents under it,
 * and zoom in, which goes on past them to 400%. Its sheet has no zoom under
 * it, and an embed of it none at all.
 */
export function DocumentPreviewSheetZoom({ percent, onZoom }: { percent: number; onZoom: (percent: number) => void }) {
  const { t } = useTranslation("blockItem");
  const [open, setOpen] = useState(false);
  const trigger = useRef<HTMLButtonElement>(null);
  const menuRef = useRef<HTMLDivElement>(null);
  // Centred under the percent.
  const place = usePopoverPlacement(menuRef, open ? (size, viewport) => placeAround(
    popoverRectOf(trigger.current) ?? { top: 0, bottom: 0, left: 0, right: 0 }, size, viewport, { gap: 4, align: "center" },
  ) : null, [open], undefined, { kind: "menu", onEscape: () => setOpen(false), onOutsidePress: () => setOpen(false),
    inside: () => [trigger.current] });
  const label = t("file.previewZoom");
  const collection = useNativeMenu({ items: SHEET_ZOOMS, open, menuRef, label, keyOf: (value) => String(value),
    // Opened with the pointer, no row is lit until it moves in; the percent it is at has its ✓.
    textOf: (value) => `${value}%`, quietOnPointer: true,
    onAction: (value) => { setOpen(false); if (value !== percent) onZoom(value); } });
  const step = (to: number, name: string, icon: ReactNode, which: string) => (
    <button type="button" className={styles.zoomTool} aria-label={name} data-icon-tip={name} data-tip-side="bottom"
      disabled={to === percent} data-document-preview-sheet-zoom={which} onClick={() => onZoom(to)}>{icon}</button>
  );
  return <span className={styles.zoomTools}>
    {step(sheetZoomOut(percent), t("file.previewZoomOut"), <ZoomOutIcon size="regular" aria-hidden="true" />, "out")}
    <button ref={trigger} type="button" className={menuStyles.percent} aria-label={label} aria-haspopup="menu" aria-expanded={open}
      data-document-preview-sheet-zoom="percent" onClick={() => setOpen((was) => !was)}>
      {`${percent}%`}<ChevronDown size="tiny" aria-hidden="true" />
    </button>
    {step(sheetZoomIn(percent), t("file.previewZoomIn"), <ZoomInIcon size="regular" aria-hidden="true" />, "in")}
    {open && createPortal(
      <div {...collection.menuProps} ref={menuRef} className={menuStyles.menu} data-document-preview-sheet-zoom-menu
        style={popoverPlacementStyle(place)}>
        {SHEET_ZOOMS.map((value) => (
          <NativeMenuItem key={value} itemKey={String(value)} state={collection.state} role="menuitemradio"
            className={menuStyles.item} aria-checked={value === percent}>{({ labelProps }) => <>
            <span {...labelProps}>{`${value}%`}</span>
            {value === percent && <CheckIcon size="small" aria-hidden="true" />}
          </>}</NativeMenuItem>
        ))}
      </div>,
      document.body,
    )}
  </span>;
}
