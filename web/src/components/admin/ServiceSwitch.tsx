import { useId, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { useTranslation } from "react-i18next";
import type { AdministratorService } from "@/administratorWire.generated";
import { SwitchMark } from "@/components/Switch";
import { Backdrop, useOverlayLayer } from "@/lib/overlayLayer";
import dialogStyles from "../WorkspaceCreateDialog.module.css";
import { styles as settingsStyles } from "../account/accountSettingsStyles";
import dataStyles from "./AdministratorDataManagement.module.css";
import pageStyles from "./AdministratorSettingsPage.module.css";

/**
 * A service's status for the whole server — on or off for everyone, as an
 * organization's admin console sets a service's — at the end of its line in
 * the server's services. Turning it asks first, saying what happens: off, the
 * service leaves everyone's screens and answers as if it weren't there,
 * keeping its data for when it is on again. Locked where the server's
 * LEAFEN_SERVICES sets it, and, for one running on another, while that one
 * is off.
 */
export function ServiceSwitch({ service, name, needsName, locked, manual, busy, error, onTurn }: {
  service: AdministratorService;
  name: string;
  /** What the service it needs is called, while that one is off. */
  needsName: string;
  /** The server's environment sets it. */
  locked: boolean;
  /** The server starts again when the person says, not by itself: the desktop app's own. */
  manual: boolean;
  busy: boolean;
  /** Why the last turn was refused, said in the window. */
  error: string;
  onTurn(on: boolean): Promise<boolean>;
}) {
  const { t } = useTranslation("serverConsole");
  // What the next start runs, where a change waits for it, else what runs.
  const on = (service.next ?? service.state) === "running";
  const [asking, setAsking] = useState<boolean | null>(null);
  const blocked = !on && Boolean(needsName);
  const note = locked ? t("services.switch.locked") : blocked ? t("services.switch.needs", { needs: needsName }) : "";
  return (
    <>
      <button type="button" role="switch" aria-checked={on} aria-label={t("services.switch.named", { name })} title={note || undefined}
        disabled={busy || locked || blocked} onClick={() => setAsking(!on)} data-server-service-switch={service.id}>
        <SwitchMark on={on} />
      </button>
      {asking === null ? null : (
        <ServiceSwitchDialog name={name} id={service.id} on={asking} manual={manual} busy={busy} error={error}
          onClose={() => setAsking(null)} onConfirm={() => void onTurn(asking).then((done) => { if (done) setAsking(null); })} />
      )}
    </>
  );
}

function ServiceSwitchDialog({ name, id, on, manual, busy, error, onClose, onConfirm }: {
  name: string;
  id: string;
  on: boolean;
  manual: boolean;
  busy: boolean;
  error: string;
  onClose: () => void;
  onConfirm: () => void;
}) {
  const { t } = useTranslation(["serverConsole", "common"]);
  const titleId = useId();
  const overlayRef = useRef<HTMLDivElement>(null);
  const dialogRef = useRef<HTMLElement>(null);
  const cancelRef = useRef<HTMLButtonElement>(null);
  // Turning a service off for everyone starts on "cancel".
  const { zIndex } = useOverlayLayer(true, { kind: "alertdialog", ref: dialogRef, modalOwned: () => [overlayRef.current], onEscape: onClose,
    initialFocus: cancelRef });
  const dialog = (
    <div ref={overlayRef} className={dialogStyles.overlay} style={{ zIndex }}>
      <Backdrop className={dialogStyles.backdrop} onClick={onClose} disabled={busy} />
      <section ref={dialogRef} className={dialogStyles.dialog} role="alertdialog" aria-modal="true"
        aria-labelledby={titleId} aria-busy={busy || undefined} tabIndex={-1} data-server-service-switch-dialog={id}>
        <header className={dialogStyles.header}>
          <h2 id={titleId}>{t(on ? "services.switch.onTitle" : "services.switch.offTitle", { name })}</h2>
        </header>
        <div className={dialogStyles.body}>
          <p className={dialogStyles.message}>{t(on ? "services.switch.onBody" : "services.switch.offBody", { name })}</p>
          {!on && id === "office" ? <p className={dialogStyles.message}>{t("services.switch.officeFiles")}</p> : null}
          {!on && id === "drive" ? <p className={dialogStyles.message}>{t("services.switch.driveOffice")}</p> : null}
          <p className={dialogStyles.message}>{manual ? t("services.switch.restartManual") : t("restore.restartAutomatic")}</p>
          {error ? <p className={dataStyles.live} data-error="true" role="alert">{error}</p> : null}
          <div className={dialogStyles.actions}>
            <button ref={cancelRef} type="button" className={dialogStyles.cancel} onClick={onClose} disabled={busy}>
              {t("common:actions.cancel")}
            </button>
            <button type="button" className={on ? pageStyles.primaryButton : settingsStyles.dangerButton} onClick={onConfirm} disabled={busy}
              data-server-service-switch-confirm>
              {t(on ? "services.switch.turnOn" : "services.switch.turnOff")}
            </button>
          </div>
        </div>
      </section>
    </div>
  );
  return typeof document === "undefined" ? dialog : createPortal(dialog, document.body);
}
