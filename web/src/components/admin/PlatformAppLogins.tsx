import { useTranslation } from "react-i18next";
import { ownWords } from "@/lib/textDirection";
import { joinSentences } from "@/lib/sentenceGap";
import { openServicePlace } from "@/components/auth/commonSignIn";
import { confirmAction } from "../ConfirmActionDialog";
import type { PlatformLogins } from "./platformAppsApi";
import styles from "./AdministratorApps.module.css";

/**
 * An app's outside logins (docs/platform-apps.md "Outside logins"): the
 * redirect URI for a provider's client the administrator makes; each login, by
 * the registration it goes by — the app's own, which asks nothing of them, or
 * theirs —, with how many connected, and those still connected by the one from
 * before, who stay so until the administrator has them connect again. After the
 * server's address changed, a login still going through the earlier one says so
 * until the administrator has added the new one at its service.
 */
export function PlatformAppLogins({ slug, logins, busy, onConnect, onAgain, onReturn }: {
  slug: string;
  logins: PlatformLogins;
  busy: boolean;
  /** Connects the app's own by the administrator's client. */
  onConnect(key: string): void;
  onAgain(key: string): void;
  onReturn(key: string, added: boolean): void;
}) {
  const { t } = useTranslation("serverConsole");
  async function again(key: string) {
    if (await confirmAction({ message: t("apps.platform.loginAgainConfirm", { key }), detail: t("apps.platform.loginAgainConfirmDetail"),
      confirmLabel: t("apps.platform.loginAgain"), danger: true })) onAgain(key);
  }
  return (
    <div data-platform-app-logins>
      {logins.logins.some((login) => login.own || !login.carried) ? (
        <p className={styles.note}>
          {t("apps.secrets.callback")} <code className={styles.callback}>{logins.callback}</code>
        </p>
      ) : null}
      <ul className={styles.permissions}>
        {logins.logins.map((login) => (
          <li key={login.key} data-platform-app-login={login.key}>
            <span {...ownWords()}>{login.key}</span>
            {" · "}
            {login.forApp ? (login.connected ? t("apps.platform.loginAppConnected") : (
              <button type="button" className={styles.inlineLink} disabled={busy}
                // By the app's own registration the login goes on in the app's page, which its answer comes to.
                onClick={() => (login.carried && !login.own ? openServicePlace(`/a/${slug}/?connect=${encodeURIComponent(login.key)}`, false) : onConnect(login.key))}>
                {t("apps.platform.loginConnect")}
              </button>
            )) : t("apps.platform.loginPeople", { count: login.people ?? 0 })}
            {login.carried ? (
              <p className={styles.note} data-platform-app-login-carried={login.own ? "own" : "app"}>
                {login.own ? t("apps.platform.loginOwn") : joinSentences([t("apps.platform.loginCarried"), t("apps.platform.loginClient", { id: login.carried })])}
              </p>
            ) : null}
            {login.earlier ? (
              <div className={styles.returnMoved} data-platform-app-login-return={login.added ? "added" : "earlier"}>
                <p>{t(login.added ? "apps.secrets.returnAdded" : "apps.secrets.returnMoved", { provider: login.key, earlier: login.earlier })}</p>
                <button type="button" className={styles.secondary} disabled={busy} onClick={() => onReturn(login.key, !login.added)}>
                  {t(login.added ? "providers.returnUndo" : "providers.returnAdd")}
                </button>
              </div>
            ) : null}
            {login.before ? (
              <p className={styles.note} data-platform-app-login-before>
                {t("apps.platform.loginBefore", { count: login.before })}{" "}
                <button type="button" className={styles.secondary} disabled={busy} onClick={() => void again(login.key)}>{t("apps.platform.loginAgain")}</button>
              </p>
            ) : null}
          </li>
        ))}
      </ul>
    </div>
  );
}
