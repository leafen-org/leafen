import { type FormEvent, useEffect, useId, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { api } from "@/api";
import type { AccountReauthState } from "@/authWire.generated";
import { ShieldCheckIcon } from "@/icons/leafen";
import { passkeyErrorMessage } from "@/lib/passkeyErrorMessage";
import { answerPasskeyPrompt, browserPasskeysAvailable } from "@/lib/passkeys";
import type { Session } from "@/types";
import { AccountSecurityDialog } from "./AccountSecurityDialog";
import { CompanyLoginConfirm, companyMade, type CompanyWays } from "./CompanyLoginConfirm";
import { WayInConfirm } from "./WayInConfirm";
import cardStyles from "./AccountCardDialog.module.css";
import type { useAccountPasskeys } from "./useAccountPasskeys";

/** What a passkey's prompt is begun for to add another by it (the server's passkey_add_check.go). */
const ADDING = "account.passkey.add";

/**
 * The window a passkey is added from where the account has its password or a
 * passkey for this address: one of them first, in the same window removing
 * the password asks in (AccountPasswordRemoval). The password is asked where
 * the account has one, a passkey's prompt where it has one this browser can
 * ask, the company's login of an account a company made
 * (CompanyLoginConfirm), and of one with none of them whatever its person can
 * go back the way they came by (WayInConfirm); once it is taken, the browser's own prompt makes
 * the new passkey.
 */
export function AccountPasskeyAddConfirm({ session, keys }: {
  session: Session; keys: ReturnType<typeof useAccountPasskeys>;
}) {
  const { t } = useTranslation(["workspaceSettingsDialog", "common"]);
  const fieldId = useId();
  const [ways, setWays] = useState<(Pick<AccountReauthState, "password" | "passkey" | "wayIn"> & CompanyWays) | null>(null);
  const [password, setPassword] = useState("");
  const [asking, setAsking] = useState(false);
  const [promptError, setPromptError] = useState("");
  const prompt = useRef<AbortController | null>(null);
  const live = useRef(session);
  live.current = session;
  const error = promptError || keys.confirmError;
  useEffect(() => {
    const read = new AbortController();
    // Unread, the password is asked for: the server says so where the account has none.
    void api.readAccountReauth(live.current, read.signal).then(
      (found) => setWays({ ...found, passkey: found.passkey && browserPasskeysAvailable() }),
      () => { if (!read.signal.aborted) setWays({ password: true, passkey: false }); });
    return () => { read.abort(); prompt.current?.abort(); };
  }, []);

  function close() {
    prompt.current?.abort();
    keys.cancelConfirm();
  }

  async function confirm(event: FormEvent) {
    event.preventDefault();
    setPromptError("");
    await keys.add({ currentPassword: password });
  }

  async function confirmByPasskey() {
    prompt.current?.abort();
    const asked = new AbortController();
    prompt.current = asked;
    setAsking(true);
    setPromptError("");
    keys.clearConfirmError();
    try {
      const begun = await api.beginAccountReauthPasskey(session, ADDING, asked.signal);
      const passkeyCredential = await answerPasskeyPrompt(begun.options, asked.signal);
      if (!asked.signal.aborted) await keys.add({ passkeyTicket: begun.ticket, passkeyCredential });
    } catch (cause) {
      if (!asked.signal.aborted) setPromptError(passkeyErrorMessage(cause, (key) => t(key), "auth.passkey"));
    } finally {
      if (prompt.current === asked) setAsking(false);
    }
  }

  const busy = keys.busy;
  const company = companyMade(ways);
  const wayIn = ways && !company && !ways.password && !ways.passkey ? ways.wayIn : undefined;
  const byPasskey = (first: boolean) => ways?.passkey ? <button type="button" className={cardStyles.wide} data-kind={first ? "primary" : "cancel"}
    disabled={busy || asking} data-passkey-add-by-passkey onClick={() => void confirmByPasskey()}>
    {t(asking ? "forgetPasswordPasskeyAsking" : "passkeyAddByPasskey")}</button> : null;
  const cancel = <button type="button" className={cardStyles.wide} data-kind="cancel" disabled={busy} onClick={close}>{t("common:actions.cancel")}</button>;
  return <AccountSecurityDialog title={t("passkeyAddConfirmTitle")} busy={busy} onClose={close}
    card={{ mark: <ShieldCheckIcon size="card" />, words: t(wayIn ? "wayIn.detailAdd" : !company ? "passkeyAddConfirmDetail" : ways?.codeStands ? "companyConfirm.detailWithCode" : "companyConfirm.detailAdd") }}>
    {ways && company ? <div className={cardStyles.fields} data-passkey-add-confirm="company">
      <div className={cardStyles.stack}>
        <CompanyLoginConfirm session={session} action={ADDING} ways={ways} busy={busy || asking} codeWord={t("companyConfirm.codeAdd")}
          loginWord={t("companyConfirm.add")} refused={error} onEdit={() => { setPromptError(""); keys.clearConfirmError(); }} onProof={(proof) => keys.add(proof)} />
        {byPasskey(false)}
        {cancel}
      </div>
    </div> : null}
    {wayIn ? <div className={cardStyles.fields} data-passkey-add-confirm="way-in">
      <div className={cardStyles.stack}>
        <WayInConfirm session={session} action={ADDING} wayIn={wayIn} origin={ways?.ssoOrigin} adds busy={busy || asking} refused={error}
          onEdit={() => { setPromptError(""); keys.clearConfirmError(); }} onProof={(proof, refusal) => keys.add(proof, refusal)} />
        {cancel}
      </div>
    </div> : null}
    {ways && !company && !wayIn ? <form className={cardStyles.fields} onSubmit={(event) => void confirm(event)} data-passkey-add-confirm>
      {ways.password ? <>
        {/* The account's name, for a password manager to fill the password by. */}
        <input type="text" autoComplete="username" value={session.user.email ?? ""} readOnly hidden />
        <label className={cardStyles.fieldName} htmlFor={fieldId}>{t("currentPassword")}</label>
        <input id={fieldId} className={cardStyles.field} type="password" autoComplete="current-password" disabled={busy}
          value={password} aria-invalid={keys.wrongPassword ? true : undefined}
          aria-describedby={`${fieldId}-error ${fieldId}-forgot`}
          onChange={(event) => { setPromptError(""); keys.clearConfirmError(); setPassword(event.target.value); }} />
      </> : null}
      {error ? <p id={`${fieldId}-error`} className={cardStyles.error} role="alert">{error}</p> : null}
      {ways.password ? <p id={`${fieldId}-forgot`} className={cardStyles.hint}>{t("passkeyAddConfirmForgotten")}</p> : null}
      <div className={cardStyles.stack}>
        {ways.password ? <button type="submit" className={cardStyles.wide} data-kind="primary" disabled={busy || asking || !password}>
          {t("passkeyAddConfirmButton")}</button> : null}
        {byPasskey(!ways.password)}
        {cancel}
      </div>
    </form> : null}
  </AccountSecurityDialog>;
}
