import { useEffect, useState } from "react";
import { useTranslation } from "react-i18next";
import { api } from "@/api";
import { platformAnswers } from "@/lib/appPlatform";
import type { AdministratorService } from "@/administratorWire.generated";
import { ServiceRow } from "@/components/serverAdmin/ServiceRow";
import { serverServiceLine } from "@/components/serverAdmin/serverServices";
import { EmptyLineReadFailed } from "@/components/settings/SettingsRowNotice";
import { afterNextPaint } from "@/lib/afterPress";
import { pushRoute } from "@/lib/router";
import { serverAdminHref } from "@/components/serverAdmin/serverAdminModel";
import { userErrorText } from "@/lib/settingsErrors";
import type { Session } from "@/types";
import rows from "@/components/serverAdmin/ServiceRow.module.css";
import styles from "./AdministratorSettingsPage.module.css";

/**
 * The server's services, one line each (ServiceRow), in the order the server
 * answers them: the pages, and every service beside them that runs now — the
 * messenger, the drive, each app the platform has installed. What a line is
 * called, its mark and where it opens come from serverServiceLine. A
 * service's own parts — its workspaces, their pages and files, the apps an
 * organization uses — are its administrators', in the service's settings.
 * While the app platform answers, "앱 관리" under them goes to the server's
 * one list of apps, at what is installed.
 */
export function AdministratorServices({ session }: { session: Session }) {
  const { t } = useTranslation(["serverConsole", "desktopLanding"]);
  const [services, setServices] = useState<AdministratorService[] | null>(null);
  const [error, setError] = useState("");
  const [turn, setTurn] = useState(0);
  // The apps' way, while the server's platform answers (internal/platform); unread, it is asked again with the list.
  const [platform, setPlatform] = useState(false);
  useEffect(() => {
    let live = true;
    void platformAnswers().then((answers) => { if (live) setPlatform(answers); }, () => undefined);
    return () => {
      live = false;
    };
  }, [turn]);
  useEffect(() => {
    const controller = new AbortController();
    setError("");
    api.administratorServices(session, controller.signal).then((list) => setServices(list.items), (cause) => {
      if (!controller.signal.aborted) setError(userErrorText(cause, t("services.readFailed")));
    });
    return () => controller.abort();
  }, [session, t, turn]);
  return (
    <section className={styles.section} aria-label={t("nav.services")} aria-busy={services === null && !error} data-server-services>
      {services?.map((service) => {
        const line = serverServiceLine(service, t);
        // The press shows at once; the service, a large screen to draw, comes past its frame.
        return line ? (
          <ServiceRow key={service.id} id={service.id} name={line.name} icon={line.icon} state={service.state}
            people={service.people} storageBytes={service.storageBytes} onOpen={() => afterNextPaint(line.open)} />
        ) : null;
      })}
      {error ? <EmptyLineReadFailed onRetry={() => setTurn((value) => value + 1)} data-error="true">{error}</EmptyLineReadFailed> : null}
      {platform ? (
        <div className={rows.under}>
          <button type="button" className={styles.secondaryButton} onClick={() => pushRoute(serverAdminHref({ section: "server-apps", part: "installed" }))}
            data-server-services-platform>
            {t("services.platform")}
          </button>
        </div>
      ) : null}
    </section>
  );
}
