import { Fragment } from "react";
import { useTranslation } from "react-i18next";
import type { AdministratorScheduledBackupSnapshot as Snapshot } from "../../administratorWire.generated";
import { backupSnapshotTime } from "@/lib/backupSnapshotTime";
import { displayDateTime } from "@/lib/displayDate";
import { formatFileSize } from "../database/files";
import styles from "./AdministratorSettingsPage.module.css";
import dataStyles from "./AdministratorDataManagement.module.css";
import listStyles from "./BackupSnapshotList.module.css";

/**
 * The backups a restore can choose from: this server's, then, each apart
 * under a line that says so, the ones another copy of this server made in the
 * same place — the server a copy restored to try its backups out came from,
 * or such a copy — and the ones another server did (as their writer names
 * them). Restoring one of those replaces this server's content with the
 * other's, so it never reads as one of this server's own.
 */
export function BackupSnapshotList({ snapshots, locked, onChoose }: {
  snapshots: readonly Snapshot[];
  /** While a restore runs or waits, no other is chosen. */
  locked: boolean;
  onChoose: (snapshot: Snapshot) => void;
}) {
  const { t } = useTranslation("serverConsole");
  const own = snapshots.filter((snapshot) => !snapshot.otherServer);
  const others = [
    { key: "otherCopies", list: snapshots.filter((snapshot) => snapshot.otherServer && snapshot.otherCopy) },
    { key: "otherServers", list: snapshots.filter((snapshot) => snapshot.otherServer && !snapshot.otherCopy) },
  ].filter(({ list }) => list.length > 0);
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
      {others.map(({ key, list }, index) => {
        const copies = key === "otherCopies";
        return (
          <Fragment key={key}>
            <p className={`${styles.settingNote} ${own.length > 0 || index > 0 ? listStyles.othersApart : listStyles.othersFirst}`}
              role="note" data-backup-restore-other-servers={copies ? undefined : list.length} data-backup-restore-other-copies={copies ? list.length : undefined}>
              {t(`restore.${key}`, { count: list.length })}
            </p>
            <ul className={dataStyles.summary} data-backup-restore-list data-backup-restore-other-server={copies ? undefined : ""}
              data-backup-restore-other-copy={copies ? "" : undefined}>{rows(list)}</ul>
          </Fragment>
        );
      })}
    </>
  );
}

type Named = { name: string; createdAt?: string };

// Its list says when it was made; one still locked, its name.
const timeOf = ({ name, createdAt }: Named) => (createdAt ? displayDateTime(createdAt) || createdAt : backupSnapshotTime(name) || name);

// A snapshot reads as the time it was taken, with its name when another
// reads the same (as when a backup starts and "지금 백업" follows).
export function backupSnapshotLabel(snapshot: Named, all: readonly Named[]) {
  const time = timeOf(snapshot);
  const twin = time !== snapshot.name && all.some((other) => other.name !== snapshot.name && timeOf(other) === time);
  return twin ? `${time} (${snapshot.name})` : time;
}
