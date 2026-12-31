import { useId } from "react";
import { useTranslation } from "react-i18next";
import type {
  AdministratorBackupProgress as Progress,
  AdministratorReplicaLacks,
  AdministratorScheduledBackupSnapshot as Snapshot,
} from "../../administratorWire.generated";
import type { Session } from "../../types";
import dialogStyles from "../WorkspaceCreateDialog.module.css";
import { styles as settingsStyles } from "../account/accountSettingsStyles";
import dataStyles from "./AdministratorDataManagement.module.css";
import { BackupProgressLine } from "./BackupProgress";
import { ReplicaLacks, replicaWithoutLabel } from "./ReplicaLacks";
import { ServerChangeWindow } from "./ServerChangeWindow";
import { AppsGoingBack } from "./ServiceDataRestore";

/** What the window asks about: a backup, the continuous replica, a service's data alone, or undoing the last restore. */
export type RestoreAsk = { kind: "restore"; snapshot: Snapshot } | { kind: "undo" } | { kind: "replica"; label: string }
  | { kind: "service"; service: string; named: string; snapshot: Snapshot };

/** The window a restore is confirmed in, and followed in until its backup is together. */
export function BackupRestoreDialog({ session, ask, undoKeeps, held, anyway, lacks, label, manual, busy, progress, error, reason, onClose, onConfirm }: {
  session: Session;
  ask: RestoreAsk;
  /** Undoing a takeover keeps what changed since aside, as the takeover kept what was here. */
  undoKeeps: boolean;
  /** A legal hold is in force in what is put aside: it stays until someone deletes it. */
  held: boolean;
  /** Its confirmation takes the replica over from a server still sending to it. */
  anyway: boolean;
  /** What the replica lacks: its confirmation restores it without that. */
  lacks: AdministratorReplicaLacks | null;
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
  const { t } = useTranslation("serverConsole");
  const undo = ask.kind === "undo";
  const wordsId = useId();
  return (
    <ServerChangeWindow wordsId={wordsId} busy={busy} onClose={onClose} data-backup-restore-dialog=""
      title={undo ? t("restore.undoTitle")
        : ask.kind === "service" ? t("restore.serviceConfirmTitle", { service: ask.named }) : t("restore.confirmTitle")}
      // A replica no moment of a database can be put back from leaves nothing to go on with.
      action={lacks && !lacks.restorable ? null : (
        <button type="button" className={settingsStyles.dangerButton} onClick={onConfirm} disabled={busy}
          data-backup-restore-confirm>
          {busy ? t("restore.preparing") : undo ? t("restore.undoConfirm") : anyway ? t("restore.replicaTakeOverAnyway")
            : lacks ? t(replicaWithoutLabel(lacks)) : t("restore.confirm")}
        </button>
      )}>
      <p id={wordsId} className={dialogStyles.message}>{undo
        ? t(undoKeeps ? "restore.undoBodyTookOver" : held ? "restore.undoBodyHeld" : "restore.undoBody")
        : ask.kind === "replica" ? t("restore.replicaConfirmBody", { name: label })
          : ask.kind === "service" ? t("restore.serviceConfirmBody", { service: ask.named, time: label })
            : t(ask.snapshot.otherCopy ? "restore.confirmBodyOtherCopy" : ask.snapshot.otherServer ? "restore.confirmBodyOtherServer" : "restore.confirmBody", { time: label })}</p>
      {held ? <p className={dialogStyles.message} data-restore-legal-hold>{t("restore.legalHold")}</p> : null}
      {ask.kind === "service" ? <AppsGoingBack session={session} service={ask.service} /> : null}
      <p className={dialogStyles.message}>{manual ? t("restore.restartInApp") : t("restore.restartAutomatic")}</p>
      {progress ? <BackupProgressLine progress={progress} /> : null}
      {error ? <p className={dataStyles.live} data-error="true" role="alert">{error}</p> : null}
      {error && reason ? <p className={dataStyles.live} data-backup-restore-reason>{reason}</p> : null}
      {lacks ? <ReplicaLacks lacks={lacks} /> : null}
    </ServerChangeWindow>
  );
}
