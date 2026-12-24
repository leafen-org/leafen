import { useState } from "react";
import { useTranslation } from "react-i18next";
import { announceAppsChanged, keepAppsList, keptAppsList, useAppsListReading } from "@/lib/appsChangedEvents";
import type { Session } from "@/types";
import { SettingSwitch } from "./AdministratorSettingRows";
import { readServerPlatformApps, SERVER_PLATFORM_APPS as LIST, setPlatformOutsideClosed, type PlatformOverview } from "./platformAppsApi";
import { platformRefusalText } from "./platformRefusals";

/**
 * The switch that shuts every app's ways out of Leafen at once, among the
 * server's rules for apps: what is open ends as it turns on, and what each app
 * was let stays for when it is off again. A press shows at once; the server
 * decides, and a refusal puts the switch back with the reason. A server
 * without the platform, or without the switch, has no such rule.
 */
export function PlatformOutsidePolicy({ session, disabled }: { session: Session; disabled: boolean }) {
  const { t } = useTranslation("serverConsole");
  const [overview, setOverview] = useState<PlatformOverview | null | undefined>(() => keptAppsList<PlatformOverview | null>(session, LIST));
  const [pressed, setPressed] = useState<boolean | null>(null);
  const [error, setError] = useState("");
  useAppsListReading<PlatformOverview | null>(session, LIST, readServerPlatformApps, setOverview);
  if (overview?.outsideClosed === undefined) return null;

  async function shut(closed: boolean) {
    setPressed(closed);
    setError("");
    try {
      await setPlatformOutsideClosed(session, closed);
      const list = keptAppsList<PlatformOverview | null>(session, LIST) ?? overview;
      if (list) keepAppsList(session, LIST, { ...list, outsideClosed: closed });
      announceAppsChanged();
    } catch (failure) {
      setError(platformRefusalText(failure, t, t("apps.changeFailed")));
    } finally {
      setPressed(null);
    }
  }

  return (
    <SettingSwitch title={t("apps.platform.outsideClosedTitle")} description={<>{t("apps.platform.outsideClosedNote")}{error ? <><br /><span role="alert">{error}</span></> : null}</>}
      on={pressed ?? overview.outsideClosed} disabled={disabled || pressed !== null} onChange={(on) => void shut(on)}
      control={{ "data-platform-outside-closed": "" }} />
  );
}
