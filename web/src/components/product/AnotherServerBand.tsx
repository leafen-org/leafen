import { useTranslation } from "react-i18next";
import { goOnWithServerHere } from "../../../../shared-web/src/commonSignIn";
import styles from "../admin/BackupFailureNotice.module.css";
import css from "./AnotherServerBand.module.css";

/**
 * The band while another server answers at this address: the sign-in and what
 * isn't saved yet stay on this device and go on by themselves once the server
 * is back, and whoever wants the one that is here goes on with it
 * (lib/anotherServer.ts). `over` a screen that keeps no place for a band.
 */
export function AnotherServerBand({ over = false }: { over?: boolean }) {
  const { t } = useTranslation("app");
  const text = t("serverMoved.another");
  return (
    <div className={over ? `${styles.notice} ${css.over}` : styles.notice} role="alert" data-another-server>
      <span className={styles.text} title={text}>{text}</span>
      <button type="button" className={styles.action} onClick={goOnWithServerHere}>{t("serverMoved.anotherGo")}</button>
    </div>
  );
}
