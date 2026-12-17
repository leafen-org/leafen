import type { ReactNode } from "react";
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
 * letter of the name. A service its administrator turned off says so alone —
 * what it keeps isn't read while it is off — and has no "열기"; the switch
 * that turns a service on or off ends its line.
 */
export function ServiceRow({ id, name, icon, state, people, storageBytes, onOpen, control }: {
  id: string;
  name: string;
  /** The service's own picture, an address of the server's. */
  icon: string;
  state: string;
  people: number;
  storageBytes: number;
  /** Goes to the service; none while it is off. */
  onOpen?: () => void;
  /** Its switch, for a service its administrators turn on or off. */
  control?: ReactNode;
}) {
  const { t } = useTranslation("serverConsole");
  const off = state === "off";
  return (
    <div className={styles.row} data-server-service={id}>
      <AppRowIcon name={name} iconUrl={icon} className={styles.mark} />
      <span className={styles.text}>
        <span className={styles.name}>{name}</span>
        <span className={styles.facts}>
          <span className={styles.state} data-service-state={state}>
            <span className={styles.stateDot} aria-hidden="true" />
            {t(state === "running" ? "services.state.running" : off ? "services.state.off" : "services.state.other")}
          </span>
          {off ? null : <>
            <span aria-hidden="true">·</span>
            <span data-service-people={people}>{t("services.people", { count: people })}</span>
            <span aria-hidden="true">·</span>
            <span data-service-storage={storageBytes}>{t("services.storage", { size: formatFileSize(storageBytes) })}</span>
          </>}
        </span>
      </span>
      {onOpen && !off ? (
        <button type="button" className={`${buttons.secondaryButton} ${styles.open}`} data-server-service-open={id}
          aria-label={t("services.openNamed", { name })} onClick={onOpen}>
          {t("services.open")}
        </button>
      ) : null}
      {control}
    </div>
  );
}
