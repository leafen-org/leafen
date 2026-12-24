import { useTranslation } from "react-i18next";
import styles from "./AppHost.module.css";

/** Why Leafen stopped an app's frame: it flooded Leafen with calls, or went on taking the keys typed in a window of Leafen's over it. */
export type AppFrameStop = "flooded" | "tookKeys";

/** In place of an app's frame Leafen stopped. */
export function AppFrameStopped({ why, onReopen }: { why: AppFrameStop; onReopen: () => void }) {
  const { t } = useTranslation("common");
  return (
    <div className={styles.stopped} role="alert" data-app-frame-stopped>
      <p>{t(`appHost.${why}`)}</p>
      <button type="button" className={styles.reopen} onClick={onReopen} data-app-frame-reopen>{t("appHost.reopen")}</button>
    </div>
  );
}
