import { useTranslation } from "react-i18next";
import styles from "../AuthGate.module.css";
import hint from "./AdministratorWayBack.module.css";
import { ServerOwnerCommand, SetupLinkPlaces } from "./SetupLinkPlaces";

/**
 * A server install's way back for its administrator with no device signed
 * in, shown while the server has a
 * one-time code for them — which it makes only for a sign-in page opened on
 * its own network (administrator_sign_in_code.go). It comes after the ways
 * that need nothing of the server: a signed-in device's
 * code, said under "코드로 로그인", and "AI로 로그인" for a connected agent;
 * so its one line is for whom has neither. Folded under "방법 보기": the one
 * command that prints only the code, where to click on a NAS or a desktop,
 * the words to ask an agent that runs the server, and the ten minutes —
 * never a bare "find it in the server's log".
 */
export function AdministratorWayBack() {
  const { t } = useTranslation("authGate");
  return (
    <div className={hint.hint} data-auth-server-log-code>
      <p className={styles.fieldHelp}>{t("administratorCodeHint")}</p>
      <details className={`${styles.moreHelp} ${hint.how}`} data-auth-server-log-code-how>
        <summary>{t("serverLogCodeHow")}</summary>
        <p>{t("administratorCodeRun")}</p>
        <SetupLinkPlaces what="code" />
        <p>{t("administratorCodeAgent")}</p>
        <p>{t("serverLogCodeEnter")}</p>
        {/* The administrator left, as on a server restored from an old backup: another account takes their place. */}
        <p>{t("ownerLostHint")}</p>
        <ServerOwnerCommand />
      </details>
    </div>
  );
}
