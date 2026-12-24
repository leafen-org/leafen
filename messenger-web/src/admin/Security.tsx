// The workspace's security settings: how people sign in. Asking everyone for a
// second factor is the messenger's own rule, stricter than the server's, as
// each service may be; how long sign-ins last and resetting passwords are the
// server's, as every sign-in is, on its management page, where these rows lead.
// There are no device settings: the messenger is opened in a browser or
// Leafen's app on a computer, and the phone apps' settings are set apart.
import { useEffect, useState } from "react";
import { ACCOUNT_PAGE_PATH } from "@leafen/shared-web/commonSignIn";
import { ownPlaceLink } from "@leafen/shared-web/ownPlaces";
import { useServerAdministrator } from "@leafen/shared-web/serverAdministrator";

import { callMethod } from "./adminCalls";
import { whyWords } from "../FailedLine";
import type { Word } from "../words";
import { AdminHead, type AdminShared } from "./AdminPage";

// The server's management page's sections these rows lead to: how long a
// sign-in lasts is set on its single sign-on connections, and every managed
// account's password is reset from its managed accounts.
const SERVER_SESSIONS = "/server/sso";
const SERVER_PASSWORDS = "/server/managed";

export default function Security({ t, owner }: AdminShared) {
  const [required, setRequired] = useState<boolean | null>(null);
  const [editing, setEditing] = useState(false);
  const [choice, setChoice] = useState(false);
  const [why, setWhy] = useState("");
  // The server's sections open for the server's administrator alone.
  const serverAdmin = useServerAdministrator();
  useEffect(() => {
    void callMethod("admin.rules.get").then((answer) => {
      if (!answer.ok) return setWhy(whyWords(t, answer.error));
      setRequired(Boolean((answer.rules as { second_factor?: boolean }).second_factor));
    });
  }, []);
  const save = async () => {
    setWhy("");
    const answer = await callMethod("admin.rules.set", { rules: JSON.stringify({ second_factor: choice }) });
    if (!answer.ok) return setWhy(answer.error === "two_factor_setup_required" ? t("secOwnFirst") : whyWords(t, answer.error));
    setRequired(choice);
    setEditing(false);
  };
  const serverRow = (title: Word, value: Word, help: Word, address: string) => (
    <div className="m-admin-rule m-security-row">
      <div><strong>{t(title)}</strong></div>
      <div className="m-security-value"><span>{t(value)}</span><p className="m-dim">{t(help)}</p></div>
      {serverAdmin && <a className="m-outline m-security-edit" {...ownPlaceLink(address)}>{t("secOnServer")}</a>}
    </div>
  );
  return (
    <>
      <AdminHead title={t("secTitle")} />
      <h2 className="m-security-head">{t("secSignIn")}</h2>
      <p className="m-dim">{t("secSignInHelp")}</p>
      {why && <p className="m-kit-wrong" role="alert">{why}{why === t("secOwnFirst") && <> <a {...ownPlaceLink(ACCOUNT_PAGE_PATH)}>{t("secOwnAccount")}</a></>}</p>}
      {required !== null && (
        <div className="m-admin-rules">
          <div className="m-admin-rule m-security-row">
            <div><strong>{t("secTwoFactor")}</strong></div>
            <div className="m-security-value">
              {editing ? (
                <fieldset className="m-security-choice" aria-label={t("secTwoFactor")}>
                  <label><input type="radio" checked={!choice} onChange={() => setChoice(false)} /> {t("secNotRequired")}</label>
                  <label><input type="radio" checked={choice} onChange={() => setChoice(true)} /> {t("secRequired")}</label>
                  <span>
                    <button type="button" className="m-outline" onClick={() => setEditing(false)}>{t("cancel")}</button>
                    <button type="button" className="m-green" onClick={() => void save()}>{t("save")}</button>
                  </span>
                </fieldset>
              ) : (
                <>
                  <span>{t(required ? "secRequired" : "secNotRequired")}</span>
                  <p className="m-dim">{t(required ? "secRequiredHelp" : "secNotRequiredHelp")}</p>
                </>
              )}
            </div>
            {/* Asking everyone for it is the owners' to change. */}
            {owner && !editing && <button type="button" className="m-outline m-security-edit" onClick={() => (setChoice(required), setEditing(true))}>{t("edit")}</button>}
          </div>
          {serverRow("secDesktopSessions", "secOnServerValue", "secSessionsHelp", SERVER_SESSIONS)}
          {serverRow("secMobileSessions", "secOnServerValue", "secSessionsHelp", SERVER_SESSIONS)}
          {serverRow("secPasswordReset", "secOnServerValue", "secPasswordHelp", SERVER_PASSWORDS)}
        </div>
      )}
    </>
  );
}
