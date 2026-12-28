import { useEffect, useRef } from "react";
import { useTranslation } from "react-i18next";
import { hearAppsOnServer } from "@/lib/appsChangedEvents";
import { loadSession } from "@/lib/authSessionStore";
import { resetDocumentChrome, setDocumentChrome } from "@/lib/documentChrome";
import { useServerAdministrator } from "@/lib/serverAdministrator";
import { useServiceAnswers, useServiceClosed } from "@/lib/serverServices";
import { servicePathOf } from "@/components/auth/commonSignIn";
import { holdOpenOnServer } from "../../../shared-web/src/openOnServer";
import { PublicNotFound } from "./PublicNotFound";
import styles from "./PublicNotFound.module.css";

// The services by the last part of their paths: "/drive/" and "/upload/drive/" are both the drive's, "/a/" the installed apps'.
const SERVICES: Readonly<Record<string, { service: string; name: "desktopLanding:messenger" | "desktopLanding:drive" | "desktopLanding:office" | "installedApps" }>> = {
  messenger: { service: "messenger", name: "desktopLanding:messenger" }, drive: { service: "drive", name: "desktopLanding:drive" },
  office: { service: "office", name: "desktopLanding:office" }, a: { service: "platform", name: "installedApps" },
};

/**
 * An address of a service that doesn't answer on this server — a file's or a
 * message's link kept in a page, a mail or a bookmark. The server hands such
 * an address to the documents' page, which draws nothing else there: that the
 * service is off, whose choice it is and that nothing in it was deleted; that
 * its data didn't open as the server started, with the rest of the server as
 * usual, and whom to tell — an administrator, where the reason and the way
 * back are; to whoever opens it, signed in or not. For a service this server
 * never had, that there is no such page. Once the service answers while this
 * is read, the address opens by itself.
 */
export function ServiceNotHere({ address }: { address: string }) {
  const { t } = useTranslation(["sharedPageView", "desktopLanding", "authGate"]);
  const place = SERVICES[servicePathOf(address).split("/").filter(Boolean).at(-1) ?? ""];
  const closed = useServiceClosed(place?.service ?? ""), answers = useServiceAnswers(place?.service ?? "");
  const session = loadSession(), administrator = useServerAdministrator(session, closed === "maintenance");
  const name = place && (closed === "off" || closed === "maintenance") ? t(place.name) : "";
  useEffect(() => {
    if (name) setDocumentChrome({ title: name });
    else resetDocumentChrome();
  }, [name]);
  // Signed in, its person has the server open here as on any screen of it, and hears of the service coming on.
  useEffect(() => {
    if (!loadSession()) return undefined;
    const stops = [holdOpenOnServer(), hearAppsOnServer()];
    return () => { for (const stop of stops) stop(); };
  }, []);
  const wasClosed = useRef(false);
  useEffect(() => {
    if (closed === "off" || closed === "maintenance") wasClosed.current = true;
    else if (closed === "none" && wasClosed.current && answers) window.location.reload();
  }, [closed, answers]);
  if (!closed) return null;
  if (!place || closed === "none") return <PublicNotFound />;
  const toRestore = closed === "maintenance" && administrator;
  return (
    <main className={styles.page} data-service-not-here={place.service} data-service-closed={closed}>
      <a className={styles.brand} href="/">Leafen</a>
      <div className={styles.message} role="alert">
        <h1>{t(closed === "off" ? "serviceOff" : "serviceMaintenance")}</h1>
        <p>{closed === "off" ? t("serviceOffBody", { name }) : <>
          {t("serviceMaintenanceBody", { name })} {t(administrator ? "serviceMaintenanceAdministrator" : "serviceMaintenanceTell")}
        </>}</p>
        {session ? <p><a className={styles.back} href={toRestore ? "/server/restore" : "/"}>{t(toRestore ? "serviceMaintenanceOpen" : "authGate:backToStart")}</a></p> : null}
      </div>
    </main>
  );
}
