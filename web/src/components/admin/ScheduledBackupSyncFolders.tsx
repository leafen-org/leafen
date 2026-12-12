import { useTranslation } from "react-i18next";
import { SYNC_SERVICE_NAMES, syncFolderPlace } from "../../lib/deviceFolder";
import { useServerFolders } from "@/lib/serverFolders";
import type { Session } from "../../types";
import settingsStyles from "./AdministratorSettingsPage.module.css";
import styles from "./ScheduledBackupSyncFolders.module.css";
import { ownWords } from "@/lib/textDirection";

/**
 * The cloud drives' folders the desktop app found on the computer its own
 * server runs on, first among the places for backups: picking one backs up
 * there every day, keeping the last seven, at once. Each is named by where
 * its drive keeps the backups, its path on that computer only its tip
 * (syncFolderPlace). They show in the app and in a browser the app opened on
 * that computer (serverFolders.ts); nothing shows in another browser, on a
 * phone or when none is found.
 */
export function ScheduledBackupSyncFolders({ session, current, busy, onPick }: {
  session: Session;
  /** The folder backups go to now, or "" while they are off. */
  current: string;
  busy: boolean;
  onPick: (path: string) => void;
}) {
  const { t } = useTranslation("serverConsole");
  const { folders } = useServerFolders(session);

  if (!folders.length) return null;
  return (
    <div className={styles.syncFolders} data-scheduled-backup-sync-folders>
      <span className={styles.title}>{t("schedule.syncFolders")}</span>
      <ul className={styles.list}>
        {folders.map((folder) => (
          <li key={folder.path} className={styles.folder} data-sync-folder={folder.service}>
            <span className={styles.names}>
              <span className={styles.service}>
                {SYNC_SERVICE_NAMES[folder.service]}
                {folder.account ? <span className={styles.account}> · {folder.account}</span> : null}
              </span>
              <span className={styles.path} title={folder.path} {...ownWords("ltr")}>{syncFolderPlace(folder)}</span>
            </span>
            {folder.path === current ? (
              <span className={styles.inUse}>{t("schedule.syncFolderInUse")}</span>
            ) : (
              <button type="button" className={settingsStyles.secondaryButton} disabled={busy} onClick={() => onPick(folder.path)}>
                {t("schedule.syncFolderUse")}
              </button>
            )}
          </li>
        ))}
      </ul>
      <p className={styles.help}>{t("schedule.syncFoldersHelp")}</p>
    </div>
  );
}
