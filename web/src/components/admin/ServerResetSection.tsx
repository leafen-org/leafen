import { useEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { api } from "@/api";
import type { AdministratorLegalHold, AdministratorScheduledBackup, AdministratorServerResetState } from "@/administratorWire.generated";
import { AccountSecurityDialog } from "@/components/account/AccountSecurityDialog";
import cardStyles from "@/components/account/AccountCardDialog.module.css";
import general from "@/components/settings/WorkspaceGeneral.module.css";
import { formatFileSize } from "@/components/database/files";
import { ListNotice } from "@/components/settings/SettingsRowNotice";
import { displayDateTime } from "@/lib/displayDate";
import { serverLacksApi } from "@/lib/earlierServer";
import { canRestartPackagedServer, restartPackagedServer } from "@/lib/packagedServerRestart";
import { PAGES_PATH } from "@/lib/router";
import { awaitRestoredServer, openRestoredServerAt, stopAwaitingRestoredServer } from "@/lib/restoredPlace";
import { userFailureText } from "@/lib/settingsErrors";
import type { Session } from "@/types";
import styles from "./AdministratorSettingsPage.module.css";
import dataStyles from "./AdministratorDataManagement.module.css";
import { SettingRow } from "./AdministratorSettingRows";
import { BackupProgressLine } from "./BackupProgress";
import { ServerResetDialog, serverResetMessage, type ServerResetProof } from "./ServerResetDialog";
import { serviceDataName } from "./serviceDataName";

// While the backup before a reset is made, its window looks at how far it has got this often.
const PROGRESS_POLL_MS = 1500;

type Running = "reset" | "restore" | null;

/**
 * 서버 관리 › 복원 및 옮기기's last part: resetting the server to an empty
 * one, which only its owner does (server_reset.go), as a workspace's owner
 * deletes it at the bottom of its settings; and the backup made before the
 * last reset, which any administrator restores. A reset waiting for the
 * app's own server to start again shows here, as a restore does in its part.
 * Once the server starts again on the reset data, the window opens the
 * pages' entrance, where the owner makes the server's first workspace.
 */
export function ServerResetSection({ session }: { session: Session }) {
  const { t } = useTranslation(["serverConsole", "workspaceSettingsDialog", "common"]);
  const [state, setState] = useState<AdministratorServerResetState | null>(null);
  const [reads, setReads] = useState(0);
  // A read that failed is no answer: the part says so in its place with a way
  // to read it again, as a reset waiting for the next start shows only here.
  const [failed, setFailed] = useState("");
  const [asking, setAsking] = useState<Running>(null);
  const [running, setRunning] = useState<Running>(null);
  const [schedule, setSchedule] = useState<AdministratorScheduledBackup | null>(null);
  const [restarting, setRestarting] = useState(false);
  const [error, setError] = useState("");
  const mounted = useRef(true);
  useEffect(() => () => { mounted.current = false; }, []);

  useEffect(() => {
    const controller = new AbortController();
    api.serverReset(session, controller.signal).then((next) => { setFailed(""); setState(next); }, (cause: unknown) => {
      // A server of an earlier release has no reset: the part isn't there.
      if (!controller.signal.aborted && !serverLacksApi(cause)) setFailed(userFailureText(cause, t("reset.readFailed"), t("common:labels.reference")));
    });
    return () => controller.abort();
  }, [session, reads, t]);

  // A reset or restore whose backup is still being put together is followed
  // until it is done, then the server starts again, or waits to be started.
  useEffect(() => {
    if (!running || !schedule?.progress) return undefined;
    const controller = new AbortController();
    let timer = 0;
    const look = () => {
      api.scheduledBackup(session, controller.signal).then((result) => {
        if (!mounted.current) return;
        setSchedule(result.schedule);
        if (result.schedule.progress) {
          timer = window.setTimeout(look, PROGRESS_POLL_MS);
          return;
        }
        if (result.schedule.restorePending) settle(result.schedule, running);
        else {
          setRunning(null);
          if (result.schedule.lastRestore?.errorCode) setError(t("reset.stopped"));
        }
      }, () => { if (!controller.signal.aborted) timer = window.setTimeout(look, PROGRESS_POLL_MS); });
    };
    timer = window.setTimeout(look, PROGRESS_POLL_MS);
    return () => { controller.abort(); window.clearTimeout(timer); };
    // Followed from when its progress is seen.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [running, Boolean(schedule?.progress), session]);

  // Together, it waits for the next start: a reset opens the pages' entrance
  // once the server is back, a restore the screen it was asked from.
  function settle(next: AdministratorScheduledBackup, kind: Running) {
    setRunning(null);
    setAsking(null);
    setReads((count) => count + 1);
    if (next.restoreRestart === "automatic") {
      openRestoredServerAt(kind === "reset" ? PAGES_PATH : null);
      setRestarting(true);
      awaitRestoredServer(session, "restarting");
    } else {
      stopAwaitingRestoredServer();
    }
  }

  async function run(kind: Exclude<Running, null>, action: () => Promise<{ schedule: AdministratorScheduledBackup }>, google = false) {
    setRunning(kind);
    setError("");
    try {
      const result = await action();
      if (!mounted.current) return;
      setSchedule(result.schedule);
      if (result.schedule.progress) return;
      settle(result.schedule, kind);
    } catch (cause) {
      stopAwaitingRestoredServer();
      if (mounted.current) {
        setRunning(null);
        setError(serverResetMessage(cause, schedule?.target ?? "", t, { email: session.user.email ?? "", google }));
      }
    }
  }

  function reset(name: string, proof: ServerResetProof, google: boolean) {
    if (state?.restart === "automatic") awaitRestoredServer(session);
    void run("reset", () => api.resetServer(session, { name, ...proof }), google);
  }

  function restoreBackup() {
    if (state?.restart === "automatic") awaitRestoredServer(session);
    void run("restore", () => api.restoreServerResetBackup(session));
  }

  async function restartNow() {
    setRunning("reset");
    setError("");
    openRestoredServerAt(PAGES_PATH);
    try {
      // The app's window on its own server starts it again; anywhere else the
      // server is asked to, and has the app it runs in do so.
      if (canRestartPackagedServer()) {
        await restartPackagedServer();
        awaitRestoredServer(session, "back");
      } else {
        awaitRestoredServer(session);
        await api.restartForScheduledBackupRestore(session);
        if (!mounted.current) return;
        setRestarting(true);
        awaitRestoredServer(session, "restarting");
      }
    } catch {
      stopAwaitingRestoredServer();
      openRestoredServerAt(null);
      if (mounted.current) {
        setRunning(null);
        setError(t("restore.restartFailed"));
      }
    }
  }

  async function takeBack() {
    setRunning("reset");
    setError("");
    try {
      await api.cancelScheduledBackupRestore(session);
    } catch (cause) {
      if (mounted.current) setError(serverResetMessage(cause, "", t));
    } finally {
      if (mounted.current) {
        setRunning(null);
        setReads((count) => count + 1);
      }
    }
  }

  if (!state && failed) {
    return (
      <section className={styles.section} aria-labelledby="administrator-server-reset-title" data-server-reset>
        <div id="administrator-server-reset-title" className={styles.sectionTitle}>{t("workspaceSettingsDialog:dangerZoneTitle")}</div>
        <ListNotice role="alert" onRetry={() => setReads((count) => count + 1)} data-server-reset-read-failed>{failed}</ListNotice>
      </section>
    );
  }
  if (!state) return null;
  const busy = running !== null || restarting;
  const progress = running && schedule?.progress ? schedule.progress : null;
  return (
    <section className={styles.section} aria-labelledby="administrator-server-reset-title" data-server-reset>
      <div id="administrator-server-reset-title" className={styles.sectionTitle}>{t("workspaceSettingsDialog:dangerZoneTitle")}</div>
      <div className={styles.settingRows}>
        {restarting ? (
          <p className={dataStyles.live} role="status" data-server-reset-restarting>{t("restore.restarting")}</p>
        ) : state.pending ? (
          <div className={styles.emailProviderBlock} data-server-reset-pending>
            <p className={styles.emailProviderMeta} role="status">{t("reset.waiting")}</p>
            <div className={dataStyles.actions}>
              {state.restart !== "automatic" ? (
                <button type="button" className={styles.primaryButton} disabled={busy} onClick={() => void restartNow()}
                  data-server-reset-restart-now>{t("restore.restartNow")}</button>
              ) : null}
              <button type="button" className={styles.secondaryButton} disabled={busy} onClick={() => void takeBack()}>
                {t("reset.takeBack")}
              </button>
            </div>
          </div>
        ) : (
          <SettingRow title={t("reset.action")} description={t("reset.meta")}>
            <button type="button" className={general.danger} disabled={!state.owner || Boolean(state.holdCount) || busy} onClick={() => { setError(""); setAsking("reset"); }}
              data-server-reset-open>{t("reset.action")}</button>
          </SettingRow>
        )}
        {!state.owner && !state.pending ? <p className={styles.settingNote}>{t("reset.ownerOnly")}</p> : null}
        {state.owner && !state.pending && state.holds?.length ? <ResetHolds holds={state.holds} count={state.holdCount ?? 0} /> : null}
        {state.backup && !state.pending ? (
          <SettingRow title={t("reset.backupTitle")} data-server-reset-backup={state.backup.snapshot}
            description={`${displayDateTime(state.backup.createdAt) || state.backup.createdAt} · ${formatFileSize(state.backup.bytes)}`}>
            <button type="button" className={styles.secondaryButton} disabled={busy} onClick={() => { setError(""); setAsking("restore"); }}
              data-server-reset-backup-restore>{t("reset.backupRestore")}</button>
          </SettingRow>
        ) : null}
        {progress && !asking ? <BackupProgressLine progress={progress} /> : null}
        {error && !asking ? <p className={dataStyles.live} data-error="true" role="alert">{error}</p> : null}
      </div>
      {asking === "reset" ? (
        <ServerResetDialog session={session} state={state} busy={running === "reset"} error={error} onEdit={() => setError("")}
          onClose={() => { if (running === null) { setAsking(null); setError(""); } }} onConfirm={reset} />
      ) : null}
      {asking === "restore" && state.backup ? (
        <AccountSecurityDialog title={t("restore.confirmTitle")} busy={running === "restore"}
          onClose={() => { if (running === null) { setAsking(null); setError(""); } }}
          card={{ mark: null, width: 420, words: t("reset.backupRestoreWords", { time: displayDateTime(state.backup.createdAt) || state.backup.createdAt }) }}>
          {state.holdCount ? <p className={cardStyles.words} data-restore-legal-hold>{t("restore.legalHold")}</p> : null}
          <p className={cardStyles.words}>{state.restart === "automatic" ? t("restore.restartAutomatic") : t("restore.restartInApp")}</p>
          {progress ? <BackupProgressLine progress={progress} /> : null}
          {error ? <p className={cardStyles.error} role="alert">{error}</p> : null}
          <div className={`${cardStyles.stack} ${cardStyles.confirmStack}`}>
            <button type="button" className={cardStyles.wide} data-kind="danger" disabled={running !== null} onClick={restoreBackup}
              data-server-reset-backup-confirm>
              {running === "restore" ? t("restore.preparing") : t("restore.confirm")}
            </button>
            <button type="button" className={cardStyles.wide} data-kind="cancel" disabled={running !== null}
              onClick={() => { setAsking(null); setError(""); }}>{t("common:actions.cancel")}</button>
          </div>
        </AccountSecurityDialog>
      ) : null}
    </section>
  );
}

/** The legal holds that keep the server from being reset: in which service, whose and which, as the owner asks for each to be released. */
function ResetHolds({ holds, count }: { holds: AdministratorLegalHold[]; count: number }) {
  const { t } = useTranslation("serverConsole");
  return (
    <div className={styles.settingNote} data-server-reset-holds={count}>
      <p>{t("reset.legalHold")}</p>
      <ul className={dataStyles.summary}>
        {holds.map((hold, index) => (
          <li key={index} className={dataStyles.summaryRow}>
            {[hold.service ? serviceDataName(hold.service, t) : "", hold.of, hold.name].filter(Boolean).join(" · ")}
          </li>
        ))}
        {count > holds.length ? <li className={dataStyles.summaryRow}>{t("reset.legalHoldsMore", { count: count - holds.length })}</li> : null}
      </ul>
    </div>
  );
}
