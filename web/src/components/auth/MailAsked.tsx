import { type AriaAttributes, type ReactNode, useEffect, useState } from "react";
import { useTranslation } from "react-i18next";
import { authBounds } from "@/authWire.generated";
import styles from "../AuthGate.module.css";
import type { LoginMail, LoginMailKind } from "./useLoginMail";

const HOURS: Record<LoginMailKind, number> = {
  password_reset: authBounds.passwordResetTokenTTLSeconds / 3600,
  verification: authBounds.verificationTokenTTLSeconds / 3600,
};

/**
 * What a step says once a mail with a link was asked for by an address: that
 * it goes, what to do when none comes, and how many go to one address. The
 * server answers every address alike and never says that a mail couldn't be
 * sent or that the address has had its share, so this is said each time.
 * `again` asks for another, `anotherEmail` opens the field once more, for an
 * address typed wrong.
 */
function MailAsked({ kind, said, busy, againAt, again, anotherEmail }: {
  kind: LoginMailKind; said: string; busy: boolean; againAt: number; again: () => void; anotherEmail?: () => void;
}) {
  const { t } = useTranslation("authGate");
  const wait = useSecondsUntil(againAt);
  const held = busy || wait > 0;
  return (
    <>
      <p className={styles.success} role="status" aria-live="polite">{said}</p>
      <p className={styles.fieldHelp} data-mail-asked-help>{t("mailNotArrived")}</p>
      <p className={styles.fieldHelp} data-mail-asked-limits>{t("mailLimits", { count: HOURS[kind], most: authBounds.mailLiveLinks })}</p>
      {/* It counts down in place, focused and by one name for a screen reader, where a disabled one would lose the focus it was pressed with. */}
      <button className={styles.secondary} type="button" onClick={held ? undefined : again} aria-disabled={held} aria-label={t("sendMailAgain")} data-mail-send-again>
        {wait > 0 ? t("sendMailAgainIn", { count: wait }) : t("sendMailAgain")}
      </button>
      {anotherEmail ? <button className={styles.linkButton} type="button" onClick={anotherEmail} disabled={busy} data-mail-asked-again>{t("resetAnotherEmail")}</button> : null}
    </>
  );
}

/** The step that asks for a reset link by an address, and says it was asked for in its field's place. */
export function PasswordResetRequestStep({ mail, said, error, busy, email, setEmail, focusField, rejection, anotherEmail, back }: {
  mail: LoginMail; said: string; error: ReactNode; busy: boolean; email: string; setEmail(value: string): void;
  focusField: boolean; rejection: AriaAttributes; anotherEmail: () => void; back: () => void;
}) {
  const { t } = useTranslation("authGate");
  return (
    <form className={styles.form} noValidate onSubmit={(event) => { event.preventDefault(); if (!said) void mail.askReset(); }}>
      <div className={styles.notice}>
        <strong>{t("forgotPasswordTitle")}</strong>
        <p>{t("forgotPasswordBody")}</p>
      </div>
      <label className={styles.label} htmlFor="auth-reset-email">{t("email")}</label>
      <input
        id="auth-reset-email"
        className={styles.input}
        type="email"
        autoComplete="email"
        value={email}
        onChange={(event) => setEmail(event.target.value)}
        placeholder={t("emailPlaceholder")}
        disabled={busy || Boolean(said)}
        autoFocus={focusField}
        required
        {...rejection}
      />
      {error}
      {said ? <MailAsked kind="password_reset" said={said} busy={busy} againAt={mail.againAt("password_reset")} again={() => void mail.askReset()} anotherEmail={anotherEmail} />
        : <button className={styles.primary} type="submit" disabled={busy}>{t("sendResetLink")}</button>}
      <button className={styles.linkButton} type="button" onClick={back} disabled={busy}>{t("back")}</button>
    </form>
  );
}

/** The page of a reset link that can't be used any more: why, a new one, and the way in for whoever changed the password already. */
export function ResetLinkEnded({ said, another, back }: { said: ReactNode; another: () => void; back?: () => void }) {
  const { t } = useTranslation("authGate");
  return (
    <div className={styles.form}>
      <div className={styles.notice}><strong>{t("resetPasswordTitle")}</strong></div>
      {said}
      <button className={styles.primary} type="button" onClick={another} data-reset-new-link>{t("resetLinkNew")}</button>
      {back ? <button className={styles.linkButton} type="button" onClick={back}>{t("returnToSignIn")}</button> : null}
    </div>
  );
}

/** The step of a sign-up waiting for its address to be confirmed: as it was made, and when it logs in too early. */
export function ConfirmationMailAsked({ mail, said, error, busy, back }: {
  mail: LoginMail; said: string; error: ReactNode; busy: boolean; back: () => void;
}) {
  const { t } = useTranslation("authGate");
  return (
    <div className={styles.form} data-confirmation-mail-asked>
      <div className={styles.notice}><strong>{t("checkYourEmail")}</strong></div>
      {error}
      <MailAsked kind="verification" said={said} busy={busy} againAt={mail.againAt("verification")} again={() => void mail.askConfirmation()} />
      <button className={styles.linkButton} type="button" onClick={back} disabled={busy} data-auth-result-sign-in>{t("returnToSignIn")}</button>
    </div>
  );
}

/** The seconds left until a moment at most an interval away, told each second; 0 once it is past. */
function useSecondsUntil(moment: number) {
  const [now, setNow] = useState(() => Date.now());
  useEffect(() => {
    if (moment <= Date.now()) return undefined;
    const timer = window.setInterval(() => {
      setNow(Date.now());
      if (moment <= Date.now()) window.clearInterval(timer);
    }, 1000);
    return () => window.clearInterval(timer);
  }, [moment]);
  return Math.min(authBounds.mailIntervalSeconds, Math.max(0, Math.ceil((moment - now) / 1000)));
}
