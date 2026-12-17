import { useTranslation } from "react-i18next";
import { AppRowIcon } from "@/components/admin/AppRowIcon";
import { formatFileSize } from "@/components/database/files";
import buttons from "@/components/admin/AdministratorSettingsPage.module.css";
import styles from "./ServiceRow.module.css";

/**
 * One service of the server in a line: its mark and name, whether it runs,
 * how many people use it and what it stores, and "열기", which goes to the
 * service itself. Every service the server runs — the pages, the messenger,
 * the drive, an app the platform has installed — is drawn by this one line,
 * so the services read alike; what is inside a service is managed in the
 * service, not here. A mark that isn't there or doesn't load is the first
 * letter of the name.
 */
export function ServiceRow({ id, name, icon, state, people, storageBytes, onOpen }: {
  id: string;
  name: string;
  /** The service's own picture, an address of the server's. */
  icon: string;
  state: string;
  people: number;
  storageBytes: number;
  onOpen: () => void;
}) {
  const { t } = useTranslation("serverConsole");
  return (
    <div className={styles.row} data-server-service={id}>
      <AppRowIcon name={name} iconUrl={icon} className={styles.mark} />
      <span className={styles.text}>
        <span className={styles.name}>{name}</span>
        <span className={styles.facts}>
          <span className={styles.state} data-service-state={state}>
            <span className={styles.stateDot} aria-hidden="true" />
            {t(state === "running" ? "services.state.running" : "services.state.other")}
          </span>
          <span aria-hidden="true">·</span>
          <span data-service-people={people}>{t("services.people", { count: people })}</span>
          <span aria-hidden="true">·</span>
          <span data-service-storage={storageBytes}>{t("services.storage", { size: formatFileSize(storageBytes) })}</span>
        </span>
      </span>
      <button type="button" className={`${buttons.secondaryButton} ${styles.open}`} data-server-service-open={id}
        aria-label={t("services.openNamed", { name })} onClick={onOpen}>
        {t("services.open")}
      </button>
    </div>
  );
}
