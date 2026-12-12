import { useId, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { useTranslation } from "react-i18next";
import type { TFunction } from "i18next";
import { AppSelect } from "@/components/AppSelect";
import { Switch } from "@/components/Switch";
import { X } from "@/icons/leafen";
import { useHeldKeyDays } from "@/lib/heldKeyDays";
import {
  ROTATING_LIFETIMES, updateInternalConnection, type InternalConnection, type InternalConnectionTokenLifetime,
} from "@/lib/internalConnections";
import { Backdrop, useOverlayLayer } from "@/lib/overlayLayer";
import { PERSONAL_ACCESS_TOKEN_LIFETIMES } from "@/lib/personalAccessTokens";
import { settingsErrorMessage } from "@/lib/settingsErrors";
import type { Session } from "@/types";
import dialogStyles from "@/components/settings/DeveloperSettings.module.css";
import rotation from "./InternalConnectionRotation.module.css";
import { AutoRotateRow } from "./InternalConnectionAutoRotate";

const LIFETIME_DAYS: Record<Exclude<InternalConnectionTokenLifetime, "">, number> = { "7d": 7, "30d": 30, "90d": 90, "180d": 180, "1y": 365 };

/** A connection's token lifetime as its button and menu name it: "" is "만료일 없음". */
export function lifetimeWord(t: TFunction, lifetime: InternalConnectionTokenLifetime) {
  return lifetime ? t(`workspaceSettingsDialog:personalAccessTokenLifetime${lifetime}`) : t("workspaceSettingsDialog:developerTools.internal.noExpiration");
}

/**
 * The lifetimes a connection's tokens may be given —
 * where the workspace's organization holds keys to fewer days, only those
 * within them, never none.
 */
export function lifetimesWithin(heldDays: number): InternalConnectionTokenLifetime[] {
  const within = PERSONAL_ACCESS_TOKEN_LIFETIMES.filter((lifetime) => !heldDays || LIFETIME_DAYS[lifetime] <= heldDays);
  if (heldDays) return within.length ? within : [PERSONAL_ACCESS_TOKEN_LIFETIMES[0]];
  return [...within, ""];
}

/** The lifetime menu, its value at the end of its row ("토큰 만료 ⌄": 180 wide, 8 away, at the button's end). */
export function LifetimeChoice({ value, onChange, heldDays, label }: {
  value: InternalConnectionTokenLifetime; onChange(lifetime: InternalConnectionTokenLifetime): void; heldDays: number; label: string;
}) {
  const { t } = useTranslation("workspaceSettingsDialog");
  const offered = lifetimesWithin(heldDays);
  const shown = offered.includes(value) ? value : offered[offered.length - 1];
  return (
    <AppSelect look="value" plain="ticked" className={dialogStyles.expiryChoice} menuWidth={180} menuGap={8} menuAlign="end"
      aria-label={label} value={shown || "never"} data-connection-lifetime-choice
      onChange={(event) => onChange((event.target.value === "never" ? "" : event.target.value) as InternalConnectionTokenLifetime)}>
      {offered.map((lifetime) => <option key={lifetime || "never"} value={lifetime || "never"}>{lifetimeWord(t, lifetime)}</option>)}
    </AppSelect>
  );
}

/**
 * "새 토큰 만료일" on a connection's page: the lifetime each new token gets — one
 * made again on the page or by a token exchange —, whether the current
 * token takes it too, counted from the save, "자동 교체" for a lifetime of
 * 30 days or more (AutoRotateRow) — turned on for a token that never ends
 * or ends within a week, the current token takes the lifetime too, so it
 * can rotate — and "만료일 저장". Saved only then; closed, nothing changes.
 */
export function InternalConnectionLifetimeDialog({ session, workspaceId, connection, onSaved, onClose }: {
  session: Session; workspaceId: string; connection: InternalConnection; onSaved(connection: InternalConnection): void; onClose(): void;
}) {
  const { t } = useTranslation(["workspaceSettingsDialog", "common"]);
  const titleId = useId();
  const overlayRef = useRef<HTMLDivElement>(null), dialogRef = useRef<HTMLElement>(null), closeRef = useRef<HTMLButtonElement>(null);
  const heldDays = useHeldKeyDays(session, workspaceId);
  const [lifetime, setLifetime] = useState<InternalConnectionTokenLifetime>(connection.tokenLifetime);
  const [applyToCurrent, setApplyToCurrent] = useState(false);
  const [autoRotate, setAutoRotate] = useState(connection.autoRotate);
  const keysStop = connection.signingKeys.some((key) => !key.revokedAt);
  const rotating = ROTATING_LIFETIMES.has(lifetime) && !keysStop;
  function turnAutoRotate(on: boolean) {
    setAutoRotate(on);
    const endsSoon = !connection.expiresAt || connection.expiresAt - Date.now() <= 7 * 24 * 60 * 60 * 1000;
    if (on && endsSoon) setApplyToCurrent(true);
  }
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const { zIndex } = useOverlayLayer(true, {
    kind: "dialog", ref: dialogRef, modalOwned: () => [overlayRef.current], onEscape: () => { if (!busy) onClose(); }, initialFocus: closeRef,
  });
  async function save() {
    if (busy) return;
    setBusy(true);
    setError("");
    try {
      onSaved(await updateInternalConnection(session, workspaceId, connection.id,
        { tokenLifetime: lifetime, applyToCurrent, autoRotate: autoRotate && rotating }));
      onClose();
    } catch (failure) {
      setError(settingsErrorMessage(failure, t("appFailed")));
    } finally {
      setBusy(false);
    }
  }
  const label = t("developerTools.internal.lifetimeDialog.expiration");
  return createPortal(
    <div ref={overlayRef} className={dialogStyles.overlay} style={{ zIndex }} data-connection-lifetime-dialog>
      <Backdrop className={dialogStyles.backdrop} disabled={busy} onClick={onClose} />
      <section ref={dialogRef} className={dialogStyles.dialog} role="dialog" aria-modal="true" aria-labelledby={titleId} aria-busy={busy || undefined}>
        <div className={dialogStyles.dialogHead}>
          <h2 id={titleId} className={dialogStyles.dialogTitle}>{t("developerTools.internal.lifetime")}</h2>
          <button ref={closeRef} type="button" className={dialogStyles.dialogClose} aria-label={t("common:actions.close")} disabled={busy}
            onClick={onClose}><X size="small" aria-hidden="true" /></button>
        </div>
        <div className={dialogStyles.dialogBody}>
          <p className={dialogStyles.dialogNote}>{t("developerTools.internal.lifetimeDialog.description")}</p>
          <div className={dialogStyles.expiryRow}>
            <span className={dialogStyles.expiryText}>
              <span className={dialogStyles.fieldLabel}>{label}</span>
              <span className={dialogStyles.fieldNote}>{t("developerTools.internal.lifetimeNote")}</span>
            </span>
            <LifetimeChoice value={lifetime} onChange={setLifetime} heldDays={heldDays} label={label} />
          </div>
          <div className={rotation.switchRow}>
            <span className={dialogStyles.expiryText}>
              <span className={dialogStyles.fieldLabel} id={`${titleId}-current`}>{t("developerTools.internal.lifetimeDialog.applyCurrent")}</span>
              <span className={dialogStyles.fieldNote}>{t("developerTools.internal.lifetimeDialog.applyCurrentNote")}</span>
            </span>
            <Switch on={applyToCurrent} aria-labelledby={`${titleId}-current`} data-connection-lifetime-current
              onClick={() => setApplyToCurrent(!applyToCurrent)} />
          </div>
          {ROTATING_LIFETIMES.has(lifetime) ? <AutoRotateRow on={autoRotate} onChange={turnAutoRotate} keysStop={keysStop} /> : null}
          {error ? <div className={dialogStyles.error} role="alert">{error}</div> : null}
          <div className={dialogStyles.dialogActions}>
            <button type="button" className={dialogStyles.primary} disabled={busy} data-connection-lifetime-save
              onClick={() => void save()}>{t("developerTools.internal.lifetimeDialog.save")}</button>
          </div>
        </div>
      </section>
    </div>,
    document.body,
  );
}
