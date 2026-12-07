import { useId, useRef } from "react";
import { createPortal } from "react-dom";
import { useTranslation } from "react-i18next";
import { X } from "@/icons/leafen";
import { IconSvg } from "@/icons/leafen/iconPrimitives";
import { Backdrop, useOverlayLayer } from "@/lib/overlayLayer";
import kindStyles from "./ImportKindWindow.module.css";
import styles from "./DatabaseImportQuestion.module.css";

/** A page with a "+" at its foot: the question's mark, as Notion's. */
function PageWithPlus() {
  return (
    <IconSvg glyph="page-with-plus" pixels={32} line={1.1}>
      <path d="M11.2 3.6H6.6a1.6 1.6 0 0 0-1.6 1.6v9.6a1.6 1.6 0 0 0 1.6 1.6h3.2" />
      <path d="M11.2 3.6 15 7.4v2.2M11.2 3.6v2.6a1.2 1.2 0 0 0 1.2 1.2H15" />
      <path d="M14.2 12.2v4.4M12 14.4h4.4" />
    </IconSvg>
  );
}

/**
 * What a database's or a wiki's own "⋯ › 더 보기 › 가져오기" asks first
 * (pageImportDestination), as Notion's (seen 2026-12-01 in Chrome at 1440,
 * its owner and a guest given edit, two tabs at different times each):
 * "새 페이지로 가져오시겠습니까?" — the files come in as a new page from the
 * settings' 가져오기, which opens with no place of its own (`onNewPage`);
 * "여기로 가져오기" brings a CSV's rows into this database, its "CSV와 병합"
 * window (`onHere`); the cross and Escape close it. A guest who may only
 * view the database has no "가져오기" there.
 */
export function DatabaseImportQuestion({ onNewPage, onHere, onClose }: {
  onNewPage(): void;
  onHere(): void;
  onClose(): void;
}) {
  const { t } = useTranslation("importDialog");
  const titleId = useId();
  const dialogRef = useRef<HTMLElement>(null);
  const { zIndex } = useOverlayLayer(true, {
    kind: "dialog", ref: dialogRef, modalOwned: () => [dialogRef.current?.parentElement], onEscape: onClose, initialFocus: dialogRef,
  });
  return createPortal(
    <div className={kindStyles.overlay} style={{ zIndex }} data-database-import-question>
      <Backdrop className={kindStyles.backdrop} onClick={onClose} />
      <section ref={dialogRef} className={styles.dialog} role="dialog" aria-modal="true" aria-labelledby={titleId} tabIndex={-1}>
        <button type="button" className={kindStyles.close} aria-label={t("close")} onClick={onClose}>
          <X size="small" aria-hidden="true" />
        </button>
        <span className={styles.mark}><PageWithPlus /></span>
        <h2 id={titleId} className={styles.title}>{t("newPageQuestion.title")}</h2>
        <p className={styles.body}>{t("newPageQuestion.body")}</p>
        <button type="button" className={styles.yes} data-database-import-new-page onClick={onNewPage}>{t("newPageQuestion.yes")}</button>
        <button type="button" className={styles.here} data-database-import-here onClick={onHere}>{t("newPageQuestion.here")}</button>
      </section>
    </div>,
    document.body,
  );
}
