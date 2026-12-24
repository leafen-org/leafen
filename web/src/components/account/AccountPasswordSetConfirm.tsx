import { useEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { api } from "@/api";
import type { AccountReauthState } from "@/authWire.generated";
import { ShieldCheckIcon } from "@/icons/leafen";
import { signInThroughApp } from "@/lib/appSignIn";
import { isPackagedClient } from "@/lib/packagedClient";
import { passkeyErrorMessage } from "@/lib/passkeyErrorMessage";
import { answerPasskeyPrompt, browserPasskeysAvailable } from "@/lib/passkeys";
import type { Session } from "@/types";
import { AccountSecurityDialog } from "./AccountSecurityDialog";
import { CompanyLoginConfirm, companyMade, type CompanyWays } from "./CompanyLoginConfirm";
import { WayInConfirm, type WayInProof } from "./WayInConfirm";
import cardStyles from "./AccountCardDialog.module.css";
import type { useAccountSecurity } from "./useAccountSecurity";

/** What a passkey's prompt is begun for to set a first password by it (the server's password_set_check.go). */
const SETTING = "account.password.set";

/** Who sets it, the account settings or the step that asks for it (FirstPasswordConfirm), and how that goes. */
type Setting = Pick<ReturnType<typeof useAccountSecurity>, "error" | "clearError" | "setPassword"> & { busy: string; refresh(): Promise<unknown> };

/**
 * Where the passkey is answered: in this window; in the system's browser, as
 * the app's own window can't ask for a passkey of the server's address; or
 * nowhere this window reaches — a browser without passkeys, or the server
 * opened at another address than the one its passkeys belong to.
 */
type Where = { kind: "here" } | { kind: "browser"; origin: string } | { kind: "unsupported" } | { kind: "elsewhere"; origin: string };

/**
 * The window a first password is set from where the account has a passkey
 * for this address: that passkey first, in the window adding a passkey asks
 * in (AccountPasskeyAddConfirm). The password typed waits in the window
 * behind it and goes with the passkey's answer; cancel returns to it. In the
 * app, the browser's page for the account's logins sets it, typed there. An
 * account a company made is asked for that company's login instead, beside
 * the passkey it may have here (CompanyLoginConfirm); one with neither, for
 * whatever its person can go back the way they came by (WayInConfirm), of
 * which the code mailed stands after a passkey too.
 */
export function AccountPasswordSetConfirm({ session, security, onBack, onSet }: {
  session: Session; security: Setting; onBack(): void; onSet(): void;
}) {
  const { t } = useTranslation(["workspaceSettingsDialog", "common"]);
  const [where, setWhere] = useState<Where | null>(null);
  const [ways, setWays] = useState<(CompanyWays & Pick<AccountReauthState, "wayIn"> & { passkey: boolean }) | null>(null);
  const [byWayIn, setByWayIn] = useState(false);
  const [asking, setAsking] = useState(false);
  const [promptError, setPromptError] = useState("");
  const prompt = useRef<AbortController | null>(null);
  const busy = security.busy === "password:set";
  const error = promptError || security.error;
  const live = useRef(session);
  live.current = session;
  useEffect(() => {
    const read = new AbortController();
    // Unread, the passkey is asked for, and the server says where there is none.
    void api.readAccountReauth(live.current, read.signal).then(setWays, () => { if (!read.signal.aborted) setWays({ passkey: true }); });
    void api.passkeyCapability(read.signal).then((capability) => {
      if (isPackagedClient()) setWhere({ kind: "browser", origin: capability.origin });
      else if (!browserPasskeysAvailable()) setWhere({ kind: "unsupported" });
      else if (capability.origin && capability.origin !== window.location.origin) setWhere({ kind: "elsewhere", origin: capability.origin });
      else setWhere({ kind: "here" });
    }, (failure) => {
      if (read.signal.aborted) return;
      // Unread, a browser asks here, where the server says whether it can.
      if (isPackagedClient()) setPromptError(passkeyErrorMessage(failure, (key) => t(key), "auth.passkey"));
      else setWhere({ kind: "here" });
    });
    return () => { read.abort(); prompt.current?.abort(); };
  }, [t]);

  function back() {
    prompt.current?.abort();
    onBack();
  }

  async function confirmByPasskey() {
    prompt.current?.abort();
    const asked = new AbortController();
    prompt.current = asked;
    setAsking(true);
    setPromptError("");
    setByWayIn(false);
    try {
      const begun = await api.beginAccountReauthPasskey(session, SETTING, asked.signal);
      const passkeyCredential = await answerPasskeyPrompt(begun.options, asked.signal);
      if (!asked.signal.aborted && await security.setPassword({ passkeyTicket: begun.ticket, passkeyCredential })) onSet();
    } catch (cause) {
      if (!asked.signal.aborted) setPromptError(passkeyErrorMessage(cause, (key) => t(key), "auth.passkey"));
    } finally {
      if (prompt.current === asked) setAsking(false);
    }
  }

  // The app's window hands it to the browser, and reads the account again when it comes back.
  async function setInBrowser(origin: string) {
    prompt.current?.abort();
    const asked = new AbortController();
    prompt.current = asked;
    setAsking(true);
    setPromptError("");
    try {
      await signInThroughApp(`${origin}/auth/passkey?manage=password`, "passkeyCompletion", asked.signal);
      if (!asked.signal.aborted && await security.refresh()) onSet();
    } catch (cause) {
      if (!asked.signal.aborted) setPromptError(passkeyErrorMessage(cause, (key) => t(key), "accountPasskeys.update"));
    } finally {
      if (prompt.current === asked) setAsking(false);
    }
  }

  const company = companyMade(ways);
  // The app's own window answers no passkey; the company's login comes back to it.
  const byPasskey = where?.kind === "here" && ways?.passkey ? <button type="button" className={cardStyles.wide} data-kind={company ? "cancel" : "primary"}
    disabled={busy || asking} data-password-set-by-passkey onClick={() => void confirmByPasskey()}>
    {t(asking ? "forgetPasswordPasskeyAsking" : "passwordSetByPasskey")}</button> : null;
  const cancel = <button type="button" className={cardStyles.wide} data-kind="cancel" disabled={busy} onClick={back}>{t("common:actions.cancel")}</button>;
  if (ways && company) return <AccountSecurityDialog title={t("passwordSetConfirmTitle")} busy={busy} onClose={back}
    card={{ mark: <ShieldCheckIcon size="card" />, words: t(ways.codeStands ? "companyConfirm.detailWithCode" : "companyConfirm.detailSet") }}>
    <div className={cardStyles.fields} data-password-set-confirm="company">
      <div className={cardStyles.stack}>
        <CompanyLoginConfirm session={session} action={SETTING} ways={ways} busy={busy || asking} codeWord={t("companyConfirm.codeSet")}
          loginWord={t("companyConfirm.set")} refused={error || ""} onEdit={() => { setPromptError(""); security.clearError(); }}
          onProof={async (proof) => { if (await security.setPassword(proof)) onSet(); }} />
        {byPasskey}
        {cancel}
      </div>
    </div>
  </AccountSecurityDialog>;
  // The app's window sets it in the browser where the account has a passkey: nothing typed waits here for a mailed code.
  const wayIn = ways?.wayIn && !(ways.passkey && where?.kind === "browser") ? <WayInConfirm session={session} action={SETTING} wayIn={ways.wayIn}
    origin={ways.ssoOrigin} adds={false} busy={busy || asking} refused={byWayIn ? error || "" : ""} between={byPasskey}
    onEdit={() => { setPromptError(""); security.clearError(); }}
    onProof={async (proof: WayInProof, refusal) => { setByWayIn(true); if (await security.setPassword(proof, refusal)) onSet(); }} /> : null;
  if (wayIn && !ways?.passkey) return <AccountSecurityDialog title={t("passwordSetConfirmTitle")} busy={busy} onClose={back}
    card={{ mark: <ShieldCheckIcon size="card" />, words: t("wayIn.detailSet") }}>
    <div className={cardStyles.fields} data-password-set-confirm="way-in">
      <div className={cardStyles.stack}>
        {wayIn}
        {cancel}
      </div>
    </div>
  </AccountSecurityDialog>;
  const words = where?.kind === "browser" ? t("passwordSetConfirmInBrowser") : t("passwordSetConfirmDetail");
  return <AccountSecurityDialog title={t("passwordSetConfirmTitle")} busy={busy} onClose={back}
    card={{ mark: <ShieldCheckIcon size="card" />, words }}>
    {/* Drawn once it is known where the passkey is answered, so the focus goes to what answers it. */}
    {ways && (where || error) ? <div className={cardStyles.fields} data-password-set-confirm={where?.kind ?? "unread"}>
      {where?.kind === "unsupported" ? <p className={cardStyles.hint}>{t("passkeyDeviceUnsupported")}</p> : null}
      {where?.kind === "elsewhere" ? <p className={cardStyles.hint}>{t("passwordSetConfirmElsewhere", { origin: where.origin })}</p> : null}
      {error && !byWayIn ? <p className={cardStyles.error} role="alert">{error}</p> : null}
      <div className={cardStyles.stack}>
        {wayIn ?? byPasskey}
        {where?.kind === "browser" ? <button type="button" className={cardStyles.wide} data-kind="primary" disabled={busy || asking}
          data-password-set-in-browser onClick={() => void setInBrowser(where.origin)}>
          {t(asking ? "passwordSetInBrowserWaiting" : "passwordSetInBrowser")}</button> : null}
        {cancel}
      </div>
    </div> : null}
  </AccountSecurityDialog>;
}
