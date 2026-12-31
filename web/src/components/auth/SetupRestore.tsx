import { type FormEvent, useEffect, useState } from "react";
import { useTranslation } from "react-i18next";
import { api } from "@/api";
import { LeafenApiError } from "@/apiTransport";
import { administratorErrorCodes, type AdministratorBackupProgress, type AdministratorReplicaLacks } from "@/administratorWire.generated";
import { AppSelect } from "@/components/AppSelect";
import { SettingSwitch } from "@/components/admin/AdministratorSettingRows";
import { canChooseServerFolder, chooseServerFolder, listSyncFolders, SYNC_SERVICE_NAMES, syncFolderPlace, type SyncFolder } from "@/lib/deviceFolder";
import { useCloudFolderShown } from "@/lib/cloudFolderShown";
import { serverComputerContext } from "@/lib/serverComputer";
import { displayDateTime } from "@/lib/displayDate";
import { canRestartPackagedServer, restartPackagedServer } from "@/lib/packagedServerRestart";
import { authLine, authWords, productErrorLine, sayAuthLine, type AuthLine, type AuthText } from "@/lib/authErrorPresentation";
import { saveSession } from "@/lib/authSessionStore";
import { noteRestoreChosenHere, readServerDataEpoch } from "@/lib/dataEpoch";
import { thisWindowKey } from "@/lib/thisWindowWords";
import { useSeenSetupStatus } from "@/lib/useSeenSetupStatus";
import { BACKUP_PLACE_FIELDS, BACKUP_PLACE_PATH_STYLE, BACKUP_PLACE_TARGET_LABELS, backupPlacePlaceholder } from "@/lib/backupPlaceFields";
import {
  keepSetupRestoreSignIn, takeSetupRestoreSignIn, setupRestoreFileChoice, type SetupRestoreChoice,
  type SetupRestoreFailure, type SetupRestoreFile, type SetupRestorePlace, type SetupRestorePlaceInput,
} from "@/lib/setupRestore";
import styles from "../AuthGate.module.css";
import own from "./SetupRestore.module.css";
import { SETUP_CODE_KEYBOARD } from "./codeKeyboard";
import { SetupCodePlace, useSetupStart } from "./SetupCodePlace";
import { SetupRestoreAgent } from "./SetupRestoreAgent";
import { backupFailureDetails, backupPlaceUnavailable, backupRefusalDetails } from "../admin/scheduledBackupFailure";
import { BackupProgressLine } from "../admin/BackupProgress";
import { backupSnapshotLabel } from "../admin/BackupSnapshotList";
import { ReplicaLacks, replicaWithoutLabel } from "../admin/ReplicaLacks";
import { followSetupRestore } from "@/lib/setupRestoreFollow";
import { SetupRestoreFilePicker } from "./SetupRestoreFile";
import { SetupRestoreSecret } from "./SetupRestoreSecret";
import { formatFileSize } from "@/components/database/files";

export { SetupBackupsOff } from "./SetupBackupsOff";

type Target = SetupRestorePlaceInput["target"];
type Phase = "place" | "restarting" | "manual";

const TARGETS: readonly Target[] = ["folder", "file", "webdav", "s3"];
const RESTART_POLL_MS = 1_500;
const RESTART_LIMIT_MS = 5 * 60_000;

/**
 * "백업에서 복원" on a new server's setup (2026-11-06; from a dim link
 * under the name since 2026-11-19): a server whose
 * machine is gone comes back here without making a workspace first. The
 * person names where its backups are (a folder on this machine — on a
 * phone's own server one picked with the phone's picker — WebDAV or
 * S3-compatible storage); the place's continuous replica and snapshots show,
 * newest first, and the one chosen fills this server, which starts again on
 * it and then asks for the old sign-in. A server in a container names its
 * folder there, Leafen's image's backups folder (scheduled_backup_targets.go),
 * not "this computer". Beside it the restore can be left to an agent
 * (SetupRestoreAgent.tsx).
 */
export function SetupRestore({ setupCode, setupCodeNeeded, setSetupCode, onBack }: {
  setupCode: string;
  setupCodeNeeded: boolean;
  setSetupCode: (code: string) => void;
  onBack: () => void;
}) {
  const { t } = useTranslation("authGate");
  const [target, setTarget] = useState<Target>("folder");
  const [fields, setFields] = useState<Record<string, string>>({});
  const [pathStyle, setPathStyle] = useState(false);
  const [secret, setSecret] = useState("");
  // What was given to open the place's sealed backups when it was last looked in.
  const [tried, setTried] = useState("");
  const [place, setPlace] = useState<SetupRestorePlace | null>(null);
  const [choice, setChoice] = useState<SetupRestoreChoice | null>(null);
  const [busy, setBusy] = useState(false);
  // Its red line and the place's reason under it: what to say, said in the
  // screen's language when drawn (lib/authLine.ts) — the language at the
  // foot of a setup carried to an account being added can change while
  // they show.
  const [error, setError] = useState<AuthText>("");
  const [codeAsked, setCodeAsked] = useState(setupCodeNeeded);
  const [phase, setPhase] = useState<Phase>("place");
  const [byAgent, setByAgent] = useState(false);
  const [syncFolders, setSyncFolders] = useState<SyncFolder[]>([]);
  // A restore being put together: how far it has got, and why one stopped in the place's own words.
  const [restoreProgress, setRestoreProgress] = useState<AdministratorBackupProgress | null>(null);
  const [failureReason, setFailureReason] = useState<AuthText>("");
  // A replica whose old server still sends to it was not taken over: the
  // restore pressed again, with the refusal still said, takes it over all the same.
  const [sendingSeen, setSendingSeen] = useState(false);
  const anyway = sendingSeen && Boolean(error) && choice === "replica";
  // What the replica lacks: nothing was restored yet, and pressed again it is restored without that.
  const [lacks, setLacks] = useState<AdministratorReplicaLacks | null>(null);
  const without = lacks && choice === "replica" ? lacks : null;
  const containerFolder = useSeenSetupStatus()?.containerFolder ?? "";
  const codeGiven = useSetupStart().codeGiven;
  const field = (name: string) => fields[name] ?? "";
  const change = (name: string, value: string) => {
    setFields((current) => ({ ...current, [name]: value }));
    setPlace(null);
    setChoice(null);
    setLacks(null);
    setError("");
  };

  useEffect(() => {
    let live = true;
    void listSyncFolders().then((found) => { if (live) setSyncFolders(found); }, () => undefined);
    return () => { live = false; };
  }, []);
  // A cloud folder chosen names its drive until the field takes the focus (cloudFolderShown.ts).
  const folderShown = useCloudFolderShown(field("folder"), syncFolders);

  // The server starts again on what was restored: once it says it is set up,
  // this browser signs in once with the restore's pass as the restored
  // server's owner, and the page opens afresh — at
  // the sign-in when the pass doesn't take. A server started again by hand is
  // waited for the same way. Signed in so, this window is the one that had
  // the server restored: a browser that used this address before keeps the
  // account's copies from the server it had, and opening on the restored
  // data takes it anew without asking when nothing here is unsent, as the
  // window that restores from Settings does (lib/dataEpoch.ts).
  useEffect(() => {
    if (phase === "place") return undefined;
    const deadline = phase === "restarting" ? Date.now() + RESTART_LIMIT_MS : Number.POSITIVE_INFINITY;
    let timer = 0;
    const open = () => {
      // The setup address would stay in the bar over the sign-in: the page opens at its start.
      const pass = takeSetupRestoreSignIn();
      if (!pass) {
        window.location.replace("/");
        return;
      }
      void api.setupRestoreSignIn(pass).then(async (session) => {
        saveSession(session);
        noteRestoreChosenHere(session.user.id, await readServerDataEpoch().catch(() => null));
      }, () => false).finally(() => window.location.replace("/"));
    };
    const look = () => {
      api.setupStatus().then((status) => {
        if (status.configured) open();
        // Its start couldn't open what the backup held, or another program held the data: nothing was restored, and the screen says so.
        else if (status.restoreFailed) {
          setPhase("place");
          setByAgent(false);
          setError(authWords(status.restoreFailedCause === "held" ? "authGate:setupRestoreHeldAtStart" : "authGate:setupRestoreRefusedAtStart"));
        }
        else if (Date.now() >= deadline) window.location.replace("/");
        else timer = window.setTimeout(look, RESTART_POLL_MS);
      }, () => {
        if (Date.now() < deadline) timer = window.setTimeout(look, RESTART_POLL_MS);
      });
    };
    timer = window.setTimeout(look, RESTART_POLL_MS);
    return () => window.clearTimeout(timer);
  }, [phase]);

  const input = (): SetupRestorePlaceInput => ({
    ...(setupCode.trim() ? { setupCode: setupCode.trim() } : {}),
    target,
    ...(target === "folder" ? { folder: field("folder") } : {}),
    ...(target === "webdav" ? { webdavUrl: field("webdavUrl"), webdavUsername: field("webdavUsername"), webdavPassword: field("webdavPassword") } : {}),
    ...(target === "s3" ? {
      s3Endpoint: field("s3Endpoint"), s3Region: field("s3Region"), s3Bucket: field("s3Bucket"), s3Prefix: field("s3Prefix"),
      s3AccessKey: field("s3AccessKey"), s3SecretKey: field("s3SecretKey"), s3PathStyle: pathStyle,
    } : {}),
    // One field opens sealed backups, whichever of the two it is.
    ...(secret.trim() ? { code: secret.trim(), password: secret } : {}),
  });

  function failed(cause: unknown, operation: Parameters<typeof productErrorLine>[1]): AuthLine {
    setSendingSeen(cause instanceof LeafenApiError && cause.code === administratorErrorCodes.replicaPrimarySending);
    if (cause instanceof LeafenApiError) {
      if (cause.code === administratorErrorCodes.replicaPrimarySending) return authWords("authGate:setupRestorePrimarySending");
      if (cause.code === administratorErrorCodes.replicaIncomplete) return authWords("serverConsole:restore.replicaIncomplete");
      // A code missing is asked for; a wrong one says so (productErrorLine). Either opens its field.
      if (cause.code === administratorErrorCodes.setupCodeRequired || cause.code === administratorErrorCodes.setupCodeInvalid) {
        setCodeAsked(true);
        if (cause.code === administratorErrorCodes.setupCodeRequired) return authWords("authGate:setupCodeRequired");
      }
      if (cause.code === administratorErrorCodes.setupClosed) return authWords("authGate:setupRestoreClosed");
      // A place missing, moved or not answering reads as one that can't be read, as before they had codes of their own.
      if (backupPlaceUnavailable(cause.code)) {
        if (target === "webdav" || target === "s3") return authWords("authGate:setupRestorePlaceUnreadable");
        return containerFolder ? authWords("authGate:setupRestoreFolderUnreadableContainer", { folder: containerFolder, context: serverComputerContext() })
          : authWords("authGate:setupRestoreFolderUnreadable");
      }
      if (cause.code === administratorErrorCodes.scheduledBackupNoSpace) return authWords("authGate:setupRestoreNoRoom");
      if (cause.code === administratorErrorCodes.scheduledBackupInputInvalid && target === "file") return authWords("authGate:setupRestoreFileNone");
      if (cause.code === administratorErrorCodes.scheduledBackupInputInvalid) return authWords("authGate:setupRestorePlaceInvalid");
      if (cause.code === administratorErrorCodes.scheduledBackupSnapshotUnavailable
        || cause.code === administratorErrorCodes.replicaUnavailable) return authWords("authGate:setupRestoreUnavailable");
      // Data a restore can't take says why, and what to do instead.
      if (cause.code === administratorErrorCodes.dataBeforeSchemaBaseline) return authWords("authGate:setupRestoreEarlierLeafen");
      if (cause.code === administratorErrorCodes.dataFromNewerLeafen) return authWords("authGate:setupRestoreNewerLeafen");
    }
    return productErrorLine(cause, operation);
  }

  async function find(event?: FormEvent) {
    event?.preventDefault();
    if (busy) return;
    setBusy(true);
    setError("");
    setFailureReason("");
    try {
      const found = await api.setupRestorePlace(input());
      setPlace(found);
      setTried(secret.trim());
      const file = found.files?.find((item) => !item.damaged);
      const first = found.replica.present && found.replica.readable ? "replica" : found.snapshots.find((item) => item.readable)?.name ?? (file && setupRestoreFileChoice(file));
      setChoice(first ?? null);
    } catch (cause) {
      setError(failed(cause, "administratorScheduledBackup.read"));
      setFailureReason(authLine((say) => backupRefusalDetails(cause, say)));
    } finally {
      setBusy(false);
    }
  }

  // A backup file sent from this device: what it is, found as one in a place is.
  function sent(file: SetupRestoreFile | null) {
    if (!file) {
      setError(authWords("authGate:setupRestoreFileNone"));
      return;
    }
    setPlace({ replica: { present: false, owner: "", ownerOrigin: "", lastChangeAt: "", sealed: false, readable: false }, snapshots: [], files: [file] });
    setChoice(file.damaged ? null : setupRestoreFileChoice(file));
  }

  function stopped({ code, message, reason, cause, lacks: lacking }: SetupRestoreFailure) {
    setError(failed(new LeafenApiError(code, 422, "", message), "administratorScheduledBackup.restore"));
    setFailureReason(authLine((say) => backupFailureDetails(reason, cause, code, say)));
    if (lacking) setLacks(lacking);
  }

  async function restore() {
    if (busy || !choice) return;
    setBusy(true);
    setError("");
    setFailureReason("");
    try {
      const result = await api.setupRestore({ ...input(), choice, ...(anyway ? { takeOver: true } : {}), ...(without ? { withoutMissing: true } : {}) });
      if (result.failure) {
        stopped(result.failure);
        return;
      }
      keepSetupRestoreSignIn(result.signIn);
      // Still being put together, it is followed here with its progress
      // (2026-11-22: a large backup was cut off at the 30-second answer limit).
      if (result.watch) {
        setRestoreProgress(result.progress ?? null);
        const followed = await followSetupRestore(result.watch, setRestoreProgress);
        setRestoreProgress(null);
        if (followed.failure) {
          stopped(followed.failure);
          return;
        }
      }
      await restored(result.restart);
    } catch (cause) {
      setError(failed(cause, "administratorScheduledBackup.restore"));
      setFailureReason(authLine((say) => backupRefusalDetails(cause, say)));
    } finally {
      setBusy(false);
    }
  }

  // The server starts again on what was restored: by itself, from the app's
  // window on its own server, or when the person starts it again — a phone
  // app, or the app's window on another server, doesn't run the server it
  // shows (canRestartPackagedServer).
  async function restored(restart: "automatic" | "manual") {
    if (restart === "automatic") {
      setPhase("restarting");
    } else if (canRestartPackagedServer()) {
      setPhase("restarting");
      await restartPackagedServer();
    } else {
      setPhase("manual");
    }
  }

  async function pickFolder() {
    const chosen = await chooseServerFolder(t("setupRestoreChooseFolder")).catch(() => null);
    if (chosen) change("folder", chosen);
  }

  const errorLine = error ? <p className={styles.error} role="alert" aria-live="assertive">{sayAuthLine(error)}</p> : null;
  if (phase !== "place") {
    return (
      <div className={styles.form} data-setup-restore>
        <div className={styles.notice}>
          <strong>{t("setupRestoreTitle")}</strong>
          {/* Who comes in once it's back: this browser, or Leafen's own app (thisWindowWords.ts);
              started again by closing this app only where it runs the server. */}
          <p role="status">{t(phase === "restarting"
            ? thisWindowKey("authGate:setupRestoreRestarting", "authGate:setupRestoreRestartingApp")
            : canRestartPackagedServer() ? "authGate:setupRestoreManualApp"
              : thisWindowKey("authGate:setupRestoreManual", "authGate:setupRestoreManualAppElsewhere"))}</p>
        </div>
      </div>
    );
  }
  if (byAgent) {
    return <SetupRestoreAgent setupCode={setupCode} onBack={() => setByAgent(false)}
      onRestored={(restart) => void restored(restart).catch(() => setPhase("manual"))} />;
  }
  const sealedLeft = Boolean(place && ((place.replica.present && !place.replica.readable) || place.snapshots.some((item) => item.sealed && !item.readable && !item.damaged)));
  const opening = Boolean(place && sealedLeft && secret.trim());
  // Given something that opens none of them, or some and not the others, the field and the ones left say so.
  const opened = Boolean(place && ((place.replica.sealed && place.replica.readable) || place.snapshots.some((item) => item.sealed && item.readable)));
  const wrong = sealedLeft && tried !== "" && !opened && secret.trim() === tried;
  const shut = tried && opened ? "setupRestoreSealedOther" : "setupRestoreUnreadable";
  const time = (value: string) => (value ? displayDateTime(value) : "");
  // A field's value, from one place: the folder's as folderShown has it (a cloud
  // drive's name until the field is clicked, with its focus handlers), the others their text.
  const textField = (name: string, label: string, type = "text", placeholder?: string) => (
    <label className={own.field} key={name}>
      <span className={styles.label}>{label}</span>
      <input className={styles.input} type={type} placeholder={placeholder} disabled={busy} autoComplete="off" spellCheck={false}
        onChange={(event) => change(name, event.target.value)} data-setup-restore-field={name}
        {...(name === "folder" ? folderShown : { value: field(name) })} />
    </label>
  );
  return (
    <form className={styles.form} noValidate onSubmit={(event) => void find(event)} data-setup-restore>
      <div className={styles.notice}>
        <strong>{t("setupRestoreTitle")}</strong>
        <p>{t("setupRestoreBody")}</p>
      </div>
      <span className={styles.label}>{t("setupRestorePlace")}</span>
      <AppSelect aria-label={t("setupRestorePlace")} className={styles.choice} value={target} disabled={busy}
        onChange={(event) => { setTarget(TARGETS.find((one) => one === event.target.value) ?? "folder"); setPlace(null); setChoice(null); setError(""); }}>
        <option value="folder">{containerFolder ? t("setupRestoreFolderContainer") : t("setupRestoreFolder", { context: serverComputerContext() })}</option>
        <option value="file">{t("setupRestoreFile")}</option>
        <option value="webdav">{t(BACKUP_PLACE_TARGET_LABELS.webdav)}</option>
        <option value="s3">{t(BACKUP_PLACE_TARGET_LABELS.s3)}</option>
      </AppSelect>
      {target === "folder" ? (
        <>
          {syncFolders.length ? (
            <div className={own.syncFolders}>
              {syncFolders.map((folder) => (
                <button key={folder.path} type="button" className={own.row} disabled={busy} data-chosen={field("folder") === folder.path || undefined}
                  onClick={() => change("folder", folder.path)} data-setup-restore-sync-folder={folder.service}>
                  <span>{SYNC_SERVICE_NAMES[folder.service]}{folder.account ? ` · ${folder.account}` : ""}</span>
                  <small title={folder.path}>{syncFolderPlace(folder)}</small>
                </button>
              ))}
            </div>
          ) : null}
          {textField("folder", t("setupRestoreFolderPath"), "text", containerFolder || undefined)}
          <p className={styles.fieldHelp}>{containerFolder ? t("setupRestoreFolderHelpContainer", { folder: containerFolder, context: serverComputerContext() }) : t("setupRestoreFolderHelp")}</p>
          {canChooseServerFolder() ? (
            <button type="button" className={styles.secondary} disabled={busy} onClick={() => void pickFolder()}>{t("setupRestoreChooseFolder")}</button>
          ) : null}
        </>
      ) : target === "file" ? (
        <SetupRestoreFilePicker setupCode={setupCode} disabled={busy} onFound={sent}
          onSending={() => { setPlace(null); setChoice(null); setError(""); setFailureReason(""); }}
          onRefused={(cause) => { setError(failed(cause, "administratorScheduledBackup.read")); setFailureReason(authLine((say) => backupRefusalDetails(cause, say))); }} />
      ) : (
        // A WebDAV server's or storage's fields, named and in order as Settings asks for them (lib/backupPlaceFields.ts).
        <>
          {BACKUP_PLACE_FIELDS[target].map((place) => textField(place.name, t(place.label), place.type, backupPlacePlaceholder(place, t)))}
          {target === "s3" ? (
            <SettingSwitch title={t(BACKUP_PLACE_PATH_STYLE)} on={pathStyle} disabled={busy}
              onChange={(on) => { setPathStyle(on); setPlace(null); setChoice(null); setError(""); }} control={{ "data-setup-restore-path-style": "" }} />
          ) : null}
        </>
      )}
      {codeAsked ? (
        <label className={own.field}>
          <span className={styles.label}>{t("setupCode")}</span>
          <input className={styles.input} type="text" value={setupCode} disabled={busy} autoComplete="one-time-code" {...SETUP_CODE_KEYBOARD}
            onChange={(event) => { setSetupCode(event.target.value); setError(""); }} data-setup-restore-code />
        </label>
      ) : null}
      {/* A server given a code at its start says where that code is, as the setup's own field does. */}
      {codeAsked && codeGiven ? <SetupCodePlace /> : null}
      {place ? (
        <div className={own.found} data-setup-restore-found>
          {!place.replica.present && !place.snapshots.length && !place.files?.length ? <p className={styles.fieldHelp}>{t("setupRestoreNone")}</p> : null}
          {place.replica.present ? (
            <button type="button" className={own.row} disabled={busy || !place.replica.readable} aria-pressed={choice === "replica"}
              data-chosen={choice === "replica" || undefined} onClick={() => setChoice("replica")} data-setup-restore-choice="replica">
              <span>{place.replica.ownerOrigin
                ? t("setupRestoreReplicaOf", { address: place.replica.ownerOrigin }) : t("setupRestoreReplica")}</span>
              {/* Its last change shows where the server could read it. */}
              {!place.replica.readable ? <small>{t(shut)}</small>
                : place.replica.lastChangeAt ? <small>{t("setupRestoreLastChange", { time: time(place.replica.lastChangeAt) })}</small> : null}
            </button>
          ) : null}
          {place.snapshots.map((snapshot) => (
            <button key={snapshot.name} type="button" className={own.row} disabled={busy || !snapshot.readable} aria-pressed={choice === snapshot.name}
              data-chosen={choice === snapshot.name || undefined} onClick={() => setChoice(snapshot.name)} data-setup-restore-choice={snapshot.name}>
              <span>{backupSnapshotLabel(snapshot, place.snapshots)}</span>
              <small>{t(snapshot.readable ? "setupRestoreSnapshot" : snapshot.damaged ? "setupRestoreDamaged" : shut)}</small>
            </button>
          ))}
          {place.files?.map((file) => (
            <button key={file.name} type="button" className={own.row} disabled={busy || file.damaged} aria-pressed={choice === setupRestoreFileChoice(file)}
              data-chosen={choice === setupRestoreFileChoice(file) || undefined} onClick={() => setChoice(setupRestoreFileChoice(file))} data-setup-restore-choice={setupRestoreFileChoice(file)}>
              <span>{time(file.createdAt) || file.name}</span>
              <small>{file.damaged ? t("setupRestoreFileDamaged") : t("setupRestoreFileRow", { name: file.name, size: formatFileSize(file.bytes) })}</small>
            </button>
          ))}
          {sealedLeft ? (
            <>
              <p className={styles.fieldHelp}>{t("setupRestoreSealed")}</p>
              <SetupRestoreSecret value={secret} disabled={busy} wrong={wrong} onChange={(value) => { setSecret(value); setError(""); }} />
            </>
          ) : null}
        </div>
      ) : null}
      {errorLine}
      {error && sayAuthLine(failureReason) ? <p className={styles.fieldHelp} data-setup-restore-reason>{sayAuthLine(failureReason)}</p> : null}
      {without && !busy ? <ReplicaLacks lacks={without} /> : null}
      {restoreProgress ? <BackupProgressLine progress={restoreProgress} /> : null}
      {place && choice && !(without && !without.restorable) ? (
        <button className={styles.primary} type="button" disabled={busy} onClick={() => void restore()} data-setup-restore-confirm>
          {busy ? t("setupRestoreWorking") : anyway ? t("setupRestoreTakeOverAnyway")
            : without ? t(`serverConsole:${replicaWithoutLabel(without)}`) : t("setupRestoreConfirm")}
        </button>
      ) : null}
      {/* One main button at a time: once a backup is chosen it is "복원", and looking
          again shows only to open sealed ones or when nothing here can be chosen —
          changing a field already clears what was found. */}
      {target !== "file" && (opening || !place || !choice) ? (
        <button className={place && choice ? styles.secondary : styles.primary} type="submit" disabled={busy} data-setup-restore-find>
          {busy && !place ? t("setupRestoreFinding") : opening ? t("setupRestoreOpenSealed")
            : place ? t("setupRestoreFindAgain") : t("setupRestoreFind")}
        </button>
      ) : null}
      <div className={styles.otherWay}>
        <button className={styles.outlined} type="button" disabled={busy} onClick={() => { setError(""); setByAgent(true); }}
          aria-describedby="setup-restore-agent-note" data-setup-restore-agent-open>{t("setupRestoreAgentOpen")}</button>
        <p id="setup-restore-agent-note" className={styles.otherWayNote}>{t("setupRestoreAgentOpenNote")}</p>
      </div>
      <button className={styles.linkButton} type="button" onClick={onBack} disabled={busy} data-setup-restore-back>{t("setupRestoreBack")}</button>
    </form>
  );
}
