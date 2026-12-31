import { SwitchMark } from "@/components/Switch";
import { useId } from "react";
import { useTranslation } from "react-i18next";
import type { OrganizationSettingsMutate } from "@/lib/organizationModule";
import { organizationSettingsActions, type OrganizationSettingsSummary } from "@/organizationWire.generated";
import { styles } from "@/components/settings/workspaceSettingsOverviewStyles";

/**
 * Identity → 도메인 관리's "워크스페이스 생성": whether the people with
 * emails on the organization's verified domains may create new workspaces —
 * "Allow users to create new workspaces" — or only its owners and admins,
 * the default. The server refuses the others' new workspaces.
 * With no domain verified the choice rules nobody: it is dimmed, and says so.
 */
export function IdentityWorkspaceCreation({ organization, disabled, mutate }: {
  organization: OrganizationSettingsSummary;
  disabled: boolean;
  mutate: OrganizationSettingsMutate;
}) {
  const { t } = useTranslation("workspaceSettingsDialog");
  const wordsId = useId();
  const allowed = organization.workspaceCreationPolicy === "members";
  const rules = organization.workspaceCreationRules;
  return (
    <div className={styles.securityRow} data-workspace-creation>
      <div className={styles.securityInstruction}>
        <strong>{t("workspaceCreationTitle")}</strong>
        <span id={wordsId}>{t(!rules ? "workspaceCreationNoDomain"
          : allowed ? "workspaceCreationMembersDescription" : "workspaceCreationOwnersDescription")}</span>
      </div>
      <button
        type="button"
        role="switch"
        aria-checked={allowed}
        aria-label={t("workspaceCreationAllow")}
        aria-describedby={wordsId}
        disabled={disabled || !rules || !organization.capabilities.canManageIdentity}
        data-workspace-creation-switch
        onClick={() => void mutate({
          action: organizationSettingsActions.workspaceCreationPolicy,
          value: allowed ? "owners_admins" : "members",
        })}
      >
        <SwitchMark on={allowed} />
      </button>
    </div>
  );
}
