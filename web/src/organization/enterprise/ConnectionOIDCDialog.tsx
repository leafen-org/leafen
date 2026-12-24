import { type FormEvent, useEffect, useId, useRef, useState } from "react";
import { useTranslation } from "react-i18next";

import { administratorErrorCodes } from "@/administratorWire.generated";
import { authErrorCodes } from "@/authWire.generated";
import { enterpriseSAMLErrorCodes, type OIDCConfigurationInput } from "@/enterpriseSAMLWire.generated";
import dialogs from "@/components/settings/DeveloperSettings.module.css";
import { SettingsFormDialog } from "@/components/settings/SettingsFormDialog";
import local from "@/components/settings/SettingsRows.module.css";
import { EnterpriseActionFeedback, type EnterpriseActionResult } from "./EnterpriseActionFeedback";
import { changedSettings, followedSettings } from "./ssoSettingsDraft";
import { useRefusedFields } from "./useRefusedFields";
import { typedValues } from "../../../../shared-web/src/typedValues";

// The settings the dialog holds beside the secret and the scopes.
const SETTINGS = ["enabled", "name", "issuer", "clientId", "people", "enforcement", "accountCreation"] as const;
const DEFAULT_SCOPES = ["openid", "email", "profile"];
const scopesText = (scopes: string[] | undefined) => (scopes ?? DEFAULT_SCOPES).join(" ");
const scopesOf = (text: string) => typedValues(text, "spaces");

type OIDCField = "issuer" | "clientId" | "clientSecret" | "scopes";

// The field each refusal of a save is about; the rest stay in the box under the form.
const FIELD_OF: Record<string, OIDCField> = {
  [administratorErrorCodes.oidcIssuerInvalid]: "issuer",
  [enterpriseSAMLErrorCodes.oidcIssuerAdministratorsOnly]: "issuer",
  [authErrorCodes.providerUnavailable]: "issuer",
  [authErrorCodes.providerResponseInvalid]: "issuer",
  [administratorErrorCodes.oidcClientIdRequired]: "clientId",
  [administratorErrorCodes.oidcSecretRequired]: "clientSecret",
  [administratorErrorCodes.oidcScopesInvalid]: "scopes",
};
const fieldsOf = (code: string): OIDCField[] => (FIELD_OF[code] ? [FIELD_OF[code]] : []);

/**
 * What the OIDC provider gave: its issuer, the client and its secret, the
 * scopes asked for and, where the login screen shows a button for it, the
 * button's words. A secret kept is never shown: left empty, it stays. A save
 * sends what was changed here (initial may already hold a change, as turning
 * the login on does), and a setting not changed follows the login as it is
 * read again (current), another administrator's change included. A refused
 * save marks the field it is about, with the reason under it.
 */
export function ConnectionOIDCDialog({ initial, current, secretKept, connectionName, button, busy, result, onSave, onClose }: {
  initial: OIDCConfigurationInput;
  /** The login's settings as last read. */
  current: OIDCConfigurationInput;
  secretKept: boolean;
  connectionName: string;
  button: boolean;
  busy: boolean;
  result: EnterpriseActionResult;
  onSave: (changes: Partial<OIDCConfigurationInput>) => Promise<boolean>;
  onClose: () => void;
}) {
  const { t } = useTranslation(["workspaceSettingsDialog", "serverConsole", "common"]);
  const [base, setBase] = useState(current);
  const [draft, setDraft] = useState(initial);
  const [scopes, setScopes] = useState(scopesText(initial.scopes));
  const issuerRef = useRef<HTMLInputElement>(null);
  const formRef = useRef<HTMLFormElement>(null);
  const reasonId = useId();
  const { refused, boxed, changedField } = useRefusedFields(formRef, result, "oidc", fieldsOf);
  const marks = (field: OIDCField) => (refused.includes(field) ? { "aria-invalid": true, "aria-describedby": reasonId } : {});
  // The reason stands in the field's label, under it; the field's name stays the label's words (aria-label).
  const reason = (field: OIDCField) => (refused[0] === field
    ? <small id={reasonId} className={local.fieldError} role="alert" data-oidc-field-refused={field}>{result.error}</small> : null);
  const edit = (field: OIDCField, change: Partial<OIDCConfigurationInput>) => {
    changedField(field);
    setDraft((now) => ({ ...now, ...change }));
  };
  const read = JSON.stringify(current);
  useEffect(() => {
    if (read === JSON.stringify(base)) return;
    setDraft((now) => followedSettings(base, now, current, SETTINGS));
    setScopes((now) => (scopesOf(now).join(" ") === scopesText(base.scopes) ? scopesText(current.scopes) : now));
    setBase(current);
    // Only a new reading of the login's settings moves what wasn't changed here.
  }, [read]);
  const submit = async (event: FormEvent) => {
    event.preventDefault();
    const changes: Partial<OIDCConfigurationInput> = changedSettings(base, draft, SETTINGS);
    if (scopesOf(scopes).join(" ") !== scopesText(base.scopes)) changes.scopes = scopesOf(scopes);
    if (draft.clientSecret) changes.clientSecret = draft.clientSecret;
    if (await onSave(changes)) onClose();
  };
  return (
    <SettingsFormDialog title={t("ssoOidc.edit")} busy={busy} wide initialFocus={issuerRef} onClose={onClose}>
      <form ref={formRef} className={dialogs.dialogBody} noValidate onSubmit={(event) => void submit(event)} data-oidc-config-dialog>
        <p className={dialogs.dialogNote}>{t("ssoOidc.dialogNote")}</p>
        <label className={local.dialogField}>
          {t("serverConsole:providers.issuer")}
          <input ref={issuerRef} type="url" placeholder="https://login.example.com" value={draft.issuer} {...marks("issuer")}
            aria-label={t("serverConsole:providers.issuer")}
            onChange={(event) => edit("issuer", { issuer: event.target.value })} />
          {reason("issuer")}
        </label>
        <label className={local.dialogField}>
          {t("serverConsole:providers.clientId")}
          <input value={draft.clientId} {...marks("clientId")} aria-label={t("serverConsole:providers.clientId")}
            onChange={(event) => edit("clientId", { clientId: event.target.value })} />
          {reason("clientId")}
        </label>
        <label className={local.dialogField}>
          {t("serverConsole:providers.clientSecret")}
          <input type="password" autoComplete="new-password" value={draft.clientSecret ?? ""} {...marks("clientSecret")}
            aria-label={t("serverConsole:providers.clientSecret")}
            placeholder={secretKept ? t("serverConsole:providers.secretSet") : undefined}
            onChange={(event) => edit("clientSecret", { clientSecret: event.target.value })} />
          {reason("clientSecret")}
        </label>
        {button ? (
          <label className={local.dialogField}>
            {t("ssoOidc.buttonName")}
            <input value={draft.name ?? ""} placeholder={connectionName} maxLength={100}
              onChange={(event) => setDraft((now) => ({ ...now, name: event.target.value }))} />
          </label>
        ) : null}
        <label className={local.dialogField}>
          {t("serverConsole:providers.scopes")}
          <input value={scopes} {...marks("scopes")} aria-label={t("serverConsole:providers.scopes")}
            onChange={(event) => { changedField("scopes"); setScopes(event.target.value); }} />
          {reason("scopes")}
        </label>
        <EnterpriseActionFeedback result={boxed} actions={["oidc"]} />
        <div className={dialogs.dialogActions}>
          <button type="button" className={dialogs.cancel} disabled={busy} onClick={onClose}>{t("common:actions.cancel")}</button>
          <button type="submit" className={dialogs.primary} disabled={busy}>{t("enterpriseSaveSso")}</button>
        </div>
      </form>
    </SettingsFormDialog>
  );
}
