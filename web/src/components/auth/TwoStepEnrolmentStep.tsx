import { type FormEvent, useEffect, useState } from "react";
import { useTranslation } from "react-i18next";
import { api } from "@/api";
import type { AuthMFAEnrollment } from "@/authWire.generated";
import { triggerBrowserFileDownload } from "@/lib/browserFileDownload";
import { useCopyNotice } from "@/lib/copyNotice";
import { withLoadDeadline } from "@/lib/lazyScreen";
import { productErrorMessage } from "@/lib/productErrorPresentation";
import { fieldFocusOnOpen } from "@/lib/screenKind";
import type { Session } from "@/types";
import styles from "../AuthGate.module.css";
import own from "./TwoStepEnrolmentStep.module.css";
import { LeafenBrand } from "./LanguageStep";

/**
 * The sign-in step an organization asking its members for a password and
 * 2-step verification gives a member's sign-in that hasn't gone through it,
 * before the workspace opens (internal/app/account_two_step_enrolment.go):
 * the authenticator's QR code (its key for an app that can't scan), the
 * code it shows, then the recovery codes to keep, as Settings › Account
 * turns it on. The code counts this sign-in as gone through it. Where it is
 * on already (`confirm`) — a device joined with a code — the step asks only
 * the authenticator's code for this sign-in.
 */
export function TwoStepEnrolmentStep({ session, confirm = false, onDone, onSignOut }: {
  session: Session;
  confirm?: boolean;
  onDone(): void;
  onSignOut(): void;
}) {
  const { t } = useTranslation(["authGate", "workspaceSettingsDialog"]);
  const copy = useCopyNotice();
  const [enrollment, setEnrollment] = useState<AuthMFAEnrollment | null>(null);
  const [qrCode, setQRCode] = useState("");
  const [qrFailed, setQRFailed] = useState(false);
  const [code, setCode] = useState("");
  const [recoveryCodes, setRecoveryCodes] = useState<string[]>([]);
  const [busy, setBusy] = useState(!confirm);
  const [error, setError] = useState("");

  useEffect(() => {
    if (confirm) return undefined;
    let live = true;
    void api.enrollAccountTOTP(session).then(async (next) => {
      if (!live) return;
      setEnrollment(next);
      setBusy(false);
      try {
        const { default: QRCode } = await withLoadDeadline(() => import("qrcode"));
        const dataUrl = await QRCode.toDataURL(next.qrCodeUri, { margin: 1, width: 280 });
        if (live) setQRCode(dataUrl);
      } catch {
        if (live) setQRFailed(true);
      }
    }, (caught) => {
      if (!live) return;
      setError(productErrorMessage(caught, "accountSecurity.mfa"));
      setBusy(false);
    });
    return () => { live = false; };
  }, [confirm, session]);

  async function confirmSignIn(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (code.length !== 6) {
      setError(t("authGate:enterVerificationCode"));
      return;
    }
    setBusy(true);
    setError("");
    try {
      await api.confirmSessionSecondFactor(session, code);
      onDone();
    } catch (caught) {
      setError(productErrorMessage(caught, "accountSecurity.mfa"));
      setBusy(false);
    }
  }

  async function turnOn(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!enrollment || code.length !== 6) {
      setError(t("authGate:enterVerificationCode"));
      return;
    }
    setBusy(true);
    setError("");
    try {
      await api.confirmAccountTOTP(session, { factorId: enrollment.factorId, code });
      setRecoveryCodes(enrollment.recoveryCodes);
    } catch (caught) {
      setError(productErrorMessage(caught, "accountSecurity.mfa"));
    } finally {
      setBusy(false);
    }
  }

  function saveCodes() {
    const blob = new Blob([`${recoveryCodes.join("\n")}\n`], { type: "text/plain;charset=utf-8" });
    void triggerBrowserFileDownload(blob, "leafen-recovery-codes.txt", { revokeAfterMs: 1000 });
  }

  return (
    <main className={styles.screen}>
      <section className={styles.panel} aria-busy={busy} data-testid="two-step-enrolment">
        <LeafenBrand />
        {recoveryCodes.length ? (
          <div className={styles.form} data-two-step-recovery-codes>
            <div className={styles.notice}>
              <strong>{t("authGate:twoStepRecoveryTitle")}</strong>
              <p>{t("authGate:twoStepRecoveryBody")}</p>
            </div>
            <code className={own.codes}>{recoveryCodes.join("\n")}</code>
            <div className={own.codeActions}>
              <button type="button" className={styles.secondary} onClick={() => void copy(recoveryCodes.join("\n"))}>{t("workspaceSettingsDialog:copyCodes")}</button>
              <button type="button" className={styles.secondary} onClick={saveCodes}>{t("workspaceSettingsDialog:saveAsText")}</button>
            </div>
            <button type="button" className={styles.primary} onClick={onDone} autoFocus={fieldFocusOnOpen()}>{t("authGate:twoStepContinue")}</button>
          </div>
        ) : confirm ? (
          <form className={styles.form} onSubmit={(event) => void confirmSignIn(event)} data-two-step-confirm>
            <div className={styles.notice}>
              <strong>{t("authGate:twoStepConfirmTitle")}</strong>
              <p>{t("authGate:twoStepConfirmBody")}</p>
            </div>
            <label className={styles.label} htmlFor="two-step-enrolment-code">{t("authGate:verificationCodeLabel")}</label>
            <input id="two-step-enrolment-code" className={styles.input} value={code} placeholder="123456" inputMode="numeric" autoComplete="one-time-code" maxLength={6}
              onChange={(event) => setCode(event.target.value.replace(/\D/gu, "").slice(0, 6))} disabled={busy} required
              autoFocus={fieldFocusOnOpen()} aria-invalid={error ? true : undefined} aria-describedby={error ? "two-step-enrolment-error" : undefined} />
            <button className={styles.primary} type="submit" disabled={busy}>{t("authGate:twoStepConfirmCta")}</button>
            {error ? <p id="two-step-enrolment-error" className={styles.error} role="alert" aria-live="assertive">{error}</p> : null}
            <button className={styles.linkButton} type="button" onClick={onSignOut} disabled={busy}>{t("authGate:signOutInstead")}</button>
          </form>
        ) : (
          <form className={styles.form} onSubmit={(event) => void turnOn(event)}>
            <div className={styles.notice}>
              <strong>{t("authGate:twoStepRequiredTitle")}</strong>
              <p>{t("authGate:twoStepRequiredBody")}</p>
            </div>
            <div className={own.qr}>
              {qrCode ? <img src={qrCode} alt={t("workspaceSettingsDialog:qrAlt")} />
                : <span>{qrFailed ? t("workspaceSettingsDialog:qrCodeFailed") : t("workspaceSettingsDialog:qrCreating")}</span>}
            </div>
            {enrollment ? (
              <details className={styles.moreHelp}>
                <summary>{t("authGate:twoStepKeySummary")}</summary>
                <div className={own.keyRow}>
                  <input className={styles.input} readOnly value={enrollment.secret} aria-label={t("workspaceSettingsDialog:ariaAuthSecret")} />
                  <button type="button" className={styles.secondary} onClick={() => void copy(enrollment.secret)}>{t("workspaceSettingsDialog:copyKey")}</button>
                </div>
              </details>
            ) : null}
            <label className={styles.label} htmlFor="two-step-enrolment-code">{t("authGate:verificationCodeLabel")}</label>
            <input id="two-step-enrolment-code" className={styles.input} value={code} placeholder="123456" inputMode="numeric" autoComplete="one-time-code" maxLength={6}
              onChange={(event) => setCode(event.target.value.replace(/\D/gu, "").slice(0, 6))} disabled={busy || !enrollment} required
              autoFocus={fieldFocusOnOpen()} aria-invalid={error ? true : undefined} aria-describedby={error ? "two-step-enrolment-error" : undefined} />
            <button className={styles.primary} type="submit" disabled={busy || !enrollment}>{t("authGate:twoStepCta")}</button>
            {error ? <p id="two-step-enrolment-error" className={styles.error} role="alert" aria-live="assertive">{error}</p> : null}
            <button className={styles.linkButton} type="button" onClick={onSignOut} disabled={busy}>{t("authGate:signOutInstead")}</button>
          </form>
        )}
      </section>
    </main>
  );
}
