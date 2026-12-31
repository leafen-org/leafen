import { useEffect, useRef, useState } from "react";
import { useAttemptNotice } from "@/lib/useNoticeFor";
import { useTranslation } from "react-i18next";
import { api } from "../../api";
import { administratorErrorCodes, type AdministratorScheduledBackup as Schedule } from "../../administratorWire.generated";
import { LeafenApiError } from "../../apiTransport";
import { displayDateTime, displayReplicaMoment } from "@/lib/displayDate";
import { followAcrossTabs, tellTabs } from "@/lib/followAcrossTabs";
import { productErrorMessage } from "../../lib/productErrorPresentation";
import type { Session } from "../../types";
import { announceScheduledBackupSaved } from "./backupStanding";
import { replicationFailureText } from "./scheduledBackupFailure";
import styles from "./AdministratorSettingsPage.module.css";
import { SettingField, SettingRow, SettingSwitch } from "./AdministratorSettingRows";
import { confirmServerChange } from "./ServerChangeWindow";
import { ReplicaLacks, replicaServiceNamer } from "./ReplicaLacks";
import { ChangesLeftBehind } from "./ChangesLeftBehind";
import { formatFileSize } from "../database/files";
import dataStyles from "./AdministratorDataManagement.module.css";
import { useCopyNotice } from "@/lib/copyNotice";
import { useShownOnce } from "@/lib/shownOnce";
import { joinSentences, listed } from "@/lib/sentenceGap";

// While a pair runs, its state is read again this often.
const STATUS_MS = 5000;
// A beat this late is said; those between beats are not (2026-11-04: the
// standby went between "following" and "silent for 1 second" as it was read).
const SILENT_SHOWN_SECONDS = 15;
// A standby takes over by itself once its primary was silent this long.
const TAKE_OVER_SECONDS = 30;

type Translate = (key: string, options?: Record<string, unknown>) => string;

/**
 * A standby server: on a replicating primary, adding a standby
 * gives a connection code and then shows the standby's beat; on another
 * server, pasting that code makes it follow the primary, take over by itself
 * when the primary stops answering, or now; and a server that took over says
 * when and from whom. A server with no outside address is named by its part,
 * "the primary" or "standby server", not by a stand-in for an address
 * (2026-11-11: "(no address)" stood in the sentences and as the row's name).
 */
export function StandbySetting({ session, schedule, onSchedule }: {
  session: Session;
  schedule: Schedule;
  onSchedule: (schedule: Schedule) => void;
}) {
  const { t } = useTranslation("serverConsole");
  const copy = useCopyNotice();
  const [busy, setBusy] = useState(false);
  const [made, setMade] = useShownOnce<string>(`standby-code:${session.user.id}`);
  const code = made ?? "";
  // A code made again starts like the one before; a line says it changed.
  const [remade, setRemade] = useState(false);
  const [pasted, setPasted] = useState("");
  const [error, setError] = useAttemptNotice<string>(pasted);
  const mounted = useRef(true);
  const standby = schedule.standby;
  const replicating = schedule.replication.enabled && schedule.replication.state !== "off" && schedule.replication.state !== "moved";

  useEffect(() => {
    mounted.current = true;
    return () => { mounted.current = false; };
  }, []);

  // The pair's state follows while there is one: one of the person's tabs in
  // sight asks for all of them, the backup band's among them, and a tab
  // behind asks nothing (followAcrossTabs).
  useEffect(() => {
    if (standby.role === "none" && !code) return undefined;
    const controller = new AbortController();
    const topic = `scheduled-backup:${session.user.id}`;
    const stop = followAcrossTabs(topic, STATUS_MS,
      () => api.scheduledBackup(session, controller.signal).then((result) => tellTabs(topic, result.schedule)),
      (value) => { if (mounted.current && value && typeof value === "object") onSchedule(value as Schedule); });
    return () => {
      controller.abort();
      stop();
    };
  }, [standby.role, code, session, onSchedule]);

  async function run(action: () => Promise<{ schedule: Schedule }>) {
    setBusy(true);
    setError("");
    try {
      const result = await action();
      if (!mounted.current) return;
      onSchedule(result.schedule);
      announceScheduledBackupSaved();
    } catch (cause) {
      if (mounted.current) setError(standbyMessage(cause, t));
    } finally {
      if (mounted.current) setBusy(false);
    }
  }

  // Taking over asks first in the common confirmation, which says what
  // follows, as every settings action that cannot be undone in one step
  // does; focus goes back to "지금 전환". Files the primary hasn't sent yet
  // are said there too: taken over now, they come afterwards. Those on their
  // way to this server come before it takes over. What the replica lacks
  // doesn't come at all, and this server takes over without it only so told.
  // On a replica older than the copy here, the administrator chose which one.
  async function takeOver(from?: "here" | "replica") {
    const waiting = waitingWords(standby, t), coming = comingWords(standby, t), lacks = standby.lacks;
    const chosen = from === "here" ? t("standby.takeOverHereDetail", { time: displayReplicaMoment(standby.older?.hereAt ?? "") })
      : from === "replica" ? t("standby.takeOverReplicaDetail") : "";
    // A primary that runs isn't taken over until it says all it took was sent; one that stopped can't say.
    const silent = !chosen && standby.followedAt && standby.peerSilentSeconds > SILENT_SHOWN_SECONDS
      ? t("standby.takeOverSilent", { time: displayReplicaMoment(standby.followedAt) }) : "";
    if (!await confirmServerChange({ title: t("standby.takeOverQuestion"),
      body: waiting || coming || lacks || chosen || silent ? <>{t("standby.takeOverWarning")}
        {silent ? <><br /><br /><span data-standby-silent>{silent}</span></> : null}
        {chosen ? <><br /><br /><span data-standby-from={from}>{chosen}</span></> : null}
        {lacks ? <ReplicaLacks lacks={lacks} standby /> : null}
        {coming ? <><br /><br /><span data-standby-coming>{coming}</span></> : null}
        {waiting ? <><br /><br /><span data-standby-waiting>{waiting}</span></> : null}</> : t("standby.takeOverWarning"),
      confirmLabel: t(lacks ? "standby.takeOverWithout" : "standby.takeOverConfirm") })) return;
    await run(() => api.takeOverNow(session, { ...(lacks ? { withoutMissing: true } : {}), ...(from ? { from } : {}) }));
  }

  async function addStandby() {
    setBusy(true);
    setError("");
    try {
      const before = code;
      const result = await api.createStandbyCode(session);
      if (mounted.current) {
        setMade(result.code);
        setRemade(Boolean(before));
      }
    } catch (cause) {
      if (mounted.current) setError(standbyMessage(cause, t));
    } finally {
      if (mounted.current) setBusy(false);
    }
  }

  // For a while after a takeover, the way out the data brought along connects
  // again, and the outside address doesn't answer until it has (2026-12-02:
  // two minutes went by with nothing said).
  const leftFiles = standby.leftFiles ?? 0;
  const left = { count: leftFiles, size: formatFileSize(standby.leftBytes ?? 0) };
  const filesLeft = leftFiles > 0
    ? <p className={styles.settingNote} role="status" data-standby-files-left>{t(standby.role === "standby" ? "replication.sendingLeft" : "standby.filesLeft", left)}</p> : null;
  const tookOver = standby.tookOverAt ? (
    <>
      <p className={styles.emailProviderMeta} role="status" data-standby-took-over>
        {standby.tookOverFrom ? t("standby.tookOver", { time: formatTime(standby.tookOverAt), address: standby.tookOverFrom })
          : t("standby.tookOverPrimary", { time: formatTime(standby.tookOverAt) })}
      </p>
      {standby.outsideReconnecting ? (
        <p className={styles.settingNote} role="status" data-standby-outside-reconnecting>{t("standby.outsideReconnecting")}</p>
      ) : null}
      {schedule.replication.state !== "moved" ? <ChangesLeftBehind left={standby.changesLeft} on="here" /> : null}
    </>
  ) : null;
  // A code it won't take is said under the code's field.
  const codeError = error === t("standby.codeInvalid") ? error : "";
  const errorLine = error && !codeError ? <div className={dataStyles.live} data-error="true" role="alert">{error}</div> : null;

  if (standby.role === "standby") {
    // Asked to, or its primary gone, it takes over once the files on their way are here.
    const takesOver = !standby.takingOver && (standby.takeoverAsked === true
      || (standby.autoTakeover && standby.peerSilentSeconds >= TAKE_OVER_SECONDS && ((standby.comingFiles ?? 0) > 0 || comingDatabasesWords(standby, t) !== "")));
    return (
      <div className={styles.emailProviderBlock} data-standby="standby" tabIndex={-1}>
        <p className={styles.emailProviderMeta}>{standby.peerOrigin ? t("standby.following", { address: standby.peerOrigin }) : t("standby.followingPlace")}</p>
        <div className={dataStyles.summary}>
          <div className={dataStyles.summaryRow}>
            <span>{t("standby.primaryBeat")}</span>
            <strong>{standby.takingOver ? t("standby.takingOver")
              // A place with no primary's replica it can open says so, as joining does.
              : standby.errorCode === administratorErrorCodes.replicaUnavailable ? t("standby.replicaUnavailable")
              : standby.errorCode === administratorErrorCodes.replicaOlder ? t("standby.replicaOlder")
              : standby.errorCode === administratorErrorCodes.standbyNoRoom ? t("standby.noRoom")
              : standby.errorCode === administratorErrorCodes.standbyHandoverUnsaid ? t("standby.handoverUnsaid")
              : standby.errorCode === administratorErrorCodes.replicaIncomplete ? t(onlyOwn(standby) ? "standby.ownKept" : "standby.replicaIncomplete")
              // A primary's data this version doesn't open isn't taken over (the server says so as it refuses).
              : standby.errorCode === administratorErrorCodes.dataBeforeSchemaBaseline ? t("standby.earlierLeafen")
              : standby.errorCode ? replicationFailureText(standby.errorCode, schedule.target, t)
              : takesOver ? t("standby.takeOverWaits")
                : standby.peerSilentSeconds > SILENT_SHOWN_SECONDS ? t("standby.silentSeconds", { count: standby.peerSilentSeconds }) : t("standby.beating")}</strong>
          </div>
          <div className={dataStyles.summaryRow}>
            <span>{t("standby.followedLabel")}</span>
            <strong>{standby.followedAt ? t("standby.followedAt", { time: displayReplicaMoment(standby.followedAt) }) : t("standby.starting")}</strong>
          </div>
          {standby.older ? (["here", "replica"] as const).map((from) => {
            const at = from === "here" ? standby.older?.hereAt : standby.older?.replicaAt;
            return (
              <div key={from} className={dataStyles.summaryRow} data-standby-older={from}>
                <span>{t(from === "here" ? "standby.olderHere" : "standby.olderReplica")}</span>
                <strong>{t("standby.olderUntil", { time: displayReplicaMoment(at ?? "") })}</strong>
              </div>
            );
          }) : null}
          {directRow(standby.directCheck, t)}
          {standby.peerVersion ? (
            <div className={dataStyles.summaryRow}>
              <span>{t("standby.versions")}</span>
              <strong>{t("standby.versionPair", { primary: standby.peerVersion, standby: standby.version })}</strong>
            </div>
          ) : null}
        </div>
        {standby.lacks ? <ReplicaLacks lacks={standby.lacks} standby /> : null}
        {takesOver ? <p className={styles.settingNote} role="status" data-standby-take-over-waits>{comingWords(standby, t) || t("standby.takeOverSoon")}</p>
          : comingDatabasesWords(standby, t) ? <p className={styles.settingNote} role="status" data-standby-coming-databases>{comingDatabasesWords(standby, t)}</p> : null}
        {standby.primaryUntold && !standby.takingOver ? <p className={styles.settingNote} role="status" data-standby-primary-untold>{t("standby.primaryUntold")}</p> : null}
        <SettingSwitch title={t("standby.auto")} on={standby.autoTakeover} disabled={busy || standby.takingOver}
          onChange={(on) => void run(() => api.setStandbyAutoTakeover(session, on))} control={{ "data-standby-auto": "" }} />
        <div className={dataStyles.actions}>
          {(standby.older ? ["here", "replica"] as const : [undefined]).map((from) => (
            <button key={from ?? "now"} type="button" className={styles.secondaryButton}
              disabled={busy || standby.takingOver || (standby.takeoverAsked && !from)}
              onClick={() => void takeOver(from)} data-standby-takeover={from ?? ""}>
              {t(from === "here" ? "standby.takeOverHere" : from === "replica" ? "standby.takeOverReplica" : "standby.takeOver")}
            </button>
          ))}
          <button type="button" className={styles.secondaryButton} disabled={busy || standby.takingOver}
            onClick={() => void run(() => api.leaveStandby(session))} data-standby-leave>
            {t("standby.leave")}
          </button>
        </div>
        <p className={styles.emailProviderMeta}>{t("standby.help")}</p>
        {filesLeft}
        {errorLine}
      </div>
    );
  }

  if (replicating) {
    return (
      <div className={styles.emailProviderBlock} data-standby={standby.role} tabIndex={-1}>
        {tookOver}
        {filesLeft}
        {standby.role === "primary" ? (
          <>
            <div className={dataStyles.summary}>
              <div className={dataStyles.summaryRow}>
                <span>{standby.peerOrigin || t("standby.standbyRow")}</span>
                <strong>{standby.peerSilentSeconds >= 300 ? t("standby.gone")
                  : standby.peerSilentSeconds > SILENT_SHOWN_SECONDS ? t("standby.silentSeconds", { count: standby.peerSilentSeconds }) : t("standby.beating")}</strong>
              </div>
              {directRow(standby.directCheck, t)}
              {standby.peerVersion && standby.peerVersion !== standby.version ? (
                <div className={dataStyles.summaryRow}>
                  <span>{t("standby.versions")}</span>
                  <strong>{t("standby.versionPair", { primary: standby.version, standby: standby.peerVersion })}</strong>
                </div>
              ) : null}
            </div>
            <div className={dataStyles.actions}>
              <button type="button" className={styles.secondaryButton} disabled={busy}
                onClick={() => void run(() => api.dismissStandby(session))} data-standby-dismiss>
                {t("standby.dismiss")}
              </button>
            </div>
            <p className={styles.emailProviderMeta}>{t(standby.paused ? "standby.paused" : "standby.primaryHelp")}</p>
          </>
        ) : code ? (
          <div className={styles.tunnelFields} data-standby-code>
            <SettingField title={t("standby.codeLabel")}>
              <textarea readOnly rows={3} value={code} onFocus={(event) => event.currentTarget.select()} />
            </SettingField>
            <div className={styles.sectionActions}>
              <button type="button" className={styles.secondaryButton} onClick={() => void copy(code)}>
                {t("standby.copy")}
              </button>
              {/* A code that went astray is closed by making another (replica_pair_check.go). */}
              <button type="button" className={styles.secondaryButton} disabled={busy} onClick={() => void addStandby()} data-standby-new-code>
                {t("standby.newCode")}
              </button>
            </div>
            {remade ? <p className={styles.settingNote} role="status" data-standby-new-code-made>{t("standby.newCodeMade")}</p> : null}
            <p className={styles.emailProviderMeta}>{t("standby.codeHelp")}</p>
          </div>
        ) : (
          <SettingRow title={t("standby.add")} description={t("standby.addHelp")}>
            <button type="button" className={styles.secondaryButton} disabled={busy} onClick={() => void addStandby()} data-standby-add>
              {t("standby.addAction")}
            </button>
          </SettingRow>
        )}
        {errorLine}
      </div>
    );
  }

  return (
    <div className={styles.emailProviderBlock} data-standby="none" tabIndex={-1}>
      {/* Its own standby comes with the replica; what follows is for being another's. */}
      {schedule.enabled && !schedule.replication.enabled ? <p className={styles.settingNote} data-standby-needs-replication>{t("standby.addNeedsReplication")}</p> : null}
      <div className={styles.organizationSubhead}><span>{t("standby.joinTitle")}</span></div>
      {tookOver}
      <div className={styles.tunnelFields}>
        <SettingField title={t("standby.joinLabel")} error={codeError}>
          <textarea rows={3} value={pasted} disabled={busy} placeholder="leafen-standby-1:…"
            onChange={(event) => setPasted(event.target.value)} data-standby-join-code />
        </SettingField>
        <div>
          <button type="button" className={styles.secondaryButton} disabled={busy || !pasted.trim()}
            onClick={() => void run(() => api.joinAsStandby(session, pasted.trim()))} data-standby-join>
            {t("standby.join")}
          </button>
        </div>
      </div>
      <p className={styles.emailProviderMeta}>{t("standby.joinHelp")}</p>
      {errorLine}
    </div>
  );
}

// waitingWords is what of the primary's files isn't here yet, and about when
// it will be while the primary goes on sending.
function waitingWords(standby: Schedule["standby"], t: Translate) {
  const count = standby.waitingFiles ?? 0;
  if (count === 0) return "";
  const words = t("standby.takeOverWaiting", { count, size: formatFileSize(standby.waitingBytes ?? 0) });
  const seconds = standby.waitingSeconds ?? 0;
  return seconds > 0 && standby.peerSilentSeconds <= SILENT_SHOWN_SECONDS ? joinSentences([words, t("standby.takeOverWait", { count: Math.ceil(seconds / 60) })]) : words;
}

// onlyOwn is whether nothing of the replica is lacking, but what this server
// held never came to its primary.
function onlyOwn(standby: Schedule["standby"]) {
  const lacks = standby.lacks;
  return Boolean(lacks?.databases?.length && lacks.files === 0 && lacks.databases.every((database) => database.own));
}

// comingDatabasesWords is what is not here whole yet of the primary's
// databases, "" once all are or where the replica doesn't have them to give.
function comingDatabasesWords(standby: Schedule["standby"], t: Translate) {
  if (!standby.comingDatabases?.length || standby.lacks) return "";
  return t("standby.comingDatabases", { services: listed(standby.comingDatabases.map(replicaServiceNamer(t))) });
}

// comingWords is what of the replica's files is on its way to this server, all
// of which comes before it takes over, and about how long that takes.
function comingWords(standby: Schedule["standby"], t: Translate) {
  const databases = comingDatabasesWords(standby, t);
  if (databases) return databases;
  const count = standby.comingFiles ?? 0;
  if (count === 0) return "";
  const words = t("standby.comingFirst", { count, size: formatFileSize(standby.comingBytes ?? 0) });
  const seconds = standby.comingSeconds ?? 0;
  return seconds > 0 ? joinSentences([words, t("standby.comingTime", { count: Math.ceil(seconds / 60) })]) : words;
}

// directRow says whether the pair reached each other directly the last time
// one's beat was late; without that, the backup place alone judges.
function directRow(direct: string, t: Translate) {
  if (direct !== "reached" && direct !== "unreachable" && direct !== "none") return null;
  return (
    <div className={dataStyles.summaryRow} data-standby-direct={direct}>
      <span>{t("standby.directLabel")}</span>
      <strong>{t(`standby.direct.${direct}`)}</strong>
    </div>
  );
}

function formatTime(value: string) {
  // The screen's own way of writing a moment, as everywhere else (lib/displayDate).
  return displayDateTime(value) || value;
}

function standbyMessage(error: unknown, t: Translate) {
  if (error instanceof LeafenApiError) {
    if (error.code === administratorErrorCodes.standbyCodeInvalid) return t("standby.codeInvalid");
    if (error.code === administratorErrorCodes.standbyNotFresh) return t("standby.notFresh");
    if (error.code === administratorErrorCodes.standbyVersionOlder) return t("standby.versionOlder");
    if (error.code === administratorErrorCodes.standbyPlaceSlow) return t("standby.placeSlow");
    if (error.code === administratorErrorCodes.standbyPrimarySilent) return t("standby.primarySilent");
    if (error.code === administratorErrorCodes.replicaUnavailable) return t("standby.replicaUnavailable");
    if (error.code === administratorErrorCodes.scheduledBackupFolderUnavailable) return t("replication.unreachable");
    if (error.code === administratorErrorCodes.standbyUntold) return t("standby.dismissUntold");
  }
  return productErrorMessage(error, "administratorScheduledBackup.save");
}
