import { type FormEvent, useEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";

import { enterpriseSCIMBounds, type SSOGroupsClaim, type SSOGroupsClaimInput } from "@/enterpriseSCIMWire.generated";
import { AppSelect } from "@/components/AppSelect";
import dialogs from "@/components/settings/DeveloperSettings.module.css";
import { SettingsFormDialog } from "@/components/settings/SettingsFormDialog";
import local from "@/components/settings/SettingsRows.module.css";
import { styles } from "@/components/settings/workspaceSettingsOverviewStyles";
import { SwitchMark } from "@/components/Switch";
import { displayDateTime } from "@/lib/displayDate";
import { SSODialogFailure, type SSODialogSave } from "./ServerSSODialogs";
import { DirectoryProblems } from "./enterprise/DirectoryProblems";
import { GroupsClaimGuide } from "./enterprise/ProviderSetupGuide";
import { changedSettings, followedSettings } from "./enterprise/ssoSettingsDraft";
import css from "./enterprise/ssoDirectory.module.css";

const VALID_DAYS = [1, 7, 30, 90, 180];

// The settings the dialog holds.
const CLAIM_SETTINGS = ["claim", "prefix", "validDays"] as const;
type ClaimSettings = Pick<SSOGroupsClaim, (typeof CLAIM_SETTINGS)[number]>;
const settingsOf = ({ claim, prefix, validDays }: SSOGroupsClaim): ClaimSettings => ({ claim, prefix, validDays });

/**
 * The second way a connection's company groups fill: what each login says
 * the person's groups are. Off by default; passed over while the directory is
 * on over SCIM, which this says, as it says what becomes of the groups it
 * filled when either is turned on or off.
 */
export function ServerSSOGroupsClaim({ claim, scimOn, busy, onSave }: {
  claim: SSOGroupsClaim;
  scimOn: boolean;
  busy: boolean;
  /** A failure is said through say in the dialog, over the page for the switch. */
  onSave: (input: SSOGroupsClaimInput, say?: (failure: string) => void) => Promise<boolean>;
}) {
  const { t } = useTranslation("workspaceSettingsDialog");
  const [editing, setEditing] = useState(false);
  return (
    <>
      <div className={styles.securityRow} data-sso-groups-claim={claim.enabled ? (claim.inUse ? "in-use" : "passed-over") : "off"}>
        <div className={styles.securityInstruction}>
          <strong>{t("ssoDirectory.claimTitle")}</strong>
          <span>{t(claim.enabled && scimOn ? "ssoDirectory.claimPassedOver" : "ssoDirectory.claimDescription")}</span>
          {claim.enabled || claim.groups ? (
            <span className={css.check}>
              <span>{t("ssoDirectory.claimNameIs", { claim: claim.claim })}</span>
              {claim.prefix ? <span>{t("ssoDirectory.claimPrefixIs", { prefix: claim.prefix })}</span> : null}
              <span>{t("ssoDirectory.claimValidFor", { count: claim.validDays })}</span>
              <span>{claim.lastReceivedAt > 0
                ? t("ssoDirectory.lastReceived", { time: displayDateTime(claim.lastReceivedAt) }) : t("ssoDirectory.nothingReceived")}</span>
              <span>{t("ssoDirectory.groups", { count: claim.groups })}</span>
            </span>
          ) : null}
          <button type="button" className={local.rowButton} disabled={busy} data-sso-groups-claim-edit onClick={() => setEditing(true)}>
            {t("ssoDirectory.claimEdit")}
          </button>
        </div>
        <button type="button" role="switch" aria-checked={claim.enabled} aria-label={t("ssoDirectory.claimTitle")}
          disabled={busy} data-sso-groups-claim-enabled onClick={() => void onSave({ enabled: !claim.enabled })}>
          <SwitchMark on={claim.enabled} />
        </button>
      </div>
      <DirectoryProblems problems={claim.enabled ? claim.problems : []} />
      {claim.inUse ? <GroupsClaimGuide /> : null}
      {editing ? <GroupsClaimDialog claim={claim} busy={busy} onSave={onSave} onClose={() => setEditing(false)} /> : null}
    </>
  );
}

/**
 * A save sends what was changed here, and the server keeps the rest as the
 * connection holds them when the save is written; while the dialog is open,
 * a setting not changed here follows the connection as it is read again
 * (claim), another administrator's change included.
 */
function GroupsClaimDialog({ claim, busy, onSave, onClose }: {
  claim: SSOGroupsClaim;
  busy: boolean;
  onSave: SSODialogSave<SSOGroupsClaimInput>;
  onClose: () => void;
}) {
  const { t } = useTranslation(["workspaceSettingsDialog", "common"]);
  const current = settingsOf(claim);
  const [base, setBase] = useState(current);
  const [draft, setDraft] = useState(current);
  const { claim: name, prefix, validDays: days } = draft;
  const [failure, setFailure] = useState("");
  const nameRef = useRef<HTMLInputElement>(null);
  const read = JSON.stringify(current);
  useEffect(() => {
    if (read === JSON.stringify(base)) return;
    setDraft((now) => followedSettings(base, now, current, CLAIM_SETTINGS));
    setBase(current);
    // Only a new reading of the connection's settings moves what wasn't changed here.
  }, [read]);
  const edit = (changes: Partial<ClaimSettings>) => setDraft((now) => ({ ...now, ...changes }));
  const submit = async (event: FormEvent) => {
    event.preventDefault();
    if (!name.trim() || busy) return;
    const changes = changedSettings(base, { claim: name.trim(), prefix: prefix.trim(), validDays: days }, CLAIM_SETTINGS);
    setFailure("");
    // Nothing changed here leaves the settings as they are.
    if (Object.keys(changes).length === 0 || await onSave(changes, setFailure)) onClose();
  };
  return (
    <SettingsFormDialog title={t("ssoDirectory.claimEdit")} busy={busy} wide initialFocus={nameRef} onClose={onClose}>
      <form className={dialogs.dialogBody} onSubmit={(event) => void submit(event)} data-sso-groups-claim-dialog>
        <label className={local.dialogField}>
          {t("ssoDirectory.claimName")}
          <input ref={nameRef} value={name} maxLength={enterpriseSCIMBounds.claimNameRunes} placeholder="groups"
            onChange={(event) => edit({ claim: event.target.value })} />
        </label>
        <label className={local.dialogField}>
          {t("ssoDirectory.claimPrefix")}
          <input value={prefix} maxLength={enterpriseSCIMBounds.claimPrefixRunes} placeholder="leafen-"
            onChange={(event) => edit({ prefix: event.target.value })} />
        </label>
        <p className={dialogs.dialogNote}>{t("ssoDirectory.claimPrefixNote")}</p>
        <label className={local.dialogField}>
          {t("ssoDirectory.claimValid")}
          <AppSelect aria-label={t("ssoDirectory.claimValid")} value={String(days)} onChange={(event) => edit({ validDays: Number(event.target.value) })}>
            {[...new Set([...VALID_DAYS, days])].sort((a, b) => a - b)
              .map((each) => <option key={each} value={each}>{t("ssoDirectory.days", { count: each })}</option>)}
          </AppSelect>
        </label>
        <p className={dialogs.dialogNote}>{t("ssoDirectory.claimValidNote")}</p>
        <SSODialogFailure>{failure}</SSODialogFailure>
        <div className={dialogs.dialogActions}>
          <button type="button" className={dialogs.cancel} disabled={busy} onClick={onClose}>{t("common:actions.cancel")}</button>
          <button type="submit" className={dialogs.primary} disabled={busy || !name.trim()}>{t("common:actions.save")}</button>
        </div>
      </form>
    </SettingsFormDialog>
  );
}
