import { useTranslation } from "react-i18next";
import type { AdministratorScheduledBackupSnapshot as Snapshot } from "../../administratorWire.generated";
import { displayDateTime } from "@/lib/displayDate";
import { formatFileSize } from "../database/files";
import styles from "./AdministratorSettingsPage.module.css";
import dataStyles from "./AdministratorDataManagement.module.css";
import listStyles from "./BackupSnapshotList.module.css";

/**
 * The backups a restore can choose from: this server's, then, apart under a
 * line that says so, the ones another server made in the same place (as
 * their writer names them) — restoring one of those replaces this server's
 * content with that server's, so it never reads as one of this server's own.
 */
export function BackupSnapshotList({ snapshots, locked, onChoose }: {
  snapshots: readonly Snapshot[];
  /** While a restore runs or waits, no other is chosen. */
  locked: boolean;
  onChoose: (snapshot: Snapshot) => void;
}) {
  const { t } = useTranslation("serverConsole");
  const own = snapshots.filter((snapshot) => !snapshot.otherServer);
  const others = snapshots.filter((snapshot) => snapshot.otherServer);
  const rows = (list: readonly Snapshot[]) => list.map((snapshot) => (
    <li key={snapshot.name} className={dataStyles.summaryRow}>
      <span>
        {backupSnapshotLabel(snapshot, snapshots)}
        {` · ${snapshot.readable ? formatFileSize(snapshot.bytes) : t(snapshot.damaged ? "restore.damaged" : "restore.unreadable")}`}
      </span>
      <button type="button" className={styles.secondaryButton} disabled={locked || !snapshot.readable}
        onClick={() => onChoose(snapshot)} data-backup-restore-choose={snapshot.name}>
        {t("restore.choose")}
      </button>
    </li>
  ));
  return (
    <>
      {own.length > 0 ? <ul className={dataStyles.summary} data-backup-restore-list>{rows(own)}</ul> : null}
      {others.length > 0 ? (
        <>
          <p className={`${styles.settingNote} ${own.length > 0 ? listStyles.othersApart : listStyles.othersFirst}`}
            role="note" data-backup-restore-other-servers={others.length}>
            {t("restore.otherServers", { count: others.length })}
          </p>
          <ul className={dataStyles.summary} data-backup-restore-list data-backup-restore-other-server>{rows(others)}</ul>
        </>
      ) : null}
    </>
  );
}

// A snapshot reads as the time it was taken, with its name when another
// was taken in the same second (as when a backup starts and "지금 백업" follows).
export function backupSnapshotLabel(snapshot: { name: string; createdAt?: string }, all: readonly { name: string; createdAt?: string }[]) {
  if (!snapshot.createdAt) return snapshot.name;
  const time = displayDateTime(snapshot.createdAt) || snapshot.createdAt;
  const twin = all.some((other) => other.name !== snapshot.name && other.createdAt
    && (displayDateTime(other.createdAt) || other.createdAt) === time);
  return twin ? `${time} (${snapshot.name})` : time;
}
