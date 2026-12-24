import { type FormEvent, useId, useState } from "react";
import { useTranslation } from "react-i18next";
import type { TFunction } from "i18next";
import { authErrorCodes, type AccountReauthState } from "@/authWire.generated";
import { errorField } from "@/lib/errorField";
import { isPackagedClient } from "@/lib/packagedClient";
import { productErrorMessage } from "@/lib/productErrorPresentation";
import type { Session } from "@/types";
import { companyLoginRoad, type CompanyLoginAnswer } from "../../../../shared-web/src/companyLogin";
import cardStyles from "./AccountCardDialog.module.css";
import { useLoginAgain } from "./useLoginAgain";

/** What an account its company made gives to confirm it's its person: the company's login gone through again, or a 2-step code. */
export type CompanyProof = CompanyLoginAnswer | { code: string };

/** What the account can confirm it's its person with here, as far as its company's login goes (the server's reauth.go). */
export type CompanyWays = Pick<AccountReauthState, "sso" | "login" | "ssoOrigin" | "ssoOff" | "codeStands" | "administrator">;

/** Whether the account is one its company made, which confirms here by that company's login or says it is off. */
export function companyMade(ways: CompanyWays | null): boolean {
  return Boolean(ways && !ways.login && (ways.sso || ways.ssoOff || ways.codeStands));
}

/** Whether the account confirms here by a login gone through again: its company's, or one it is linked to (login). */
export function confirmsByLogin(ways: CompanyWays | null): boolean {
  return companyMade(ways) || Boolean(ways?.login);
}

/** Why a company's login or a code didn't confirm it's the person, "" where the refusal is about something else. */
export function companyProofRefusal(error: unknown, email: string, t: TFunction, proof: CompanyProof | null, google = false): string {
  const said: Record<string, string> = {
    [authErrorCodes.reauthSsoExpired]: "expired",
    [authErrorCodes.reauthSsoOtherAccount]: "otherAccount",
    [authErrorCodes.reauthSsoFailed]: "failed",
    [authErrorCodes.reauthSsoOff]: "off",
    [authErrorCodes.reauthRefused]: proof && "code" in proof ? "wrongCode" : "expired",
  };
  const code = errorField(error, "code");
  const key = typeof code === "string" ? said[code] : undefined;
  if (google && key && key in GOOGLE) return t(`workspaceSettingsDialog:wayIn.${GOOGLE[key as keyof typeof GOOGLE]}`);
  return key ? t(`workspaceSettingsDialog:companyConfirm.${key}`, { email }) : "";
}

/** A company's words that Google's login has its own for. */
const GOOGLE = { otherAccount: "googleOtherAccount", failed: "googleFailed" } as const;

/**
 * The part of a window that asks an account its company made, or one linked to
 * Google's login or a company's, to confirm it's
 * its person: a 2-step code where the account's was on before this login,
 * and the company's login — in a window of the browser's, or from the app in
 * the system's browser, which comes back to it. What came is `onProof`'s to
 * send, and why it was refused comes back in `refused` until something is
 * tried anew (`onEdit`). Where that login is off, or a try at it came to
 * nothing, it says what else there is to do: an administrator's to do
 * themselves, anyone else's to ask one for.
 */
export function CompanyLoginConfirm({ session, action, ways, busy, codeWord, loginWord, refused, onEdit, onProof }: {
  session: Session; action: string; ways: CompanyWays; busy: boolean;
  /** The buttons' words, which say what goes on once it is confirmed. */
  codeWord: string; loginWord: string;
  refused: string; onEdit(): void;
  onProof(proof: CompanyProof): Promise<unknown>;
}) {
  const { t } = useTranslation(["workspaceSettingsDialog", "common"]);
  const fieldId = useId();
  const google = ways.login === "google";
  const [code, setCode] = useState("");
  const login = useLoginAgain({ session, action, onEdit, onProof, says: (ended) => typeof ended === "string" ? t(ended === "left" && google ? "wayIn.loginLeft" : `companyConfirm.${ended}`)
    : companyProofRefusal(ended.cause, session.user.email ?? "", t, null, google) || productErrorMessage(ended.cause, "accountSecurity.password") });
  const elsewhere = !isPackagedClient() && companyLoginRoad() !== "app" && ways.sso && ways.ssoOrigin && ways.ssoOrigin !== window.location.origin ? ways.ssoOrigin : "";

  const error = login.ended || refused;

  function byCode(event: FormEvent) {
    event.preventDefault();
    login.stop();
    void onProof({ code: code.trim() });
  }

  const why = error ? <p id={`${fieldId}-error`} className={cardStyles.error} role="alert">{error}</p> : null;
  const otherwise = error && login.tried ? <p className={cardStyles.hint}>{t(!ways.administrator ? "companyConfirm.stuck" : google ? "wayIn.stuckAdministratorGoogle" : "companyConfirm.stuckAdministrator")}</p> : null;
  return <>
    {ways.codeStands ? <form className={cardStyles.typed} onSubmit={byCode} data-company-confirm-code>
      <label className={cardStyles.fieldName} htmlFor={fieldId}>{t("companyConfirm.code")}</label>
      <input id={fieldId} className={cardStyles.field} type="text" inputMode="numeric" autoComplete="one-time-code" maxLength={8} disabled={busy}
        value={code} aria-invalid={error ? true : undefined} aria-describedby={`${fieldId}-error`}
        onChange={(event) => { login.anew(); setCode(event.target.value); }} />
      {why}
      <div className={cardStyles.stack}>
        <button type="submit" className={cardStyles.wide} data-kind="primary" disabled={busy || !code.trim()}>{codeWord}</button>
      </div>
    </form> : null}
    {ways.ssoOff ? <p className={cardStyles.error} role="alert">{t(ways.administrator ? "companyConfirm.offAdministrator" : "companyConfirm.off")}</p> : null}
    {ways.ssoOff && ways.administrator ? <p className={cardStyles.hint}>{t("companyConfirm.offAdministratorSteps")}</p> : null}
    {elsewhere ? <p className={cardStyles.hint}>{t(google ? "wayIn.googleElsewhere" : "companyConfirm.elsewhere", { origin: elsewhere })}</p> : null}
    {ways.codeStands ? null : why}
    {otherwise}
    {ways.sso && !elsewhere ? <button type="button" className={cardStyles.wide} data-kind={ways.codeStands ? "cancel" : "primary"}
      disabled={busy || login.asking} data-company-confirm onClick={login.begin}>{login.asking ? t(google ? "wayIn.googleWaiting" : "companyConfirm.waiting") : loginWord}</button> : null}
  </>;
}
