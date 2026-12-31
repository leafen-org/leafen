import { useTranslation } from "react-i18next";

import type { OrganizationSettingsMutate } from "@/lib/organizationModule";
import { joinSentences } from "@/lib/sentenceGap";
import { organizationSettingsActions, type OrganizationSettingsSummary } from "@/organizationWire.generated";
import { RetentionPeriod, retentionMode } from "./RetentionPeriod";
import rows from "./SettingsRows.module.css";
import { styles } from "./workspaceSettingsOverviewStyles";

/** How long it is kept, where it is only read. */
function keptWords(days: number, t: (key: string, options?: Record<string, unknown>) => string) {
  const mode = retentionMode(days);
  return mode === "period" ? t("trashRetentionDays", { count: days }) : t(`activityRetention.${mode}`);
}

/**
 * How long the organization keeps its updates feed and its page analytics:
 * a year unless it sets a period or keeps them (organization_settings_mutation.go).
 * The feed is the audit log's keepers'; the analytics are the owner's to
 * keep shorter, which deletes what is past it, and their viewers read how
 * long that is.
 */
export function WorkspaceOrganizationRetention({ organization, disabled, mutate }: {
  organization: OrganizationSettingsSummary;
  disabled: boolean;
  mutate: OrganizationSettingsMutate;
}) {
  const { t } = useTranslation("workspaceSettingsDialog");
  const { capabilities } = organization;
  const { feedRetention, analyticsRetention } = organizationSettingsActions;
  const keep = (action: typeof feedRetention | typeof analyticsRetention) => async (days: number) => (await mutate({ action, value: String(days) })) !== null;
  if (!capabilities.canViewAuditLog && !capabilities.canViewAnalytics) return null;
  return (
    <section className={styles.section} role="region" aria-label={t("activityRetention.title")} data-activity-retention>
      <div className={styles.sectionTitle}>{t("activityRetention.title")}</div>
      {capabilities.canViewAuditLog ? (
        <RetentionPeriod kind="feed" days={organization.feedRetentionDays} title={t("activityRetention.feed")} help={t("activityRetention.feedHelp")}
          disabled={disabled} save={keep(feedRetention)} />
      ) : null}
      {capabilities.canViewAnalytics && !capabilities.canManageRoles ? (
        <div className={styles.securityRow} data-retention-kind="analytics" data-retention-days={organization.analyticsRetentionDays}>
          <div className={styles.securityInstruction}>
            <strong>{t("activityRetention.analytics")}</strong>
            <span>{joinSentences([t("activityRetention.analyticsHelp"), t("activityRetention.analyticsOwner")])}</span>
          </div>
          <span className={rows.rowValue}>{keptWords(organization.analyticsRetentionDays, t)}</span>
        </div>
      ) : capabilities.canViewAnalytics ? (
        <RetentionPeriod kind="analytics" days={organization.analyticsRetentionDays} title={t("activityRetention.analytics")} help={t("activityRetention.analyticsHelp")}
          disabled={disabled} save={keep(analyticsRetention)} />
      ) : null}
    </section>
  );
}
