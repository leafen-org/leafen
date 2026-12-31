import { useEffect, useState } from "react";
import { useTranslation } from "react-i18next";
import { api } from "../../api";
import type { AdministratorScheduledBackup } from "../../administratorWire.generated";
import { parseStored, personValue, storePersonValue } from "../../lib/browserStorage";
import type { Session } from "../../types";
import { X } from "@/icons/leafen";
import { onServerComputer } from "../../lib/serverComputer";
import { tellTabs } from "../../lib/followAcrossTabs";
import styles from "./BackupFailureNotice.module.css";
import { BandControls, BandWords } from "./BandWords";
import { backupTroubleOf, backupTroubleWords, scheduledBackupTopic, useScheduledBackup, type BackupSection, type BackupTrouble } from "./backupStanding";

// Which band the person last had, kept on this browser so a page opened
// again draws it from its first paint instead of a moment later, pushing the
// page down: what it says, not the backup's settings.
const BAND_KEPT = "leafen:backup-band";
type BackupBand = { kind: "off" } | BackupTrouble;

function bandOf(schedule: AdministratorScheduledBackup): BackupBand | null {
  const trouble = backupTroubleOf(schedule);
  if (trouble?.kind === "damaged" || !schedule.turnOnSuggested) return trouble;
  return { kind: "off" };
}

function keptBand(userId: string): BackupBand | null {
  const kept = parseStored(personValue(BAND_KEPT, { userId })) as BackupBand | null;
  return kept && ["off", "replication", "failing", "damaged"].includes(kept.kind) ? kept : null;
}

// How each band is marked, for what looks for it on the page.
const MARKS = {
  damaged: { "data-data-damage-notice": "" }, replication: { "data-replication-failure-notice": "" }, failing: { "data-backup-failure-notice": "" },
};

/**
 * The band at the top of the app and of the start screen for a server's
 * administrators about its scheduled backups, and about a file of its data
 * found damaged, which opens Restore and move; nobody else sees it, and the
 * backups' bands open the backup settings. While backups keep failing it says
 * so until one succeeds. While they are off on a server with data worth
 * keeping it suggests turning them on, once: dismissed, it doesn't come back
 * for any administrator. Until the server answers, the band the person last had
 * stands in; once it is known they don't administer the server, none does.
 * When what is found comes into view is the band's place's (useSteadyBand):
 * with a page, not under a pointer about to press.
 */
export function useBackupNotice(session: Session, administrator: boolean, openSettings: (section?: BackupSection) => void,
  administratorKnown: boolean) {
  const { t } = useTranslation("serverConsole");
  const schedule = useScheduledBackup(session, administrator, { afterTheStart: true });
  const [kept, setKept] = useState(() => keptBand(session.user.id));

  // What the server said is kept for the next opening; not administering it, the person keeps none.
  const read = administrator && schedule ? bandOf(schedule) : null;
  const settled = Boolean(administrator && schedule) || (administratorKnown && !administrator);
  const readText = read ? JSON.stringify(read) : null;
  useEffect(() => {
    if (!settled) return;
    storePersonValue(BAND_KEPT, readText, { userId: session.user.id });
    setKept(null);
  }, [readText, settled, session.user.id]);
  const band = settled ? read : kept;
  if (!band) return null;
  if (band.kind === "off") {
    // Where the data is now: this computer to someone on the server's
    // computer, or else the server.
    const text = t(onServerComputer() ? "schedule.offNoticeComputer" : "schedule.offNoticeServer");
    const dismiss = () => {
      // The person's other tabs let it go too.
      if (schedule) tellTabs(scheduledBackupTopic(session), { ...schedule, turnOnSuggested: false });
      setKept(null);
      storePersonValue(BAND_KEPT, null, { userId: session.user.id });
      void api.dismissScheduledBackupSuggestion(session).catch(() => undefined);
    };
    return (
      <div className={styles.suggestion} role="status" data-backup-off-notice>
        <BandWords text={text} />
        <BandControls>
          <button type="button" className={styles.suggestionAction} onClick={() => openSettings("data")}>{t("schedule.offNoticeTurnOn")}</button>
          <button type="button" className={styles.dismiss} onClick={dismiss}
            aria-label={t("schedule.offNoticeDismiss")} title={t("schedule.offNoticeDismiss")}>
            <X size="regular" aria-hidden="true" />
          </button>
        </BandControls>
      </div>
    );
  }
  const { text, open, section } = backupTroubleWords(band, t);
  return (
    <div className={styles.notice} role="status" {...MARKS[band.kind]}>
      <span className={styles.text} title={text}>{text}</span>
      <button type="button" className={styles.action} onClick={() => openSettings(section)}>{open}</button>
    </div>
  );
}
