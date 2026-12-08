import { useId, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { useTranslation } from "react-i18next";
import { UnlockIcon } from "@/icons/leafen";
import { Backdrop, useOverlayLayer } from "@/lib/overlayLayer";
import type { ShareLinkedClosedPage, ShareLinkedPrincipal } from "@/lib/shareLinkedClosed";
import { untitledPageDisplayTitle } from "@/lib/pageTitle";
import { pageHref } from "@/lib/navigation";
import { PageIconGlyph } from "./PageIcon";
import styles from "./ShareLinkedClosedDialog.module.css";

/**
 * What the share window says once it has shared a page with people who
 * can't open some of the pages it links to, as Notion's does after its
 * share (seen 2026-12-03 in Chrome at 1440, dpr 1, two tabs at two times):
 * a 406 card, an open lock over its heading and why, then the pages the
 * sharer may open to them in a ringed box on the page's ground, the blue
 * answer that lets them read each over the outlined one that leaves them as
 * they are. The share itself is done either way; once they may read, a
 * toast says so (allowLinked). Its words are Leafen's own. Each page's
 * whole row is a link that opens it in a new tab, the window staying, as
 * Notion's (seen 2026-12-06 twice, pressing its words and the row's empty
 * end): a database listed alone opens alone.
 */
export function ShareLinkedClosedDialog({ names, pages, busy, onAllow, onClose }: {
  /** Who was just invited, as the window names them. */
  names: string;
  pages: readonly ShareLinkedClosedPage[];
  busy: boolean;
  onAllow(): void;
  onClose(): void;
}) {
  const { t } = useTranslation(["topBar"]);
  const ref = useRef<HTMLDivElement>(null), allowRef = useRef<HTMLButtonElement>(null);
  const titleId = useId(), bodyId = useId();
  const { zIndex, onKeyDown } = useOverlayLayer(true, {
    kind: "alertdialog", ref, onEscape: () => { if (!busy) onClose(); }, initialFocus: allowRef,
  });
  if (typeof document === "undefined") return null;
  return createPortal(
    <div className={styles.overlay} style={{ zIndex }} data-react-aria-top-layer="">
      <Backdrop className={styles.backdrop} onClick={() => { if (!busy) onClose(); }} />
      <div ref={ref} className={styles.dialog} role="alertdialog" aria-modal="true" aria-labelledby={titleId} aria-describedby={bodyId}
        onKeyDown={onKeyDown} data-share-linked-closed>
        <span className={styles.icon} aria-hidden="true"><UnlockIcon size="large" /></span>
        <p className={styles.title} id={titleId}>{t("topBar:linkedClosed.title")}</p>
        <p className={styles.body} id={bodyId}>{t("topBar:linkedClosed.body", { names })}</p>
        <p className={styles.listHead}>{t("topBar:linkedClosed.listHead")}</p>
        <ul className={styles.list}>
          {pages.map((page) => (
            <li key={page.id}><a className={styles.page} href={pageHref(page.id)} target="_blank" rel="noopener noreferrer"
              data-share-linked-closed-page={page.id}>
              <span className={styles.pageIcon}>
                <PageIconGlyph page={{ id: page.id, icon: page.icon, iconType: page.iconType as never, kind: page.kind }} size={20} emojiBox={24} />
              </span>
              <span className={styles.pageTitle}>{page.title || untitledPageDisplayTitle({ kind: page.kind })}</span>
            </a></li>
          ))}
        </ul>
        <button ref={allowRef} type="button" className={styles.allow} disabled={busy} onClick={onAllow} data-share-linked-closed-allow>
          {t("topBar:linkedClosed.allow")}
        </button>
        <button type="button" className={styles.ok} disabled={busy} onClick={onClose} data-share-linked-closed-ok>{t("topBar:linkedClosed.ok")}</button>
      </div>
    </div>,
    document.body,
  );
}

/** The dialog's state in the share window: shown once a share's linked pages come back closed to someone. */
export function useShareLinkedClosedState() {
  return useState<{ names: string; pages: ShareLinkedClosedPage[]; principals: ShareLinkedPrincipal[]; busy: boolean } | null>(null);
}
