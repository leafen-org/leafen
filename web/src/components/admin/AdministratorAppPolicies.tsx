import { useTranslation } from "react-i18next";
import type { AppPlatformSettings, AppTenancy } from "@/appPlatformWire.generated";
import { appPlatformBounds } from "@/appPlatformWire.generated";
import { AppSelect } from "@/components/AppSelect";
import { formatFileSize } from "@/components/database/files";
import type { Session } from "@/types";
import { AppOversightSettings } from "./AppOversightSettings";
import { AppStrictTenancies } from "./AppStrictTenancies";
import { SettingRow, SettingSwitch } from "./AdministratorSettingRows";
import { PlatformGuestLinksPolicy } from "./PlatformGuestLinksPolicy";
import { PlatformMailPolicy } from "./PlatformMailPolicy";
import { PlatformOutsidePolicy } from "./PlatformOutsidePolicy";
import pageStyles from "./AdministratorSettingsPage.module.css";
import styles from "./AdministratorApps.module.css";

// The sizes an administrator may hold app packages to, the largest being the
// most Leafen takes.
const PACKAGE_LIMITS = [32 << 20, 256 << 20, 1 << 30, appPlatformBounds.packageMaxBytes];

/**
 * The server's rules for its apps, under Installed's list: whether the new
 * versions of those from Leafen's list come by themselves, strict mode (every
 * app's outside calls through the relay), every app's ways out shut at once
 * (PlatformOutsidePolicy) and oversight for the workspaces
 * outside any organization, apps on the start screen, every app's invite
 * links blocked (PlatformGuestLinksPolicy), the mail they send and whom to
 * ask (PlatformMailPolicy), apps with no signature and the
 * largest package. Each switch or choice saves as it
 * turns (saveSettings). Who installs apps isn't one of them: the server's
 * administrators install every app and choose who uses it.
 */
export function AdministratorAppPolicies({ session, settings, tenancies, busy, loading, hidden, saveSettings, setTenancies }: {
  session: Session;
  settings: AppPlatformSettings;
  tenancies: AppTenancy[];
  busy: boolean;
  loading: boolean;
  /** Kept out of sight while the list hasn't been read: its switches are that read's. */
  hidden: boolean;
  saveSettings(next: AppPlatformSettings): void;
  setTenancies(next: AppTenancy[]): void;
}) {
  const { t } = useTranslation("serverConsole");
  // Strict mode and oversight here are the workspaces' outside any organization; each organization sets its own.
  const serverTenancy = tenancies.filter((tenancy) => tenancy.key === "server");
  return (
  <div className={styles.policies} data-app-policies style={hidden ? { display: "none" } : undefined}>
    <div className={pageStyles.sectionTitle}>{t("apps.policiesTitle")}</div>
    {/* One thing to a row, switches that save as they turn, as 설정's rows (2026-11-05: checkbox groups). */}
    <div className={pageStyles.settingRows}>
      <SettingSwitch title={t("apps.autoUpdate.title")} description={t("apps.autoUpdate.body")} on={!settings.autoUpdateOff} disabled={busy || loading}
        onChange={(on) => void saveSettings({ ...settings, autoUpdateOff: !on })} data-app-auto-update={settings.autoUpdateOff ? "false" : "true"} />
      <SettingSwitch title={t("apps.strict.title")} description={t("apps.strict.body")} on={settings.strictNetwork} disabled={busy || loading}
        onChange={(on) => void saveSettings({ ...settings, strictNetwork: on })} data-app-strict={settings.strictNetwork ? "true" : "false"} />
      {settings.strictNetwork ? null : (
        <AppStrictTenancies session={session} tenancies={tenancies.length > 1 ? serverTenancy : []} disabled={busy || loading} onChange={setTenancies} />
      )}
      <PlatformOutsidePolicy session={session} disabled={busy || loading} />
      <SettingSwitch title={t("apps.homeScreen.title")} description={t("apps.homeScreen.body")} on={!settings.homeScreenAppsOff} disabled={busy || loading}
        onChange={(on) => void saveSettings({ ...settings, homeScreenAppsOff: !on })} data-app-home-screen={settings.homeScreenAppsOff ? "false" : "true"} />
      <PlatformGuestLinksPolicy session={session} disabled={busy || loading} />
      <PlatformMailPolicy session={session} disabled={busy || loading} />
      <AppOversightSettings session={session} tenancies={serverTenancy} disabled={busy || loading} onChange={setTenancies} />
      <SettingSwitch title={t("apps.unsigned.title")} description={t("apps.unsigned.body")} on={!settings.unsignedAppsOff} disabled={busy || loading}
        onChange={(on) => void saveSettings({ ...settings, unsignedAppsOff: !on })} data-app-unsigned={settings.unsignedAppsOff ? "false" : "true"} />
      <SettingRow title={t("apps.packageLimit.title")}>
        <AppSelect aria-label={t("apps.packageLimit.title")} value={settings.maxPackageBytes || appPlatformBounds.packageMaxBytes} disabled={busy || loading} data-app-package-limit
          look="setting"
          onChange={(event) => {
            const bytes = Number(event.target.value);
            void saveSettings({ ...settings, maxPackageBytes: bytes === appPlatformBounds.packageMaxBytes ? 0 : bytes });
          }}>
          {[...new Set([...PACKAGE_LIMITS, settings.maxPackageBytes || appPlatformBounds.packageMaxBytes])].sort((a, b) => a - b).map((bytes) => (
            <option key={bytes} value={bytes}>{formatFileSize(bytes)}</option>
          ))}
        </AppSelect>
      </SettingRow>
    </div>
  </div>
  );
}
