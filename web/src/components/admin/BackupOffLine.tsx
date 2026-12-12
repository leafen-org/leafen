import { useEffect, useState } from "react";
import { useTranslation } from "react-i18next";
import { api } from "@/api";
import { requestSettingsWindow } from "@/components/settings/settingsWindowRequest";
import { readServerAdministrator } from "@/lib/serverAdministrator";
import { onWindowReturn } from "@/lib/windowReturn";
import type { Session } from "@/types";
import { onScheduledBackupSaved } from "./BackupFailureNotice";
import styles from "./BackupOffLine.module.css";

/**
 * While the server's scheduled backups are off, a line that says so where a
 * lot comes in or its administrator looks — the server's settings and the
 * start of a Notion import — with the way to turn them on, gone once they
 * are on (2026-11-16: a server holding a company's pages and files ran with
 * them off; the band over every page waits a week, BackupFailureNotice).
 * Only an administrator sees it: only they turn backups on, and the schedule
 * is theirs to read. Its "백업 켜기" opens Settings → Server → Backups at the
 * schedule, or the section beside it in the settings (onTurnOn).
 */
export function BackupOffLine({ session, place, onTurnOn, off: given }: {
  session: Session;
  /** Where it shows: the server's settings, or the start of an import. */
  place: "settings" | "import";
  onTurnOn?: () => void;
  /** Whether they are off, read by the screen it is on (useScheduledBackupOff); read here when left out. */
  off?: boolean | null;
}) {
  const { t } = useTranslation("serverConsole");
  const read = useScheduledBackupOff(session, given === undefined);
  const off = given === undefined ? read : given;
  if (!off) return null;
  const turnOn = onTurnOn ?? (() => requestSettingsWindow({ section: "server-data", part: "scheduled-backup" }));
  const text = t(place === "import" ? "backupOff.import" : "backupOff.settings");
  return (
    <div className={styles.line} role="status" data-backup-off-line={place}>
      <span className={styles.text}>{text}</span>
      <button type="button" className={styles.action} onClick={turnOn} data-backup-off-turn-on>{t("backupOff.turnOn")}</button>
    </div>
  );
}

/**
 * Whether the server's scheduled backups are off, for the line above: null
 * until it is known, false for an account that doesn't administer the
 * server or a schedule it couldn't read; read again as the schedule is saved
 * and the window comes back. A screen that draws its start at once with the
 * line (the Notion window's) waits for it, so nothing moves under the
 * pointer once it shows.
 */
export function useScheduledBackupOff(session: Session, ask = true): boolean | null {
  const [off, setOff] = useState<boolean | null>(null);
  useEffect(() => {
    if (!ask) return undefined;
    const controller = new AbortController();
    const read = () => {
      void readServerAdministrator(session).then((administrator) => {
        if (controller.signal.aborted) return;
        if (!administrator) {
          setOff(false);
          return;
        }
        void api.scheduledBackup(session, controller.signal).then(({ schedule }) => {
          // A standby's backups are its primary's, which it follows.
          setOff(!schedule.enabled && !schedule.setByEnvironment && schedule.standby.role !== "standby");
        }, () => {
          if (!controller.signal.aborted) setOff((current) => current ?? false);
        });
      });
    };
    read();
    const stopSaved = onScheduledBackupSaved(read);
    const stopReturn = onWindowReturn(read);
    return () => {
      controller.abort();
      stopSaved();
      stopReturn();
    };
  }, [ask, session]);
  return off;
}
