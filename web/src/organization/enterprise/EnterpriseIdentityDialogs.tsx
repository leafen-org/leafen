import { type FormEvent, useEffect, useId, useRef, useState } from "react";
import { useTranslation } from "react-i18next";

import { enterpriseSAMLErrorCodes, type SAMLConfigurationInput } from "@/enterpriseSAMLWire.generated";
import dialogs from "@/components/settings/DeveloperSettings.module.css";
import { SwitchMark } from "@/components/Switch";
import { SettingsFormDialog } from "@/components/settings/SettingsFormDialog";
import local from "@/components/settings/SettingsRows.module.css";
import { EnterpriseActionFeedback, type EnterpriseActionResult } from "./EnterpriseActionFeedback";
import { useCopyNotice } from "@/lib/copyNotice";
import { changedSettings, followedSettings } from "./ssoSettingsDraft";
import { useRefusedFields } from "./useRefusedFields";

// The settings the dialog holds beside the certificate.
const SAML_SETTINGS = ["enabled", "issuer", "loginUrl", "allowIdpInitiated", "enforcement", "emailAttribute", "accountCreation"] as const;

type SAMLField = "issuer" | "loginUrl" | "certificate";
const SAML_FIELD_OF: Record<string, SAMLField> = {
  [enterpriseSAMLErrorCodes.issuerInvalid]: "issuer",
  [enterpriseSAMLErrorCodes.loginUrlNotHttps]: "loginUrl",
  [enterpriseSAMLErrorCodes.certificateInvalid]: "certificate",
};

/**
 * "SAML SSO 구성 편집": what the identity provider gave, and whether it may
 * start a sign-in. Saving with the switch just turned on turns SSO on. A
 * save sends what was changed here, and a setting not changed follows the
 * login as it is read again (current), another administrator's change
 * included. A refused save marks the fields it is about, the reason under
 * the first: one left empty, each of them.
 */
export function SamlConfigDialog({ initial, current, certificateKept, busy, result, onSave, onClose }: {
  initial: SAMLConfigurationInput;
  /** The login's settings as last read. */
  current: SAMLConfigurationInput;
  certificateKept: boolean;
  busy: boolean;
  result: EnterpriseActionResult;
  onSave: (changes: Partial<SAMLConfigurationInput>) => Promise<boolean>;
  onClose: () => void;
}) {
  const { t } = useTranslation(["workspaceSettingsDialog", "common"]);
  const [base, setBase] = useState(current);
  const [draft, setDraft] = useState(initial);
  const issuerRef = useRef<HTMLInputElement>(null);
  const formRef = useRef<HTMLFormElement>(null);
  const reasonId = useId();
  const fieldsOf = (code: string): SAMLField[] => {
    if (code !== enterpriseSAMLErrorCodes.fieldsRequired) return SAML_FIELD_OF[code] ? [SAML_FIELD_OF[code]] : [];
    const empty = (field: SAMLField) => !draft[field].trim() && (field !== "certificate" || !certificateKept);
    return (["issuer", "loginUrl", "certificate"] as const).filter(empty);
  };
  const { refused, boxed, changedField } = useRefusedFields(formRef, result, "sso", fieldsOf);
  const marks = (field: SAMLField) => (refused.includes(field) ? { "aria-invalid": true, "aria-describedby": reasonId } : {});
  // The reason stands in the field's label, under it; the field's name stays the label's words (aria-label).
  const reason = (field: SAMLField) => (refused[0] === field
    ? <small id={reasonId} className={local.fieldError} role="alert" data-saml-field-refused={field}>{result.error}</small> : null);
  const edit = (field: SAMLField, value: string) => {
    changedField(field);
    setDraft((now) => ({ ...now, [field]: value }));
  };
  const read = JSON.stringify(current);
  useEffect(() => {
    if (read === JSON.stringify(base)) return;
    setDraft((now) => followedSettings(base, now, current, SAML_SETTINGS));
    setBase(current);
    // Only a new reading of the login's settings moves what wasn't changed here.
  }, [read]);
  const submit = async (event: FormEvent) => {
    event.preventDefault();
    const changes: Partial<SAMLConfigurationInput> = changedSettings(base, draft, SAML_SETTINGS);
    if (draft.certificate.trim()) changes.certificate = draft.certificate;
    if (await onSave(changes)) onClose();
  };
  return (
    <SettingsFormDialog title={t("enterpriseSsoEdit")} busy={busy} wide initialFocus={issuerRef} onClose={onClose}>
      <form ref={formRef} className={dialogs.dialogBody} noValidate onSubmit={(event) => void submit(event)} data-saml-config-dialog>
        <p className={dialogs.dialogNote}>{t("enterpriseSsoDialogNote")}</p>
        <label className={local.dialogField}>
          {t("enterpriseSamlIdpEntityId")}
          <input ref={issuerRef} value={draft.issuer} {...marks("issuer")} aria-label={t("enterpriseSamlIdpEntityId")}
            onChange={(event) => edit("issuer", event.target.value)} />
          {reason("issuer")}
        </label>
        <label className={local.dialogField}>
          {t("enterpriseSamlLoginUrl")}
          <input type="url" placeholder="https://idp.example.com/sso" value={draft.loginUrl} {...marks("loginUrl")}
            aria-label={t("enterpriseSamlLoginUrl")}
            onChange={(event) => edit("loginUrl", event.target.value)} />
          {reason("loginUrl")}
        </label>
        <label className={local.dialogField}>
          {t("enterpriseSamlCertificate")}
          <textarea rows={5} value={draft.certificate} placeholder={certificateKept ? t("enterpriseSamlCertificateKept") : undefined}
            {...marks("certificate")} aria-label={t("enterpriseSamlCertificate")} onChange={(event) => edit("certificate", event.target.value)} />
          {reason("certificate")}
        </label>
        <label className={local.switchRow}>
          {t("enterpriseSamlAllowIdpInitiated")}
          <button type="button" role="switch" aria-checked={draft.allowIdpInitiated} aria-label={t("enterpriseSamlAllowIdpInitiated")}
            onClick={() => setDraft((now) => ({ ...now, allowIdpInitiated: !now.allowIdpInitiated }))}>
            <SwitchMark on={draft.allowIdpInitiated} />
          </button>
        </label>
        <EnterpriseActionFeedback result={boxed} actions={["sso"]} />
        <div className={dialogs.dialogActions}>
          <button type="button" className={dialogs.cancel} disabled={busy} onClick={onClose}>{t("common:actions.cancel")}</button>
          <button type="submit" className={dialogs.primary} disabled={busy}>{t("enterpriseSaveSso")}</button>
        </div>
      </form>
    </SettingsFormDialog>
  );
}

/** "새 SCIM 토큰": a name, then the secret for the one time it can be copied, as a personal token's. */
export function ScimTokenDialog({ busy, result, onCreate, onClose }: {
  busy: boolean;
  result: EnterpriseActionResult;
  onCreate: (label: string) => Promise<string | null>;
  onClose: () => void;
}) {
  const { t } = useTranslation(["workspaceSettingsDialog", "common"]);
  const [label, setLabel] = useState("");
  const [secret, setSecret] = useState("");
  const copy = useCopyNotice();
  const nameRef = useRef<HTMLInputElement>(null);
  const submit = async (event: FormEvent) => {
    event.preventDefault();
    const created = await onCreate(label.trim());
    if (created) setSecret(created);
  };
  return (
    <SettingsFormDialog title={t("enterpriseScimTokenDialogTitle")} busy={busy} initialFocus={nameRef} onClose={onClose}>
      {secret ? (
        <div className={dialogs.dialogBody}>
          <p className={dialogs.dialogNote}>{t("enterpriseCopyTokenNow")}</p>
          <code className={dialogs.secret} data-scim-token-secret>{secret}</code>
          <div className={dialogs.dialogActions}>
            <button type="button" className={dialogs.secondary}
              onClick={() => void copy(secret)}>
              {t("personalAccessTokenCopy")}
            </button>
            <button type="button" className={dialogs.primary} onClick={onClose}>{t("common:actions.done")}</button>
          </div>
        </div>
      ) : (
        <form className={dialogs.dialogBody} onSubmit={(event) => void submit(event)}>
          <label className={local.dialogField}>
            {t("enterpriseTokenLabel")}
            <input ref={nameRef} value={label} placeholder={t("enterpriseDefaultTokenLabel")}
              onChange={(event) => setLabel(event.target.value)} />
          </label>
          <EnterpriseActionFeedback result={result} actions={["token:create"]} />
          <div className={dialogs.dialogActions}>
            <button type="button" className={dialogs.cancel} disabled={busy} onClick={onClose}>{t("common:actions.cancel")}</button>
            <button type="submit" className={dialogs.primary} disabled={busy}>{t("enterpriseCreateToken")}</button>
          </div>
        </form>
      )}
    </SettingsFormDialog>
  );
}
