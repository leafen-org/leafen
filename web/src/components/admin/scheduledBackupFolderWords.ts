import { administratorErrorCodes } from "../../administratorWire.generated";
import { LeafenApiError } from "../../apiTransport";
import { productErrorMessage } from "../../lib/productErrorPresentation";
import { serverComputerContext } from "../../lib/serverComputer";
import { joinSentences } from "../../lib/sentenceGap";

type Translate = (key: string, options?: Record<string, unknown>) => string;

/** Whether `folder` is the container's backups folder or one in it. */
function inContainerFolder(folder: string, containerFolder: string) {
  const path = folder.trim().replace(/\/+$/u, "");
  return path === containerFolder || path.startsWith(`${containerFolder}/`);
}

/**
 * The backup folder field's example, help and refusal, fitting where the
 * server runs: on a computer, a folder of that computer; in a container
 * (`containerFolder`, the folder Leafen's image mounts for backups —
 * scheduled_backup_targets.go), that folder, and a refused path says the
 * server runs in a container and names it (2026-11-18: a Docker server's
 * screen gave a Mac path as its example and refused one without saying why).
 * A path in the container's folder refused still gets the plain refusal,
 * which says the folder it goes in must be there. The example is a path
 * as the server's system writes one: a Windows path on a Windows server
 * (`windowsFolders`), whatever the browser it is set from (2026-12-06: the
 * Windows app gave a Mac path as its example).
 */
export function scheduledBackupFolderWords(t: Translate, containerFolder: string, noKeptFolder = false, windowsFolders = false) {
  const plainRefusal = t("schedule.folderInvalid");
  // A container with no volume for backups: a folder there goes with the next deploy (backupFolderKept).
  if (!containerFolder && noKeptFolder) {
    return { placeholder: "", help: t("schedule.helpNoKeptFolder"), refusals: [plainRefusal], refusal: () => plainRefusal };
  }
  if (!containerFolder) {
    return { placeholder: t(windowsFolders ? "schedule.folderPlaceholderWindows" : "schedule.folderPlaceholder"), help: t("schedule.help"),
      refusals: [plainRefusal], refusal: () => plainRefusal };
  }
  const containerRefusal = t("schedule.folderInvalidContainer", { folder: containerFolder });
  return {
    placeholder: containerFolder, help: t("schedule.helpContainer", { folder: containerFolder, context: serverComputerContext() }),
    refusals: [plainRefusal, containerRefusal],
    refusal: (folder: string) => inContainerFolder(folder, containerFolder) ? plainRefusal : containerRefusal,
  };
}

/** That a place off the server's computer needs a recovery code or a password first. */
export function protectionRequiredText(t: Translate) {
  return t("protection.required", { context: serverComputerContext() });
}

/** What a refused save, backup or move says; a refused folder in the words of where the server runs. */
export function scheduleMessage(error: unknown, t: Translate, folder = "", containerFolder = "") {
  if (error instanceof LeafenApiError) {
    if (error.code === administratorErrorCodes.scheduledBackupFolderInvalid) {
      return scheduledBackupFolderWords(t, containerFolder).refusal(folder);
    }
    if (error.code === administratorErrorCodes.scheduledBackupWebDAVInvalid) return t("schedule.webdavInvalid");
    if (error.code === administratorErrorCodes.scheduledBackupWebDAVUnauthorized) return t("schedule.webdavUnauthorized");
    if (error.code === administratorErrorCodes.scheduledBackupS3Invalid) return t("schedule.s3Invalid");
    if (error.code === administratorErrorCodes.scheduledBackupS3Unauthorized) return t("schedule.s3Unauthorized");
    if (error.code === administratorErrorCodes.scheduledBackupS3KeysMissing) return t("schedule.s3KeysMissing");
    if (error.code === administratorErrorCodes.scheduledBackupWebDAVCredentialsMissing) return t("schedule.webdavCredentialsMissing");
    if (error.code === administratorErrorCodes.scheduledBackupConflict) return t("schedule.conflict");
    if (error.code === administratorErrorCodes.scheduledBackupSetByEnvironment) return t("schedule.setByEnvironment");
    if (error.code === administratorErrorCodes.backupProtectionRequired) return protectionRequiredText(t);
    // Backups off take the replica with them, and its standby couldn't be told.
    if (error.code === administratorErrorCodes.standbyUntold) return t("replication.standbyUntold");
  }
  return productErrorMessage(error, "administratorScheduledBackup.save");
}

/** The unsaved schedule's line, and that saving starts it where it will: sentences joined as their language joins them. */
export function unsavedScheduleText(t: Translate, startsOnSave: boolean) {
  return startsOnSave ? joinSentences([t("shell.unsaved"), t("schedule.startsOnSave")]) : t("shell.unsaved");
}
