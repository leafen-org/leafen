import { useEffect, useState } from "react";
import { api } from "../../api";
import type { AdministratorScheduledBackup } from "../../administratorWire.generated";
import { joinSentences, listed } from "@/lib/sentenceGap";
import { followAcrossTabs, tellTabs } from "../../lib/followAcrossTabs";
import { onServerSettingsChanged } from "../../lib/serverSettingsEvents";
import { afterStart } from "../../lib/startSettled";
import { onWindowReturn } from "../../lib/windowReturn";
import type { Session } from "../../types";
import { replicationFailureText, scheduledBackupFailureText } from "./scheduledBackupFailure";

// How the server's backups stand, for every place that tells its
// administrators of them: the band over the pages and over the start screen
// (BackupFailureNotice) and the line in the server's settings and at the start
// of an import (BackupLine). What is wrong, its words and where it is put
// right are decided here once; a place only draws it.

type Translate = (key: string, options?: Record<string, unknown>) => string;

// From the second failure in a row, as the mail to administrators.
const NOTICE_FAILURES = 2;
const CHECK_EVERY_MS = 10 * 60_000;
// While something is told as failing it is read again often, so it goes within
// seconds of the backup or replica working again (2026-11-07: replication
// went on by itself once its folder was back, but the band kept asking for a
// restart until the next ten-minute read).
const CHECK_SHOWN_EVERY_MS = 10_000;
// The backup settings say when they saved, so what is told follows at once.
const SCHEDULE_SAVED_EVENT = "leafen:scheduled-backup-saved";

/** Tells the places above the backup schedule changed. */
export function announceScheduledBackupSaved() {
  window.dispatchEvent(new Event(SCHEDULE_SAVED_EVENT));
}

/** What is wrong with the server's backups or data. */
export type BackupTrouble = { kind: "replication"; errorCode: string; target: string }
  | { kind: "failing"; count: number; errorCode: string; target: string } | { kind: "damaged"; files: string[] };

/** The worst thing wrong now, or null. */
export function backupTroubleOf(schedule: AdministratorScheduledBackup): BackupTrouble | null {
  // A file of the data found damaged comes first: what is in its damaged part fails until it is put back.
  if (schedule.damagedFiles?.length) return { kind: "damaged", files: schedule.damagedFiles.map((damaged) => damaged.file) };
  if (!schedule.enabled) return null;
  // Changes that stopped reaching the continuous replica, past a minute.
  if (schedule.replication?.state === "failing") {
    return { kind: "replication", errorCode: schedule.replication.errorCode, target: schedule.target };
  }
  if (schedule.failureCount < NOTICE_FAILURES) return null;
  return { kind: "failing", count: schedule.failureCount, errorCode: schedule.lastErrorCode, target: schedule.target };
}

/** The section of the server's settings that puts it right, as the server management page names it after "server-". */
export type BackupSection = "data" | "standby" | "restore";

/** What is wrong in words, its button's, and the section the button opens. */
export function backupTroubleWords(trouble: BackupTrouble, t: Translate): { text: string; open: string; section: BackupSection } {
  switch (trouble.kind) {
    case "damaged":
      return { text: t("damage.notice", { files: listed(trouble.files) }), open: t("damage.open"), section: "restore" };
    case "replication":
      return {
        text: joinSentences([t("replication.notice"), replicationFailureText(trouble.errorCode, trouble.target, t)]),
        open: t("schedule.noticeOpen"), section: "standby",
      };
    case "failing":
      return {
        text: joinSentences([t("schedule.notice", { count: trouble.count }), scheduledBackupFailureText(trouble.errorCode, trouble.target, t)]),
        open: t("schedule.noticeOpen"), section: "data",
      };
  }
}

/** The topic the person's tabs tell each other the schedule under. */
export const scheduledBackupTopic = (session: Session) => `scheduled-backup:${session.user.id}`;

/**
 * The server's backup schedule as it stands, for an administrator of the
 * server; null until it is read, and for anyone else, whose it isn't to read.
 * One of the person's tabs in sight asks for all of them, which hear its
 * answer, and a tab behind asks nothing (followAcrossTabs; 2026-11-13: every
 * tab, hidden ones too, asked). It is read again as the server says its
 * settings changed, as they are saved here and as the person comes back.
 * `afterTheStart`: the first read waits for the page's start to settle
 * (startSettled.ts), as what stands over a page does: asked at once, it went
 * out beside the open page's own reads and shared the server with them.
 * `unread` hears a read that failed.
 */
export function useScheduledBackup(session: Session, administrator: boolean, { afterTheStart = false, unread }: {
  afterTheStart?: boolean;
  unread?: () => void;
} = {}): AdministratorScheduledBackup | null {
  const [schedule, setSchedule] = useState<AdministratorScheduledBackup | null>(null);
  const trouble = schedule ? backupTroubleOf(schedule) : null;
  const failing = trouble?.kind === "failing" || trouble?.kind === "replication";
  useEffect(() => {
    if (!administrator) {
      setSchedule(null);
      return undefined;
    }
    const controller = new AbortController();
    const topic = scheduledBackupTopic(session);
    const read = () => api.scheduledBackup(session, controller.signal).then((result) => tellTabs(topic, result.schedule), (cause) => {
      if (!controller.signal.aborted) unread?.();
      throw cause;
    });
    const check = () => { void read().catch(() => undefined); };
    let stop = () => {};
    // What stands over a page may start from what another tab was told; a line in a screen just opened reads it anew.
    const follow = () => {
      if (controller.signal.aborted) return;
      stop = followAcrossTabs(topic, failing ? CHECK_SHOWN_EVERY_MS : CHECK_EVERY_MS, read, (value) => {
        if (value && typeof value === "object") setSchedule(value as AdministratorScheduledBackup);
      }, { now: afterTheStart });
    };
    if (afterTheStart) afterStart(follow);
    else {
      follow();
      check();
    }
    const stopReturn = onWindowReturn(check);
    // A replica's state moving, a backup failing again or working again,
    // reaches the administrators' screens at once (lib/serverSettingsEvents.ts),
    // so it is known then (2026-12-06: the band waited for its ten-minute read).
    const stopServer = onServerSettingsChanged(check);
    window.addEventListener(SCHEDULE_SAVED_EVENT, check);
    return () => {
      controller.abort();
      stop();
      stopReturn();
      stopServer();
      window.removeEventListener(SCHEDULE_SAVED_EVENT, check);
    };
    // `unread` is the caller's own setter, the same as it draws again.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [administrator, afterTheStart, failing, session]);
  return schedule;
}
