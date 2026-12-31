import { useId, useRef } from "react";
import { createPortal } from "react-dom";
import { useTranslation } from "react-i18next";
import type { AppInstall } from "@/appPlatformWire.generated";
import { Backdrop, useOverlayLayer } from "@/lib/overlayLayer";
import { AppPermissionList } from "./AppPermissionList";
import styles from "./AdministratorApps.module.css";

/** What an installed plugin may do, as its review said it when it was installed: to look at again from its row. */
export function AppPermissionsDialog({ install, name, onClose }: { install: AppInstall; name: string; onClose: () => void }) {
  const { t, i18n } = useTranslation(["serverConsole", "common"]);
  const titleId = useId();
  const overlayRef = useRef<HTMLDivElement>(null);
  const dialogRef = useRef<HTMLElement>(null);
  const closeRef = useRef<HTMLButtonElement>(null);
  const { zIndex } = useOverlayLayer(true, {
    kind: "dialog", ref: dialogRef, modalOwned: () => [overlayRef.current], onEscape: onClose, initialFocus: closeRef,
  });
  const order = { high: 0, medium: 1, low: 2 } as const;
  const permissions = [...install.permissions].sort((left, right) => order[left.risk] - order[right.risk]);
  return createPortal(
    <div ref={overlayRef} className={styles.overlay} style={{ zIndex }} data-app-permissions-window={install.appId}>
      <Backdrop className={styles.backdrop} onClick={onClose} />
      <section ref={dialogRef} className={styles.dialog} role="dialog" aria-modal="true" aria-labelledby={titleId}>
        <h2 id={titleId} className={styles.dialogTitle}>{t("apps.permissions.title", { name })}</h2>
        <p className={styles.note}>{t("apps.permissions.note", { version: install.version })}</p>
        {permissions.length ? <AppPermissionList permissions={permissions} t={t} language={i18n.language} />
          : <p className={styles.note}>{t("apps.review.noPermissions")}</p>}
        <div className={styles.dialogActions}>
          <button ref={closeRef} type="button" className={styles.secondary} onClick={onClose}>{t("common:actions.close")}</button>
        </div>
      </section>
    </div>,
    document.body,
  );
}
