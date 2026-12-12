import { useEffect, useRef } from "react";
import { useTranslation } from "react-i18next";

import type { AuthorizationFailure } from "@/lib/standaloneConsent";
import styles from "./MCPAuthorizationPage.module.css";

/**
 * An app's authorize address opened with what can't be followed: its client
 * isn't one this server knows, or the address to go back to isn't one the
 * client registered, so nothing can be sent back to it. The card says why and leaves with
 * "취소", to the workspace, the app being unreachable.
 */
export function AuthorizationFailedPage({ failure }: { failure: AuthorizationFailure }) {
  const { t } = useTranslation("authGate");
  const headingRef = useRef<HTMLHeadingElement>(null);
  useEffect(() => { headingRef.current?.focus(); }, []);
  return (
    <main className={styles.layout}>
      <section className={styles.card} aria-labelledby="authorization-failed-title" data-authorization-failed={failure}>
        <img className={styles.mark} src="/mark-128.png" alt="" width="48" height="48" />
        <h1 id="authorization-failed-title" ref={headingRef} tabIndex={-1}>{t("authorizationFailed.title")}</h1>
        <p className={styles.intro} role="alert">{t(`authorizationFailed.${failure}`)}</p>
        <div className={styles.actions}>
          <button className={styles.deny} type="button" onClick={() => window.location.replace("/")}>{t("authorizationFailed.cancel")}</button>
        </div>
      </section>
    </main>
  );
}
