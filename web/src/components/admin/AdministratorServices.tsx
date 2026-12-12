import { useCallback, useEffect, useState } from "react";
import { useTranslation } from "react-i18next";
import { api } from "@/api";
import type { AdministratorService } from "@/administratorWire.generated";
import { ServiceRow } from "@/components/serverAdmin/ServiceRow";
import { serverServiceKind } from "@/components/serverAdmin/serverServices";
import { EmptyLineReadFailed } from "@/components/settings/SettingsRowNotice";
import { afterNextPaint } from "@/lib/afterPress";
import { pushRoute } from "@/lib/router";
import { userErrorText } from "@/lib/settingsErrors";
import type { Session } from "@/types";
import styles from "./AdministratorSettingsPage.module.css";

/**
 * The server's services, one line each (ServiceRow): the pages today. A
 * service's own parts — its workspaces, their pages and files, the apps an
 * organization uses — are its administrators', in the service's settings.
 */
export function AdministratorServices({ session }: { session: Session }) {
  const { t } = useTranslation("serverConsole");
  const { t: tl } = useTranslation("desktopLanding");
  const [services, setServices] = useState<AdministratorService[] | null>(null);
  const [error, setError] = useState("");
  const [turn, setTurn] = useState(0);
  useEffect(() => {
    const controller = new AbortController();
    setError("");
    api.administratorServices(session, controller.signal).then((list) => setServices(list.items), (cause) => {
      if (!controller.signal.aborted) setError(userErrorText(cause, t("services.readFailed")));
    });
    return () => controller.abort();
  }, [session, t, turn]);
  // The press shows at once; the service, a large screen to draw, comes past its frame.
  const open = useCallback((path: string) => afterNextPaint(() => pushRoute(path)), []);
  return (
    <section className={styles.section} aria-label={t("nav.services")} aria-busy={services === null && !error} data-server-services>
      {services?.map((service) => {
        const kind = serverServiceKind(service.id);
        if (!kind) return null;
        return (
          <ServiceRow key={service.id} id={service.id} name={tl(kind.nameKey)} Icon={kind.Icon} state={service.state}
            people={service.people} storageBytes={service.storageBytes} onOpen={() => open(kind.path)} />
        );
      })}
      {error ? <EmptyLineReadFailed onRetry={() => setTurn((value) => value + 1)} data-error="true">{error}</EmptyLineReadFailed> : null}
    </section>
  );
}
