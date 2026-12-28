import { useId } from "react";
import { useTranslation } from "react-i18next";
import { useTypedOver } from "../../../../shared-web/src/typedOver";

import type { OrganizationSettingsMutate } from "@/lib/organizationModule";
import { organizationSettingsActions } from "@/organizationWire.generated";
import { workspaceMembershipBounds } from "@/workspaceMembershipWire.generated";
import { useSettingsUnsaved, type SettingsSaveWords } from "./settingsUnsaved";
import general from "./WorkspaceGeneral.module.css";

const NAME_SAVE_WORDS: SettingsSaveWords = {
  message: "workspaceSettingsDialog:organizationNameLeave",
  save: "workspaceSettingsDialog:workspaceNameLeaveSave",
  discard: "workspaceSettingsDialog:workspaceNameLeaveDiscard",
};

/**
 * The organization's name, which its owner changes here as a workspace's
 * owner changes the workspace's in 일반: the field over its words, saved
 * only from its button, and a name typed and not saved asked about on
 * leaving. Anyone else reads it. It is named for its owner when it is made,
 * in their language; this is where it becomes the company's.
 */
export function OrganizationNameField({ name, canRename, disabled, mutate }: {
  name: string;
  canRename: boolean;
  disabled: boolean;
  mutate: OrganizationSettingsMutate;
}) {
  const { t } = useTranslation("workspaceSettingsDialog");
  const fieldId = useId();
  // A name saved here or elsewhere is the field's again, but over what is typed.
  const [draft, setDraft, given] = useTypedOver(name);
  const unsaved = canRename && draft.trim() !== "" && draft.trim() !== name;
  const save = async () => {
    given();
    await mutate({ action: organizationSettingsActions.rename, value: draft.trim() });
    return true;
  };
  useSettingsUnsaved(unsaved, undefined, undefined, { words: NAME_SAVE_WORDS, run: save });
  return (
    <div className={general.stacked} data-organization-name>
      <label htmlFor={fieldId}>{t("organizationNameField")}</label>
      <p>{t(canRename ? "organizationNameHint" : "organizationNameOwnerOnly")}</p>
      <div className={general.box}>
        <input id={fieldId} value={draft} maxLength={workspaceMembershipBounds.creationNameRunes}
          disabled={!canRename || disabled} onChange={(event) => setDraft(event.target.value)} />
        {unsaved ? (
          <button type="button" className={general.boxSave} disabled={disabled} onClick={() => void save()}>{t("saveName")}</button>
        ) : null}
      </div>
    </div>
  );
}
