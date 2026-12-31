import { useCallback, useState } from "react";
import { useTranslation } from "react-i18next";
import { requestSettingsWindow } from "@/components/settings/settingsWindowRequest";
import { useServerAdministratorKnown } from "@/lib/serverAdministrator";
import type { Session } from "@/types";
import { backupTroubleOf, backupTroubleWords, useScheduledBackup, type BackupSection, type BackupTrouble } from "./backupStanding";
import styles from "./BackupLine.module.css";

/** What the line says: nothing (null), that backups are off, or what is wrong with them; undefined until it is known. */
export type BackupLineSays = { kind: "off" } | BackupTrouble | null | undefined;

/**
 * While the server's scheduled backups are off or keep failing, a line that
 * says so where a lot comes in or its administrator looks — the server's
 * settings and the start of an import — with the way to put it right,
 * gone once it is (2026-11-16: a server holding a company's pages and files ran
 * with them off; the band over every page waits a week, BackupFailureNotice.
 * 2026-12-30: one whose backups had failed again and again said so over the
 * pages alone). Only an administrator sees it: only they set backups, and the
 * schedule is theirs to read. Its button opens the server's settings at the
 * backups, or the section beside it in the settings (onOpen).
 */
export function BackupLine({ session, place, onOpen, says: given }: {
  session: Session;
  /** Where it shows: the server's settings, or the start of an import. */
  place: "settings" | "import";
  onOpen?: (section: BackupSection) => void;
  /** What it says, read by the screen it is on (useBackupLine); read here when left out. */
  says?: BackupLineSays;
}) {
  const { t } = useTranslation("serverConsole");
  const read = useBackupLine(session, given === undefined);
  const says = given === undefined ? read : given;
  if (!says) return null;
  const open = onOpen ?? ((section: BackupSection) => requestSettingsWindow({
    section: `server-${section}`, ...(section === "data" ? { part: "scheduled-backup" } : {}),
  }));
  if (says.kind === "off") {
    return (
      <div className={place === "settings" ? `${styles.line} ${styles.overSections}` : styles.line} role="status" data-backup-line="off">
        <span className={styles.text}>{t(place === "import" ? "backupOff.import" : "backupOff.settings")}</span>
        <button type="button" className={styles.action} onClick={() => open("data")} data-backup-line-open>{t("backupOff.turnOn")}</button>
      </div>
    );
  }
  const { text, open: opens, section } = backupTroubleWords(says, t);
  return (
    <div className={place === "settings" ? `${styles.trouble} ${styles.overSections}` : styles.trouble} role="status" data-backup-line={says.kind}>
      <span className={styles.text}>{text}</span>
      <button type="button" className={styles.troubleAction} onClick={() => open(section)} data-backup-line-open>{opens}</button>
    </div>
  );
}

/**
 * What the line above says: undefined until it is known, null for an account
 * that doesn't administer the server, for a schedule it couldn't read and
 * while nothing is wrong. A screen that draws its start at once with the line
 * (the Notion window's) waits for it, so nothing moves under the pointer once
 * it shows.
 */
export function useBackupLine(session: Session, ask = true): BackupLineSays {
  const administrator = useServerAdministratorKnown(session, ask);
  const [unread, setUnread] = useState(false);
  const schedule = useScheduledBackup(session, ask && administrator === true, { unread: useCallback(() => setUnread(true), []) });
  if (administrator === false) return null;
  if (!schedule) return unread ? null : undefined;
  const trouble = backupTroubleOf(schedule);
  if (trouble) return trouble;
  // A standby's backups are its primary's, which it follows.
  return !schedule.enabled && !schedule.setByEnvironment && schedule.standby.role !== "standby" ? { kind: "off" } : null;
}
