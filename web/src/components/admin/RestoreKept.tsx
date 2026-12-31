import { useTranslation } from "react-i18next";
import { api } from "../../api";
import type { AdministratorRestoreAside, AdministratorScheduledBackup as Schedule } from "../../administratorWire.generated";
import type { Session } from "../../types";
import { confirmAction } from "@/components/ConfirmActionDialog";
import { displayDateTime } from "@/lib/displayDate";
import { formatFileSize } from "../database/files";
import { serviceDataName } from "./serviceDataName";
import styles from "./AdministratorSettingsPage.module.css";
import dataStyles from "./AdministratorDataManagement.module.css";

const when = (value: string) => displayDateTime(value) || value;

/**
 * The data a takeover or a restore put aside on the server (server:
 * restore_kept_aside.go): when, how large it is, until when it stays, and a way
 * to let go of it sooner. What a takeover put aside may be the only copy there
 * is, so it is said and stays through backups; what was put aside under a legal
 * hold stays until it is deleted here.
 */
export function RestoreKept({ session, kept, held, locked, run }: {
  session: Session;
  kept: AdministratorRestoreAside[];
  /** A legal hold is in force on the server: what was put aside under one isn't deleted meanwhile. */
  held: boolean;
  locked: boolean;
  run: (action: () => Promise<{ schedule: Schedule }>) => Promise<void>;
}) {
  const { t } = useTranslation("serverConsole");
  async function letGo(aside: AdministratorRestoreAside) {
    if (!await confirmAction({ message: t("restore.keptDeleteTitle"), detail: t("restore.keptDeleteBody", { time: when(aside.at) }),
      confirmLabel: t("restore.keptDelete"), danger: true })) return;
    await run(() => api.deleteRestoreKept(session, aside.folder));
  }
  if (kept.length === 0) return null;
  return (
    <div className={styles.emailProviderBlock} data-restore-kept>
      <div className={styles.organizationSubhead}><span>{t("restore.keptTitle")}</span></div>
      {kept.some((aside) => aside.legalHold) ? <p className={styles.emailProviderMeta} data-restore-kept-legal-hold>{t("restore.keptLegalHold")}</p> : null}
      {kept.some((aside) => aside.tookOver) ? <p className={styles.emailProviderMeta}>{t("restore.keptTookOver")}</p> : null}
      <ul className={dataStyles.summary}>
        {kept.map((aside) => (
          <li key={aside.folder} className={dataStyles.summaryRow} data-restore-kept-folder={aside.folder}>
            <span>
              {[aside.service ? serviceDataName(aside.service, t) : "", t("restore.keptRow", { time: when(aside.at) }), aside.bytes ? formatFileSize(aside.bytes) : "",
                aside.legalHold ? t("restore.keptHeld") : t(aside.untilBackup ? "restore.keptUntilBackup" : "restore.keptUntil", { time: when(aside.until) })].filter(Boolean).join(" · ")}
            </span>
            <button type="button" className={styles.secondaryButton} disabled={locked || (held && aside.legalHold)} onClick={() => void letGo(aside)} data-restore-kept-delete>
              {t("restore.keptDelete")}
            </button>
          </li>
        ))}
      </ul>
    </div>
  );
}
