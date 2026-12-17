import { useState } from "react";
import { useTranslation } from "react-i18next";
import { SettingSwitch } from "@/components/admin/AdministratorSettingRows";
import { userErrorText } from "@/lib/settingsErrors";
import type { Session } from "@/types";
import { setOrganizationAppSettings, type OrganizationAppSettings } from "./organizationAppsApi";
import own from "./OrganizationApps.module.css";
import { styles } from "./workspaceSettingsOverviewStyles";

/**
 * The organization's rules for its page plugins, in its settings › Page
 * plugins: its plugins reach other sites only through this server, and every
 * plugin action asks a person first (no hour of approval on the plugin's
 * screen). The server's own rules, for the workspaces outside any
 * organization, keep their words in Server admin › Apps. Its owner
 * or IT admin turns each on or off; its other admins read them. A press
 * shows the new state at once; a refusal puts it back with the reason.
 */
export function OrganizationAppPolicies({ session, organizationId, settings, canManage, onChange }: {
  session: Session;
  organizationId: string;
  settings: OrganizationAppSettings;
  canManage: boolean;
  onChange(settings: OrganizationAppSettings): void;
}) {
  const { t } = useTranslation(["workspaceSettingsDialog", "serverConsole"]);
  const [pressed, setPressed] = useState<Partial<OrganizationAppSettings> | null>(null);
  const [error, setError] = useState("");
  async function toggle(change: Partial<OrganizationAppSettings>) {
    setPressed(change);
    setError("");
    try {
      onChange(await setOrganizationAppSettings(session, organizationId, change));
    } catch (failure) {
      setError(userErrorText(failure, t("organizationApps.changeFailed")));
    } finally {
      setPressed(null);
    }
  }
  const shown = { ...settings, ...pressed };
  const disabled = !canManage || pressed !== null;
  return (
    <section className={styles.section} aria-label={t("organizationApps.policiesTitle")} data-organization-app-policies>
      <div className={styles.sectionTitle}>{t("organizationApps.policiesTitle")}</div>
      <SettingSwitch title={t("organizationApps.strictTitle")} description={t("organizationApps.strictBody")} on={shown.strict}
        disabled={disabled} onChange={(strict) => void toggle({ strict })} data-organization-app-strict={shown.strict ? "true" : "false"} />
      <SettingSwitch title={t("organizationApps.oversightTitle")} description={t("organizationApps.oversightBody")} on={shown.overseen}
        disabled={disabled} onChange={(overseen) => void toggle({ overseen })} data-organization-app-oversight={shown.overseen ? "true" : "false"} />
      {error ? <p className={own.error} role="alert">{error}</p> : null}
    </section>
  );
}
