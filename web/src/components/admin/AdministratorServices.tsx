import { useEffect, useState } from "react";
import { useTranslation } from "react-i18next";
import { api } from "@/api";
import { platformAnswers } from "@/lib/appPlatform";
import type { AdministratorService, AdministratorServiceList } from "@/administratorWire.generated";
import { ServiceRow } from "@/components/serverAdmin/ServiceRow";
import { serverServiceLine } from "@/components/serverAdmin/serverServices";
import { EmptyLineReadFailed } from "@/components/settings/SettingsRowNotice";
import { afterNextPaint } from "@/lib/afterPress";
import { canRestartPackagedServer, restartPackagedServer } from "@/lib/packagedServerRestart";
import { pushRoute } from "@/lib/router";
import { serverPath } from "@/lib/serverOrigin";
import { serverAdminHref } from "@/components/serverAdmin/serverAdminModel";
import { userErrorText } from "@/lib/settingsErrors";
import type { Session } from "@/types";
import rows from "@/components/serverAdmin/ServiceRow.module.css";
import dataStyles from "./AdministratorDataManagement.module.css";
import styles from "./AdministratorSettingsPage.module.css";
import { ServiceSwitch } from "./ServiceSwitch";

/**
 * The server's services, one line each (ServiceRow), in the order the server
 * answers them: the pages, and every service beside them — the messenger,
 * the drive, the office, each app the platform has installed. What a line is
 * called, its mark and where it opens come from serverServiceLine. A
 * service's own parts — its workspaces, their pages and files, the apps an
 * organization uses — are its administrators', in the service's settings.
 * The messenger, the drive and the office each end in their status for the
 * whole server, on or off (ServiceSwitch): the server starts again on a
 * change by itself, and this page opens again once it is back; the desktop
 * app's own server waits for "지금 다시 시작" or the app's next start.
 * While the app platform answers, "앱 관리" under them goes to the server's
 * one list of apps, at what is installed.
 */
export function AdministratorServices({ session }: { session: Session }) {
  const { t } = useTranslation(["serverConsole", "desktopLanding"]);
  const [list, setList] = useState<AdministratorServiceList | null>(null);
  const [error, setError] = useState("");
  const [turn, setTurn] = useState(0);
  const [busy, setBusy] = useState(false);
  const [switchError, setSwitchError] = useState("");
  const [restarting, setRestarting] = useState(false);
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
    api.administratorServices(session, controller.signal).then(setList, (cause) => {
      if (!controller.signal.aborted) setError(userErrorText(cause, t("services.readFailed")));
    });
    return () => controller.abort();
  }, [session, t, turn]);

  const services = list?.items ?? null;
  const manual = list?.restart === "manual";
  const waiting = services?.some((service) => service.next) ?? false;
  const nameOf = (id: string) => {
    const service = services?.find((each) => each.id === id);
    return service ? serverServiceLine(service, t)?.name ?? id : id;
  };

  async function switchService(service: AdministratorService, on: boolean): Promise<boolean> {
    setBusy(true);
    setSwitchError("");
    try {
      const next = await api.switchAdministratorService(session, service.id, on);
      setList(next);
      // The server starts again by itself: this page opens again once it answers.
      if (next.restart !== "manual" && next.items.some((each) => each.next)) {
        setRestarting(true);
        void reopenWhenBack();
      }
      return true;
    } catch (cause) {
      setSwitchError(userErrorText(cause, t("services.switch.failed")));
      return false;
    } finally {
      setBusy(false);
    }
  }

  async function restartNow() {
    setBusy(true);
    setSwitchError("");
    try {
      if (canRestartPackagedServer()) {
        // The app's window on its own server starts it again and hears when it answers.
        await restartPackagedServer();
        window.location.reload();
        return;
      }
      await api.restartForServiceSwitches(session);
      setRestarting(true);
      void reopenWhenBack();
    } catch {
      setSwitchError(t("restore.restartFailed"));
      setBusy(false);
    }
  }

  return (
    <section className={styles.section} aria-label={t("nav.services")} aria-busy={services === null && !error} data-server-services
      data-server-services-locked={list?.setByEnvironment ? "true" : undefined}>
      {services?.map((service) => {
        const line = serverServiceLine(service, t);
        const needsOff = service.needs ? services.some((each) => each.id === service.needs && (each.next ?? each.state) === "off") : false;
        // The press shows at once; the service, a large screen to draw, comes past its frame.
        return line ? (
          <ServiceRow key={service.id} id={service.id} name={line.name} icon={line.icon} state={service.state}
            people={service.people} storageBytes={service.storageBytes} onOpen={() => afterNextPaint(line.open)}
            control={service.switchable ? (
              <ServiceSwitch service={service} name={line.name} needsName={needsOff && service.needs ? nameOf(service.needs) : ""}
                locked={Boolean(list?.setByEnvironment)} manual={manual} busy={busy || restarting} error={switchError}
                onTurn={(on) => switchService(service, on)} />
            ) : null} />
        ) : null;
      })}
      {error ? <EmptyLineReadFailed onRetry={() => setTurn((value) => value + 1)} data-error="true">{error}</EmptyLineReadFailed> : null}
      {list?.setByEnvironment ? <p className={styles.settingNote} data-server-services-environment>{t("services.switch.locked")}</p> : null}
      {restarting ? (
        <p className={dataStyles.live} role="status" data-server-services-restarting>{t("restore.restarting")}</p>
      ) : waiting && manual ? (
        <div className={styles.emailProviderBlock} data-server-services-waiting>
          <p className={styles.emailProviderMeta} role="status">{t("services.switch.waiting")}</p>
          <div className={dataStyles.actions}>
            <button type="button" className={styles.primaryButton} disabled={busy} data-server-services-restart-now
              onClick={() => void restartNow()}>
              {t("restore.restartNow")}
            </button>
          </div>
          {switchError ? <p className={dataStyles.live} data-error="true" role="alert">{switchError}</p> : null}
        </div>
      ) : null}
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

/** How long the page waits for the server to start again before it opens again all the same. */
const RESTART_WAIT_MS = 120_000;

/**
 * Opens the page again once the server, starting again on its services, has
 * gone away and answers again: what leads to each service is read anew.
 */
async function reopenWhenBack() {
  const until = Date.now() + RESTART_WAIT_MS;
  let away = false;
  while (Date.now() < until) {
    await new Promise((resolve) => window.setTimeout(resolve, 700));
    const answers = await fetch(serverPath("/api/leafen/v1/health"), { cache: "no-store" }).then((response) => response.ok, () => false);
    if (!answers) away = true;
    else if (away) break;
  }
  window.location.reload();
}
