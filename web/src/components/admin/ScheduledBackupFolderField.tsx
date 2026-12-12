import { useTranslation } from "react-i18next";
import { deviceFolderName, pickedFoldersOnly } from "../../lib/deviceFolder";
import { useCloudFolderShown } from "@/lib/cloudFolderShown";
import { chooseFolderForServer, useServerFolders } from "@/lib/serverFolders";
import type { Session } from "../../types";
import styles from "./AdministratorSettingsPage.module.css";
import { SettingField, SettingRow } from "./AdministratorSettingRows";
import { ownWords } from "@/lib/textDirection";

/**
 * The backup folder's field, as where the server runs takes one: on a
 * computer a path typed (with "폴더 선택…" beside it on the desktop app's own
 * server, in a browser the app opened on its computer — serverFolders.ts);
 * on a phone's own server a folder picked with the phone's
 * picker, shown by its name with the button that picks it, as there is no
 * path to type there (2026-11-21: the phone showed a Mac path's example and
 * a button that did nothing). Another server's folder is typed as it names
 * it. A saved folder that holds another server's backups says so under it:
 * they stay as they are, and the number kept counts this server's alone.
 */
export function ScheduledBackupFolderField({ session, folder, placeholder, help, disabled, busy, choosable, invalid, onChange, others }: {
  session: Session;
  folder: string;
  placeholder: string;
  help: string;
  disabled: boolean;
  busy: boolean;
  /** Whether picking applies here (not when the environment sets the place). */
  choosable: boolean;
  /** The refused field's marks, while the status line refuses it. */
  invalid: Record<string, unknown>;
  onChange: (folder: string) => void;
  /** How many backups another server made the saved folder holds. */
  others: number;
}) {
  const { t } = useTranslation("serverConsole");
  // A cloud folder names its drive until the field takes the focus (cloudFolderShown.ts).
  const serverFolders = useServerFolders(session);
  // Its value: the path, or a cloud folder's drive name until it is focused.
  const shown = useCloudFolderShown(folder, serverFolders.folders);

  async function pick() {
    const chosen = await chooseFolderForServer(session, t("schedule.chooseTitle")).catch(() => null);
    if (chosen) onChange(chosen);
  }

  const othersNote = others > 0 ? (
    <p className={styles.settingNote} role="note" data-scheduled-backup-other-server={others}>
      {t("schedule.otherServerSnapshots", { count: others })}
    </p>
  ) : null;
  const picked = deviceFolderName(folder);
  if (pickedFoldersOnly() || picked !== null) {
    return (
      <>
        <SettingRow title={t("schedule.folder")} description={picked || folder || t("schedule.noFolderPicked")}
          data-scheduled-backup-device-folder="">
          {choosable && pickedFoldersOnly() ? (
            <button type="button" className={styles.secondaryButton} onClick={() => void pick()} disabled={disabled}
              data-scheduled-backup-choose {...invalid}>
              {t("schedule.choose")}
            </button>
          ) : <span />}
        </SettingRow>
        <p className={styles.settingNote}>{help}</p>
        {othersNote}
      </>
    );
  }
  return (
    <>
      <SettingField title={t("schedule.folder")} description={help}>
        <input placeholder={placeholder} disabled={disabled}
          maxLength={4096} spellCheck={false} onChange={(event) => onChange(event.target.value)}
          data-scheduled-backup-folder {...ownWords("ltr")} {...invalid} {...shown} />
      </SettingField>
      {choosable && serverFolders.chooses ? (
        <div>
          <button type="button" className={styles.secondaryButton} onClick={() => void pick()} disabled={busy}
            data-scheduled-backup-choose>
            {t("schedule.choose")}
          </button>
        </div>
      ) : null}
      {othersNote}
    </>
  );
}
