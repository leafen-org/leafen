import type { TFunction } from "i18next";
import { useTranslation } from "react-i18next";
import styles from "../AuthGate.module.css";
import guide from "./SetupOutsideGuide.module.css";
import { heldParens } from "@/lib/heldParens";
import { isPhoneApp } from "@/lib/packagedOrigins";
import { thisServerHost } from "@/lib/deviceCodeRefusal";

/**
 * The code step's lines under its title, the step's own: where a code comes
 * from, and this server's address, as the window that shows a code names its
 * server under the QR — a code works only on the server that gave it, and
 * every server's codes look alike (lib/deviceCodeRefusal.ts).
 */
export function deviceCodeHint(t: TFunction) {
  const address = thisServerHost();
  return (
    <>
      <p>{heldParens(t("authGate:deviceCodeHint"))}</p>
      {address ? <p data-auth-device-code-server>{t("authGate:deviceCodeServer", { address })}</p> : null}
    </>
  );
}

/**
 * The code step's "로그인된 기기가 없나요?", folded under its field: a person
 * asks an administrator for a one-time code; only the one running the server
 * has a command to run, folded once more, said in a line and the command on
 * its own (no command up front, one thing a line). The phone app leaves that
 * command out, a computer's to run.
 */
export function NoDeviceHelp() {
  const { t } = useTranslation("authGate");
  return (
    <details className={styles.moreHelp} data-auth-no-device>
      <summary>{t("deviceCodeNoDevice")}</summary>
      <p>{t("deviceCodeAskAdministrator")}</p>
      {isPhoneApp() ? null : (
        <details className={styles.moreHelp} data-auth-server-administrator>
          <summary>{t("deviceCodeServerAdministrator")}</summary>
          <p>{t("deviceCodeNoDeviceHint")}</p>
          <p><code className={guide.command}>{t("deviceCodeNoDeviceCommand")}</code></p>
        </details>
      )}
    </details>
  );
}
