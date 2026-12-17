import { type FormEvent, useEffect, useId, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { api } from "@/api";
import { WarningCircleIcon } from "@/icons/leafen";
import { isPackagedClient } from "@/lib/packagedClient";
import { passkeyErrorMessage } from "@/lib/passkeyErrorMessage";
import { answerPasskeyPrompt, browserPasskeysAvailable } from "@/lib/passkeys";
import type { Session } from "@/types";
import { AccountSecurityDialog } from "./AccountSecurityDialog";
import cardStyles from "./AccountCardDialog.module.css";
import type { useAccountSecurity } from "./useAccountSecurity";

/** What a passkey's prompt is begun for to remove the password by it (the server's account_password.go). */
const REMOVAL = "account.password.remove";

/**
 * The window the password is removed from: it asks for the one in use, as a
 * change does, or the prompt of a passkey the account has for this address,
 * whose answer removes it at once. Whoever forgot it is told they stay
 * logged in, and where a new one comes from.
 */
export function AccountPasswordRemoval({ session, security, onClose, onRemoved }: {
  session: Session; security: ReturnType<typeof useAccountSecurity>; onClose(): void; onRemoved(): void;
}) {
  const { t } = useTranslation(["workspaceSettingsDialog", "common"]);
  const fieldId = useId();
  const [passkey, setPasskey] = useState(false);
  const [asking, setAsking] = useState(false);
  const [passkeyError, setPasskeyError] = useState("");
  const prompt = useRef<AbortController | null>(null);
  const busy = security.busy === "password:forget";
  const error = passkeyError || security.error;
  const live = useRef(session);
  live.current = session;
  useEffect(() => {
    const read = new AbortController();
    // The app's own window has no passkeys of the server's address; unread, the password is asked for alone.
    if (!isPackagedClient() && browserPasskeysAvailable()) {
      void api.readAccountReauth(live.current, read.signal).then((ways) => setPasskey(ways.passkey), () => undefined);
    }
    return () => { read.abort(); prompt.current?.abort(); };
  }, []);

  async function remove(event: FormEvent) {
    event.preventDefault();
    setPasskeyError("");
    if (await security.forgetPassword({ currentPassword: security.passwordCurrent })) onRemoved();
  }

  async function removeByPasskey() {
    prompt.current?.abort();
    const asked = new AbortController();
    prompt.current = asked;
    setAsking(true);
    setPasskeyError("");
    try {
      const begun = await api.beginAccountReauthPasskey(session, REMOVAL, asked.signal);
      const passkeyCredential = await answerPasskeyPrompt(begun.options, asked.signal);
      if (await security.forgetPassword({ passkeyTicket: begun.ticket, passkeyCredential })) onRemoved();
    } catch (cause) {
      if (!asked.signal.aborted) setPasskeyError(passkeyErrorMessage(cause, (key) => t(key), "auth.passkey"));
    } finally {
      if (prompt.current === asked) setAsking(false);
    }
  }

  return <AccountSecurityDialog title={t("forgetPasswordConfirm")} busy={busy} onClose={onClose}
    card={{ mark: <WarningCircleIcon size="card" />, tone: "danger", words: t("forgetPasswordConfirmDetail") }}>
    <form className={cardStyles.fields} onSubmit={(event) => void remove(event)} data-password-removal>
      {/* The account's name, for a password manager to fill the password by. */}
      <input type="text" autoComplete="username" value={session.user.email ?? ""} readOnly hidden />
      <label className={cardStyles.fieldName} htmlFor={fieldId}>{t("currentPassword")}</label>
      <input id={fieldId} className={cardStyles.field} type="password" autoComplete="current-password" disabled={busy}
        value={security.passwordCurrent} aria-invalid={security.passwordInvalid === "current" && security.error ? true : undefined}
        aria-describedby={`${fieldId}-error ${fieldId}-forgot`}
        onChange={(event) => { setPasskeyError(""); security.setPasswordCurrent(event.target.value); }} />
      {error ? <p id={`${fieldId}-error`} className={cardStyles.error} role="alert">{error}</p> : null}
      <p id={`${fieldId}-forgot`} className={cardStyles.hint}>{t("forgetPasswordForgotten")}</p>
      <div className={cardStyles.stack}>
        <button type="submit" className={cardStyles.wide} data-kind="danger" disabled={busy || asking || !security.passwordCurrent}>
          {t("forgetPasswordButton")}</button>
        {passkey ? <button type="button" className={cardStyles.wide} data-kind="cancel" disabled={busy || asking} data-password-removal-passkey
          onClick={() => void removeByPasskey()}>{t(asking ? "forgetPasswordPasskeyAsking" : "forgetPasswordByPasskey")}</button> : null}
        <button type="button" className={cardStyles.wide} data-kind="cancel" disabled={busy} onClick={onClose}>{t("common:actions.cancel")}</button>
      </div>
    </form>
  </AccountSecurityDialog>;
}
