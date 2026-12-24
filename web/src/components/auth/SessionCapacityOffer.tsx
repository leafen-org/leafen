import { useTranslation } from "react-i18next";
import styles from "../AuthGate.module.css";

/**
 * At the account's sign-in limit, in place of the step's own button: ending
 * the least recently used sign-in and going on, or keeping them all. Every
 * way in that meets the limit offers it on its own step — a password, a
 * device code, a passkey, a sign-in provider's or the company's SSO's return
 * (AuthGate's replaceOldestSessionAndSignIn) — so no one is sent to a
 * settings screen they can't open without signing in.
 */
export function SessionCapacityOffer({ busy, replace, dismiss, mark = "data-auth-session-capacity" }: {
  busy: boolean;
  replace(): void;
  dismiss(): void;
  /** The data attribute the screen's checks find it by. */
  mark?: string;
}) {
  const { t } = useTranslation(["authGate"]);
  return (
    <div className={styles.notice} {...{ [mark]: "" }}>
      <strong>{t("authGate:sessionCapacityTitle")}</strong>
      <p>{t("authGate:sessionCapacityBody")}</p>
      <button className={styles.primary} type="button" onClick={replace} disabled={busy}>
        {t("authGate:replaceOldestSession")}
      </button>
      <button className={styles.linkButton} type="button" onClick={dismiss} disabled={busy}>
        {t("authGate:keepCurrentSessions")}
      </button>
    </div>
  );
}
