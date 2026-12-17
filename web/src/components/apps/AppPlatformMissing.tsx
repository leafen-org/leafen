import { useTranslation } from "react-i18next";
import styles from "./AppUnavailable.module.css";

// Where apps would be on a server whose build leaves the app platform out:
// the Mac App Store edition's apps come with the app downloaded from Leafen.

/** Why apps aren't here. */
export function AppPlatformMissingNotice({ missing, compact = false }: {
  missing: "store";
  compact?: boolean;
}) {
  const { t } = useTranslation("common");
  return (
    <div className={compact ? styles.compact : styles.notice} data-app-platform-missing={missing}>
      <span>{t("appHost.platformMissing.store")}</span>
    </div>
  );
}
