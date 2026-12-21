import { type FormEvent, useRef, useState } from "react";
import { useTranslation } from "react-i18next";

import type { OIDCConfigurationInput } from "@/enterpriseSAMLWire.generated";
import dialogs from "@/components/settings/DeveloperSettings.module.css";
import { SettingsFormDialog } from "@/components/settings/SettingsFormDialog";
import local from "@/components/settings/SettingsRows.module.css";
import { EnterpriseActionFeedback, type EnterpriseActionResult } from "./EnterpriseActionFeedback";

/**
 * What the OIDC provider gave: its issuer, the client and its secret, the
 * scopes asked for and, where the login screen shows a button for it, the
 * button's words. A secret kept is never shown: left empty, it stays.
 */
export function ConnectionOIDCDialog({ initial, secretKept, connectionName, button, busy, result, onSave, onClose }: {
  initial: OIDCConfigurationInput;
  secretKept: boolean;
  connectionName: string;
  button: boolean;
  busy: boolean;
  result: EnterpriseActionResult;
  onSave: (draft: OIDCConfigurationInput) => Promise<boolean>;
  onClose: () => void;
}) {
  const { t } = useTranslation(["workspaceSettingsDialog", "serverConsole", "common"]);
  const [draft, setDraft] = useState(initial);
  const [scopes, setScopes] = useState((initial.scopes ?? ["openid", "email", "profile"]).join(" "));
  const issuerRef = useRef<HTMLInputElement>(null);
  const submit = async (event: FormEvent) => {
    event.preventDefault();
    if (await onSave({ ...draft, scopes: scopes.split(/[\s,]+/u).filter(Boolean) })) onClose();
  };
  return (
    <SettingsFormDialog title={t("ssoOidc.edit")} busy={busy} wide initialFocus={issuerRef} onClose={onClose}>
      <form className={dialogs.dialogBody} noValidate onSubmit={(event) => void submit(event)} data-oidc-config-dialog>
        <p className={dialogs.dialogNote}>{t("ssoOidc.dialogNote")}</p>
        <label className={local.dialogField}>
          {t("serverConsole:providers.issuer")}
          <input ref={issuerRef} type="url" placeholder="https://login.example.com" value={draft.issuer}
            onChange={(event) => setDraft({ ...draft, issuer: event.target.value })} />
        </label>
        <label className={local.dialogField}>
          {t("serverConsole:providers.clientId")}
          <input value={draft.clientId} onChange={(event) => setDraft({ ...draft, clientId: event.target.value })} />
        </label>
        <label className={local.dialogField}>
          {t("serverConsole:providers.clientSecret")}
          <input type="password" autoComplete="new-password" value={draft.clientSecret ?? ""}
            placeholder={secretKept ? t("serverConsole:providers.secretSet") : undefined}
            onChange={(event) => setDraft({ ...draft, clientSecret: event.target.value })} />
        </label>
        {button ? (
          <label className={local.dialogField}>
            {t("ssoOidc.buttonName")}
            <input value={draft.name ?? ""} placeholder={connectionName} maxLength={100}
              onChange={(event) => setDraft({ ...draft, name: event.target.value })} />
          </label>
        ) : null}
        <label className={local.dialogField}>
          {t("serverConsole:providers.scopes")}
          <input value={scopes} onChange={(event) => setScopes(event.target.value)} />
        </label>
        <EnterpriseActionFeedback result={result} actions={["oidc"]} />
        <div className={dialogs.dialogActions}>
          <button type="button" className={dialogs.cancel} disabled={busy} onClick={onClose}>{t("common:actions.cancel")}</button>
          <button type="submit" className={dialogs.primary} disabled={busy}>{t("enterpriseSaveSso")}</button>
        </div>
      </form>
    </SettingsFormDialog>
  );
}
