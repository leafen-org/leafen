import { useTranslation } from "react-i18next";
import type { AdministratorSettings } from "@/administratorWire.generated";
import styles from "./BackupFailureNotice.module.css";
import { BandWords } from "./BandWords";

/**
 * A security release the server's daily check found, told to its
 * administrators in the band over the app: only a
 * security one; an ordinary new version stays in 설정 › 서버 › 업데이트. As the
 * backup band, it comes in with a page, not under a pointer about to press
 * (useSteadyBand). A server the desktop app runs, seen from elsewhere, is
 * updated by updating that app, and the band says so; in the app itself the
 * app's own band says it (useAppUpdateNotice).
 */
export function useSecurityUpdateNotice(settings: AdministratorSettings | null, openUpdates: () => void) {
  const { t } = useTranslation("serverConsole");
  const shown = settings?.updates.newer && settings.updates.security ? settings.updates.latestVersion || "" : null;
  if (shown === null) return null;
  const text = t(settings?.updates.upgradeRuns === "app" ? "updates.securityBandApp" : "updates.securityBand", { version: shown });
  return (
    <div className={styles.suggestion} role="status" data-security-update-notice>
      <BandWords text={text} />
      <button type="button" className={styles.suggestionAction} onClick={openUpdates}>{t("updates.securityBandOpen")}</button>
    </div>
  );
}
