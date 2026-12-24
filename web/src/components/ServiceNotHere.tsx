import { useEffect } from "react";
import { useTranslation } from "react-i18next";
import { loadSession } from "@/lib/authSessionStore";
import { resetDocumentChrome } from "@/lib/documentChrome";
import { useKnownServices, useServiceTurnedOff } from "@/lib/serverServices";
import { servicePathOf } from "@/components/auth/commonSignIn";
import { PublicNotFound } from "./PublicNotFound";
import styles from "./PublicNotFound.module.css";

const NAMES: Readonly<Record<string, "desktopLanding:messenger" | "desktopLanding:drive" | "desktopLanding:office">> = {
  messenger: "desktopLanding:messenger", drive: "desktopLanding:drive", office: "desktopLanding:office",
};

/**
 * An address of a service that doesn't answer on this server — a file's or a
 * message's link kept in a page, a mail or a bookmark since before the
 * service was turned off. The server hands such an address to the documents'
 * page, which draws nothing else there: that the service is off, whose choice
 * it was and that nothing in it was deleted, to whoever opens it, signed in
 * or not; for a service this server never had, that there is no such page.
 */
export function ServiceNotHere({ address }: { address: string }) {
  const { t } = useTranslation(["sharedPageView", "desktopLanding", "authGate"]);
  // "/drive/" and "/upload/drive/" are both the drive's.
  const service = servicePathOf(address).split("/").filter(Boolean).at(-1) ?? "";
  const known = useKnownServices() !== null;
  const off = useServiceTurnedOff(service) && Object.hasOwn(NAMES, service);
  useEffect(() => { resetDocumentChrome(); }, []);
  if (!known) return null;
  if (!off) return <PublicNotFound />;
  return (
    <main className={styles.page} data-service-not-here={service}>
      <a className={styles.brand} href="/">Leafen</a>
      <div className={styles.message} role="alert">
        <h1>{t("serviceOff")}</h1>
        <p>{t("serviceOffBody", { name: t(NAMES[service]) })}</p>
        {loadSession() ? <p><a className={styles.back} href="/">{t("authGate:backToStart")}</a></p> : null}
      </div>
    </main>
  );
}
