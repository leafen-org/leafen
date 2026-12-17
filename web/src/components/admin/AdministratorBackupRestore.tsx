import { useEffect, useId, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { useTranslation } from "react-i18next";
import { api } from "../../api";
import {
  type AdministratorBackupProgress as Progress,
  type AdministratorReplica as Replica,
  type AdministratorScheduledBackup as Schedule,
  type AdministratorScheduledBackupSnapshot as Snapshot,
} from "../../administratorWire.generated";
import { LeafenApiError } from "../../apiTransport";
import dialogStyles from "../WorkspaceCreateDialog.module.css";
import { styles as settingsStyles } from "../account/accountSettingsStyles";
import { displayDateTime } from "@/lib/displayDate";
import { Backdrop, useOverlayLayer } from "../../lib/overlayLayer";
import { canRestartPackagedServer, restartPackagedServer } from "../../lib/packagedServerRestart";
import { awaitRestoredServer, stopAwaitingRestoredServer } from "@/lib/restoredPlace";
import { focusWhenFree } from "@/lib/focusThroughWaits";
import type { Session } from "../../types";
import styles from "./AdministratorSettingsPage.module.css";
import dataStyles from "./AdministratorDataManagement.module.css";
import { BackupOpener } from "./BackupProtection";
import { ReadFailed } from "../ReadFailed";
import { BackupFolderRestoreCommand, type RestoreWay } from "./BackupRestoreCommand";
import { BackupProgressLine } from "./BackupProgress";
import { BackupSnapshotList, backupSnapshotLabel } from "./BackupSnapshotList";
import { ServiceDataRestore, useServiceDataName, useServiceRestoreBack } from "./ServiceDataRestore";
import { SettingRow } from "./AdministratorSettingRows";
import { listMessage, restoreMessage } from "./backupRestoreMessages";
import { backupFailureDetails, backupRefusalDetails } from "./scheduledBackupFailure";

// While a backup is put together, its window looks at how far it has got this often.
const PROGRESS_POLL_MS = 1500;

type Ask = { kind: "restore"; snapshot: Snapshot } | { kind: "undo" } | { kind: "replica"; label: string }
  | { kind: "service"; service: string; named: string; snapshot: Snapshot };

/**
 * Restoring the server from one of its folder backups: the backup replaces
 * what the server holds now, and what it
 * held stays aside so the restore can be undone for a week or until the next
 * backup. The server starts itself again where it can; an app's own server
 * restores when it is next started — "지금 다시 시작" here, in the phone
 * app's window or a browser alike, or the app opened again.
 */
export function AdministratorBackupRestore({ session, schedule, onSchedule, onOpenBackups }: {
  session: Session;
  schedule: Schedule;
  onSchedule: (schedule: Schedule) => void;
  /** With no place for backups yet, where they are turned on. */
  onOpenBackups?: () => void;
}) {
  const { t } = useTranslation("serverConsole");
  const [snapshots, setSnapshots] = useState<Snapshot[] | null>(null);
  const [replica, setReplica] = useState<Replica | null>(null);
  const [ask, setAsk] = useState<Ask | null>(null);
  const [busy, setBusy] = useState(false);
  const [restarting, setRestarting] = useState(false);
  const [serviceBack, setServiceBack] = useState(false);
  const serviceName = useServiceDataName(session, schedule.services);
  useServiceRestoreBack(session, serviceBack, (next) => {
    setServiceBack(false);
    setRestarting(false);
    setBusy(false);
    onSchedule(next);
  });
  const [error, setError] = useState("");
  // A stopped restore's reason in the place's own words, under why it stopped.
  const [errorReason, setErrorReason] = useState("");
  // A failed read of the list, said where it shows with a way to read again.
  const [readFailed, setReadFailed] = useState("");
  // Opening the backups with their code or password reads the list again.
  const [opened, setOpened] = useState(0);
  const mounted = useRef(true);
  // Where the server runs, for the command that restores without this screen.
  const [way, setWay] = useState<RestoreWay | null>(null);
  // A confirmation from here that leaves a restore waiting for the app to
  // start its server again gives the focus to that next step, "지금 다시 시작":
  // the backup's button it came from stays locked by it (2026-11-21: the
  // focus went to another section's code field, and a phone's keyboard came
  // up). Elsewhere it stays near the locked button (focusThroughWaits.ts).
  const nextStepRef = useRef<HTMLDivElement>(null);
  const [stepOwed, setStepOwed] = useState(false);
  useEffect(() => {
    if (!stepOwed) return;
    // Once drawn: the schedule the answer gave may come in a later turn.
    const step = nextStepRef.current?.querySelector<HTMLElement>("[data-backup-restore-restart-now]:not(:disabled)");
    if (!step) return;
    setStepOwed(false);
    const active = document.activeElement;
    if (!active || active === document.body || active.matches(":disabled")) focusWhenFree(step);
  }, [stepOwed, schedule.restorePending, busy]);
  // A restore is put together apart from its request (backup_restore_background.go):
  // one that answered with its progress, or one going as this opens, is followed
  // until it is together — then the restart or the next step, as an answer
  // brings — or stops, with why (2026-11-22: a large one was cut off when the
  // screen gave up on its answer after 30 seconds).
  const [following, setFollowing] = useState(false);
  const followingRef = useRef(following);
  followingRef.current = following;
  const followed = following || schedule.progress?.kind === "restore";
  const working = busy || followed;
  // Asked here, it shows from the start, while the request still waits.
  const watching = followed || (busy && ask !== null && ask.kind !== "undo");
  const onScheduleRef = useRef(onSchedule);
  onScheduleRef.current = onSchedule;
  useEffect(() => {
    if (!watching) return undefined;
    const controller = new AbortController();
    let timer = 0;
    // A restore seen going, or one its answer handed over, is over once it isn't.
    let seen = false;
    const look = () => {
      api.scheduledBackup(session, controller.signal).then((result) => {
        if (!mounted.current) return;
        onScheduleRef.current(result.schedule);
        if (result.schedule.progress?.kind === "restore" || !(seen || followingRef.current)) {
          seen = seen || result.schedule.progress?.kind === "restore";
          timer = window.setTimeout(look, PROGRESS_POLL_MS);
          return;
        }
        setFollowing(false);
        if (result.schedule.restorePending) {
          settle(result.schedule);
        } else if (result.schedule.lastRestore?.errorCode) {
          stopAwaitingRestoredServer();
          setError(restoreMessage(new LeafenApiError(result.schedule.lastRestore.errorCode, 422, "", ""), result.schedule.target, t));
          const last = result.schedule.lastRestore;
          setErrorReason(backupFailureDetails(last.errorReason, last.errorCause, last.errorCode, t));
        }
      }, () => {
        if (!controller.signal.aborted) timer = window.setTimeout(look, PROGRESS_POLL_MS);
      });
    };
    timer = window.setTimeout(look, PROGRESS_POLL_MS);
    return () => {
      controller.abort();
      window.clearTimeout(timer);
    };
    // The run is followed from when it is seen going.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [watching, session]);
  const readWay = () => {
    api.currentAdministratorBackup(session)
      .then((result) => { if (mounted.current) setWay({ restoreRuns: result.restoreRuns, restoreProgram: result.restoreProgram }); }, () => {});
  };

  // The list is read again when backups go elsewhere, or one more is made.
  const place = schedule.target === "webdav" ? schedule.webdavUrl
    : schedule.target === "s3" ? `${schedule.s3Endpoint}/${schedule.s3Bucket}/${schedule.s3Prefix}` : schedule.folder;
  useEffect(() => {
    mounted.current = true;
    if (!place) {
      setSnapshots([]);
      return () => { mounted.current = false; };
    }
    const controller = new AbortController();
    // A list read again replaces what the last read said, failure included.
    setReadFailed("");
    api.scheduledBackupSnapshots(session, controller.signal)
      .then((list) => setSnapshots(list.snapshots))
      .catch((cause) => {
        if (!controller.signal.aborted) setReadFailed(listMessage(cause, schedule.target, t));
      });
    return () => {
      mounted.current = false;
      controller.abort();
    };
  }, [session, place, schedule.lastSuccessAt, opened]);

  // The place's continuous replica, this server's or another's, as it starts,
  // stops and goes on: it is one of the things to restore.
  useEffect(() => {
    if (!place) {
      setReplica(null);
      return undefined;
    }
    const controller = new AbortController();
    api.backupReplica(session, controller.signal)
      .then((result) => setReplica(result.replica.present ? result.replica : null), () => setReplica(null));
    return () => controller.abort();
  }, [session, place, schedule.replication.enabled, schedule.replication.state, schedule.replication.lastSyncAt, opened]);

  async function run(action: () => Promise<{ schedule: Schedule }>) {
    setBusy(true);
    setError("");
    setErrorReason("");
    try {
      const result = await action();
      if (!mounted.current) return;
      onSchedule(result.schedule);
      // Still being put together: its window stays with its progress.
      if (result.schedule.progress?.kind === "restore") {
        setFollowing(true);
        return;
      }
      settle(result.schedule);
    } catch (cause) {
      // A restore or its undo asked here stopped: the server doesn't start again for it.
      if (ask) stopAwaitingRestoredServer();
      if (mounted.current) {
        setError(restoreMessage(cause, schedule.target, t));
        // What the place or the system said comes with the refusal itself: the
        // last restore kept may be another, one this refusal never reached.
        setErrorReason(backupRefusalDetails(cause, t));
      }
    } finally {
      if (mounted.current) setBusy(false);
    }
  }

  // A restore together waits for the next start: the server starts itself
  // again, which the page waits for beyond this screen and opens afresh once
  // it answers (lib/restoredPlace.ts), or the next step is in sight.
  function settle(next: Schedule) {
    if (ask) setStepOwed(Boolean(next.restorePending) && next.restoreRestart !== "automatic");
    setAsk(null);
    if (next.restorePending && next.restoreRestart === "automatic") {
      setRestarting(true);
      if (next.restorePending === "service") setServiceBack(true);
      else awaitRestoredServer(session, "restarting");
    } else {
      stopAwaitingRestoredServer();
    }
  }

  async function restartNow() {
    setBusy(true);
    setError("");
    // A service's restore is over once the server answers with none waiting (useServiceRestoreBack).
    const service = schedule.restorePending === "service";
    try {
      if (canRestartPackagedServer()) {
        // The app's window on its own server starts it again and hears when it answers.
        await restartPackagedServer();
        // This window had it restored: it opens on the new data, where it was
        // if that is still there (lib/restoredPlace.ts).
        if (service) setServiceBack(true);
        else awaitRestoredServer(session, "back");
      } else {
        // A browser, a phone app or the app's window on another server asks the
        // server, which has the app it runs in start it again once it has
        // answered: the page waits for it as for a server that starts itself again.
        if (!service) awaitRestoredServer(session);
        await api.restartForScheduledBackupRestore(session);
        if (!mounted.current) return;
        setRestarting(true);
        if (service) setServiceBack(true);
        else awaitRestoredServer(session, "restarting");
      }
    } catch {
      stopAwaitingRestoredServer();
      if (mounted.current) {
        setError(t("restore.restartFailed"));
        setBusy(false);
      }
    }
  }

  const pending = schedule.restorePending;
  const manual = schedule.restoreRestart !== "automatic";
  // A replica whose server still sends to it was not taken over: pressed
  // again, the window takes it over all the same.
  const anyway = ask?.kind === "replica" && error === t("restore.replicaPrimarySending");
  return (<>
    <section className={styles.section} aria-labelledby="administrator-restore-title" data-backup-restore>
      <div id="administrator-restore-title" className={styles.sectionTitle}>{t("restore.title")}</div>
      <p className={`${styles.settingNote} ${dataStyles.lead}`}>{t("restore.meta")}</p>
      {/* One going while its window is closed, as this opens. */}
      {followed && !ask && schedule.progress ? <BackupProgressLine progress={schedule.progress} /> : null}
      {restarting || (pending && !manual) ? (
        <p className={dataStyles.live} role="status" data-backup-restore-restarting>{t("restore.restarting")}</p>
      ) : pending && pending !== "reset" ? (
        // A reset waiting for the next start shows in its own part (ServerResetSection).
        <div className={styles.emailProviderBlock} data-backup-restore-pending>
          <p className={styles.emailProviderMeta} role="status">
            {pending === "undo" ? t("restore.undoWaiting") : pending === "service"
              ? t("restore.serviceWaiting", { service: serviceName(schedule.restorePendingService ?? ""), name: snapshotTime(schedule.restorePendingSnapshot, t) })
              : t("restore.waiting", { name: snapshotTime(schedule.restorePendingSnapshot, t) })}
          </p>
          <div ref={nextStepRef} className={dataStyles.actions}>
            {/* The app starts its own server again on the spot, which finishes the restore. */}
            {manual ? (
              <button type="button" className={styles.primaryButton} disabled={busy} data-backup-restore-restart-now
                onClick={() => void restartNow()}>
                {t("restore.restartNow")}
              </button>
            ) : null}
            <button type="button" className={styles.secondaryButton} disabled={busy}
              onClick={() => void run(() => api.cancelScheduledBackupRestore(session))}>
              {t("restore.takeBack")}
            </button>
          </div>
        </div>
      ) : schedule.restoredAt ? (
        <div className={styles.emailProviderBlock} data-backup-restore-done>
          <p className={styles.emailProviderMeta}>
            {t("restore.restored", { time: formatTime(schedule.restoredAt), name: snapshotTime(schedule.restoredSnapshot, t) })}
          </p>
          {schedule.restoreUndoUntil ? (
            <div className={dataStyles.actions}>
              <button type="button" className={styles.secondaryButton} disabled={busy} onClick={() => setAsk({ kind: "undo" })}
                data-backup-restore-undo>
                {t("restore.undo", { time: formatTime(schedule.restoreUndoUntil) })}
              </button>
            </div>
          ) : null}
        </div>
      ) : null}
      {/* A restore the last start couldn't finish: it moved nothing, or put it back. */}
      {!pending && !restarting && schedule.restoreFailed ? (
        <p className={styles.emailProviderMeta} role="status" data-backup-restore-failed>
          {schedule.restoreFailed === "undo"
            ? t("restore.undoFailed", { time: formatTime(schedule.restoreFailedAt) })
            : t("restore.failed", { time: formatTime(schedule.restoreFailedAt), name: snapshotTime(schedule.restoreFailedSnapshot, t) })}
          {schedule.restoreFailedCause === "held" ? <> {t("restore.held")}</> : null}
        </p>
      ) : null}
      {replica ? (
        <ul className={dataStyles.summary} data-backup-restore-replica={replica.owner}>
          <li className={dataStyles.summaryRow}>
            <span>
              {replicaLabel(replica, t)}
              {replica.readable ? "" : ` · ${t("restore.unreadable")}`}
            </span>
            <button type="button" className={styles.secondaryButton}
              disabled={working || Boolean(pending) || restarting || !replica.readable}
              onClick={() => setAsk({ kind: "replica", label: replicaLabel(replica, t) })} data-backup-restore-replica-choose>
              {t("restore.choose")}
            </button>
          </li>
        </ul>
      ) : null}
      {snapshots === null ? (readFailed ? <ReadFailed message={readFailed} onRetry={() => { setReadFailed(""); setOpened((count) => count + 1); }} /> : (
        <p className={dataStyles.live} role="status">{t("restore.loading")}</p>)
      ) : snapshots.length === 0 ? (place || !onOpenBackups ? <p className={styles.emailProviderMeta}>{t(place ? "restore.none" : "restore.needsBackup")}</p> : (
        // No place yet: the line that asks for one, under what a restore left.
        <div className={styles.settingRows} data-backup-place-needed>
          <SettingRow title={t("restore.needsBackup")}>
            <button type="button" className={styles.secondaryButton} onClick={onOpenBackups}>{t("schedule.openBackups")}</button>
          </SettingRow>
        </div>)
      ) : (
        <BackupSnapshotList snapshots={snapshots} locked={working || Boolean(pending) || restarting}
          onChoose={(snapshot) => setAsk({ kind: "restore", snapshot })} />
      )}
      {!schedule.setByEnvironment && !pending && ((replica && !replica.readable) || snapshots?.some((snapshot) => snapshot.sealed && !snapshot.readable && !snapshot.damaged)) ? (
        <BackupOpener session={session} onSchedule={(next) => { onSchedule(next); setOpened((count) => count + 1); }} />
      ) : null}
      {readFailed && snapshots !== null ? <ReadFailed message={readFailed} onRetry={() => { setReadFailed(""); setOpened((count) => count + 1); }} /> : null}
      {error && snapshots !== null && !ask ? <p className={dataStyles.live} data-error="true" role="alert">{error}</p> : null}
      {error && errorReason && snapshots !== null && !ask ? <p className={dataStyles.live} data-backup-restore-reason>{errorReason}</p> : null}
      {ask ? (
        <RestoreDialog
          ask={ask}
          anyway={anyway}
          label={ask.kind === "restore" || ask.kind === "service" ? backupSnapshotLabel(ask.snapshot, snapshots ?? [])
            : ask.kind === "replica" ? ask.label : ""}
          manual={manual}
          busy={working}
          progress={watching && schedule.progress?.kind === "restore" ? schedule.progress : null}
          error={error}
          reason={errorReason}
          onClose={() => { if (!working) { setAsk(null); setError(""); setErrorReason(""); } }}
          onConfirm={() => {
            // A server that starts itself again for it is waited for from
            // now: it may be back before this screen sees it go.
            if (!manual && ask.kind !== "service") awaitRestoredServer(session);
            void run(() => (ask.kind === "undo"
              ? api.undoScheduledBackupRestore(session)
              : ask.kind === "replica" ? api.restoreReplica(session, anyway)
                : ask.kind === "service" ? api.restoreServiceFromBackup(session, ask.snapshot.name, ask.service)
                  : api.restoreScheduledBackup(session, ask.snapshot.name)));
          }}
        />
      ) : null}
      {/* The command line is folded away: most never need it. Where the
          server runs is read as it is first opened. */}
      {place ? <details className={`${styles.settingNote} ${dataStyles.fold}`} data-backup-restore-without-screen
        onToggle={(event) => { if (event.currentTarget.open && !way) readWay(); }}>
        <summary>{t("restore.withoutScreen")}</summary>
        {way?.restoreRuns ? <BackupFolderRestoreCommand way={way} schedule={schedule}
          newest={snapshots?.find((snapshot) => snapshot.readable || (snapshot.sealed && !snapshot.damaged)) ?? null} /> : null}
      </details> : null}
    </section>
    {/* A service's data alone, under the server's: its own file, back from a backup that holds it. */}
    <ServiceDataRestore services={schedule.services ?? []} snapshots={snapshots ?? []} locked={working || Boolean(pending) || restarting}
      serviceName={serviceName} nameOf={(name) => snapshotTime(name, t)} onChoose={(service, snapshot) => setAsk({ kind: "service", service, named: serviceName(service), snapshot })} />
  </>);
}

function RestoreDialog({ ask, anyway, label, manual, busy, progress, error, reason, onClose, onConfirm }: {
  ask: Ask;
  /** Its confirmation takes the replica over from a server still sending to it. */
  anyway: boolean;
  /** The chosen backup as the list names it. */
  label: string;
  manual: boolean;
  busy: boolean;
  /** How far the backup being put together has got. */
  progress: Progress | null;
  /** Why it was refused, here where it shows: the list behind the window is out of sight. */
  error: string;
  /** What the place or the system said of it. */
  reason: string;
  onClose: () => void;
  onConfirm: () => void;
}) {
  const { t } = useTranslation(["serverConsole", "common"]);
  const titleId = useId();
  const overlayRef = useRef<HTMLDivElement>(null);
  const dialogRef = useRef<HTMLElement>(null);
  const cancelRef = useRef<HTMLButtonElement>(null);
  // A step that replaces the server's data starts on "cancel".
  const { zIndex } = useOverlayLayer(true, { kind: "alertdialog", ref: dialogRef, modalOwned: () => [overlayRef.current], onEscape: onClose,
    initialFocus: cancelRef });

  const undo = ask.kind === "undo";
  const dialog = (
    <div ref={overlayRef} className={dialogStyles.overlay} style={{ zIndex }}>
      <Backdrop className={dialogStyles.backdrop} onClick={onClose} disabled={busy} />
      <section ref={dialogRef} className={dialogStyles.dialog} role="alertdialog" aria-modal="true"
        aria-labelledby={titleId} aria-busy={busy || undefined} tabIndex={-1} data-backup-restore-dialog>
        <header className={dialogStyles.header}>
          <h2 id={titleId}>{undo ? t("restore.undoTitle")
            : ask.kind === "service" ? t("restore.serviceConfirmTitle", { service: ask.named }) : t("restore.confirmTitle")}</h2>
        </header>
        <div className={dialogStyles.body}>
          <p className={dialogStyles.message}>{undo
            ? t("restore.undoBody")
            : ask.kind === "replica" ? t("restore.replicaConfirmBody", { name: label })
              : ask.kind === "service" ? t("restore.serviceConfirmBody", { service: ask.named, time: label })
                : t(ask.snapshot.otherServer ? "restore.confirmBodyOtherServer" : "restore.confirmBody", { time: label })}</p>
          <p className={dialogStyles.message}>{manual ? t("restore.restartInApp") : t("restore.restartAutomatic")}</p>
          {progress ? <BackupProgressLine progress={progress} /> : null}
          {error ? <p className={dataStyles.live} data-error="true" role="alert">{error}</p> : null}
          {error && reason ? <p className={dataStyles.live} data-backup-restore-reason>{reason}</p> : null}
          <div className={dialogStyles.actions}>
            <button ref={cancelRef} type="button" className={dialogStyles.cancel} onClick={onClose} disabled={busy}>
              {t("common:actions.cancel")}
            </button>
            <button type="button" className={settingsStyles.dangerButton} onClick={onConfirm} disabled={busy}
              data-backup-restore-confirm>
              {busy ? t("restore.preparing") : undo ? t("restore.undoConfirm") : anyway ? t("restore.replicaTakeOverAnyway") : t("restore.confirm")}
            </button>
          </div>
        </div>
      </section>
    </div>
  );
  return typeof document === "undefined" ? dialog : createPortal(dialog, document.body);
}

/**
 * Whether the restore's part shows on a server whose backups have no place
 * yet, for what the server says beyond the backups there: a restore waiting
 * for the next start or one it couldn't finish, the data from before the last
 * restore while it is kept to undo it — the backup made before a reset
 * restores with no place set — and a service left under maintenance as it
 * started, whose reason shows here.
 */
export function restoreShownWithoutPlace(schedule: Schedule) {
  return Boolean((schedule.restorePending && schedule.restorePending !== "reset") || schedule.restoreUndoUntil || schedule.restoreFailed
    || schedule.services?.some((service) => service.maintenance));
}

function formatTime(value: string) {
  // The screen's own way of writing a moment, as everywhere else (lib/displayDate).
  return displayDateTime(value) || value;
}

// The continuous replica as the list names it: whose, and its last change.
function replicaLabel(replica: Replica, t: Translate) {
  const time = replica.lastChangeAt ? formatTime(replica.lastChangeAt) : "";
  if (replica.owner === "this") return t("restore.replicaThis", { time });
  return replica.ownerOrigin ? t("restore.replicaOther", { time, address: replica.ownerOrigin }) : t("restore.replicaOtherUnknown", { time });
}

// A snapshot is named by the time it was taken, as 20261004T063601Z; a
// restore from the replica by "replica-" or, as a standby took over,
// "standby-", and the time it was asked for.
function snapshotTime(name: string, t: Translate): string {
  const replica = /^(?:replica|standby)-/u.exec(name);
  if (replica) return t("restore.replicaName", { time: snapshotTime(name.slice(replica[0].length), t) });
  const parts = /^(\d{4})(\d{2})(\d{2})T(\d{2})(\d{2})(\d{2})Z$/.exec(name);
  if (!parts) return name;
  const [, year, month, day, hour, minute, second] = parts.map(Number);
  // Named as the list names it, to the second (2026-11-06: "2026. 11. 6. 오후 2:02:36에
  // 2026년 11월 6일 오후 1:52 백업으로", the row picked read "2026. 11. 6. 오후 1:52:45").
  return formatTime(new Date(Date.UTC(year, month - 1, day, hour, minute, second)).toISOString());
}

type Translate = (key: string, options?: Record<string, unknown>) => string;
