import { useTranslation } from "react-i18next";
import type { AdministratorDamagedFile } from "../../administratorWire.generated";
import type { Session } from "../../types";
import styles from "./AdministratorSettingsPage.module.css";
import { SettingRow } from "./AdministratorSettingRows";
import { useServiceDataName } from "./ServiceDataRestore";

/**
 * Restore and move's first section while the check a server makes of its data
 * files after it starts found one damaged, a line for each: which file, the
 * way back, and what SQLite's check found. Nothing while all are whole. The
 * band over the app opens this page (BackupFailureNotice).
 */
export function DataDamageLines({ session, files }: { session: Session; files: readonly AdministratorDamagedFile[] | undefined }) {
  const { t } = useTranslation("serverConsole");
  const serviceName = useServiceDataName(session, files?.map((file) => ({ service: file.service })));
  if (!files?.length) return null;
  const way = (file: AdministratorDamagedFile) => file.service === "documents" ? t("damage.documents")
    : file.service === "" ? t("damage.log") : t("damage.service", { service: serviceName(file.service) });
  return (
    <section className={styles.section} aria-labelledby="administrator-data-damage-title" data-data-damage>
      <div id="administrator-data-damage-title" className={styles.sectionTitle}>{t("damage.title")}</div>
      <div className={styles.settingRows}>
        {files.map((file) => (
          <SettingRow key={file.file} title={file.file} data-data-damage-file={file.file}
            description={<>{way(file)}{file.found[0] ? <><br />{t("damage.found", { found: file.found[0] })}</> : null}</>}>
            <span />
          </SettingRow>
        ))}
      </div>
    </section>
  );
}
