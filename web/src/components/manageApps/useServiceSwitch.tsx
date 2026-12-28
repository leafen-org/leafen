import { useState, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { api } from "@/api";
import type { AdministratorService, AdministratorServiceList } from "@/administratorWire.generated";
import { administratorServiceStates } from "@/administratorWire.generated";
import { readServerPlatformApps } from "@/components/admin/platformAppsApi";
import { ServiceOffDialog, isSwitchedService, type SwitchedService } from "@/components/startScreen/ServiceOffDialog";
import { ServiceOnDialog } from "@/components/startScreen/ServiceOnDialog";
import { announceAppsChanged } from "@/lib/appsChangedEvents";
import { canRestartPackagedServer, restartPackagedServer } from "@/lib/packagedServerRestart";
import { refreshRuntimeConfig } from "@/lib/runtimeConfigService";
import { serviceStaysOffText, serviceTurnOnRefusalText } from "@/lib/serviceTurnOnRefusal";
import { userErrorText } from "@/lib/settingsErrors";
import type { Session } from "@/types";
import { officeGoesWith } from "./managedAppsModel";
import { reopenWhenBack } from "./serverRestart";

/** How often the server is asked again of a service still coming on. */
const COMING_AGAIN_MS = 2_000;

/** A service that didn't come on after all, by the server's name for why. */
class StaysOff extends Error {
  readonly why: string;
  constructor(why: string) {
    super("the service stays off");
    this.why = why;
  }
}

/**
 * Turning a service off or on for everyone on the server, from a place's menu
 * on the start screen and from "앱 관리" alike: off asks first
 * (ServiceOffDialog), on is one press, as it takes nothing from anyone — but
 * for one never on here, whose window says what it is (ServiceOnDialog). On,
 * it is there as the server answers, nothing else interrupted, and every
 * screen that shows which services there are reads them again. Off, the
 * server starts again by itself and the screen opens again once it is
 * back; the desktop app's own server waits for "지금 다시 시작" or the app's
 * next start (`waits`). The server asks again that the person administers it.
 *
 * One turned on from its own window is gone to as it comes on: `opens` has its
 * place ready from the press itself, and hears whether to go on to it.
 */
export function useServiceSwitch(session: Session, changed: (list: AdministratorServiceList) => void, opens?: (service: SwitchedService) => { to: () => void; no: () => void }) {
  const { t } = useTranslation("serverConsole");
  const [asking, setAsking] = useState<{ service: AdministratorService; list: AdministratorServiceList } | null>(null);
  const [keepFiles, setKeepFiles] = useState<string[]>([]);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [restarting, setRestarting] = useState(false);
  // One never on here, asked about before it is turned on; slow while its data takes long to come up to date.
  const [offered, setOffered] = useState<{ service: SwitchedService; withDrive: boolean } | null>(null);
  const [slow, setSlow] = useState(false);

  async function turnOn(id: string): Promise<boolean> {
    setBusy(true);
    setError("");
    const lineOf = (list: AdministratorServiceList) => list.items.find((each) => each.id === id);
    try {
      let list = await api.switchAdministratorService(session, id, true);
      while (lineOf(list)?.turning) {
        setSlow(true);
        await new Promise((resolve) => window.setTimeout(resolve, COMING_AGAIN_MS));
        list = await api.administratorServices(session);
      }
      changed(list);
      const line = lineOf(list);
      if (line?.state !== administratorServiceStates.running) throw new StaysOff(line?.turnOnFailed ?? "");
      // Its place is there as the window goes.
      await refreshRuntimeConfig();
      announceAppsChanged();
      return true;
    } catch (failure) {
      setError(failure instanceof StaysOff ? serviceStaysOffText(failure.why) : serviceTurnOnRefusalText(failure) ?? userErrorText(failure, serviceStaysOffText("")));
      return false;
    } finally {
      setSlow(false);
      setBusy(false);
    }
  }

  async function turnOff(id: string): Promise<boolean> {
    setBusy(true);
    setError("");
    try {
      const next = await api.switchAdministratorService(session, id, false);
      changed(next);
      if (next.restart !== "manual" && next.items.some((each) => each.next)) {
        setRestarting(true);
        void reopenWhenBack();
      }
      return true;
    } catch (failure) {
      setError(userErrorText(failure, t("services.switch.failed")));
      return false;
    } finally {
      setBusy(false);
    }
  }

  async function restartNow() {
    setBusy(true);
    setError("");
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
      setError(t("restore.restartFailed"));
      setBusy(false);
    }
  }

  const dialog: ReactNode = asking && isSwitchedService(asking.service.id) ? (
    <ServiceOffDialog service={asking.service.id} people={asking.list.accounts} office={officeGoesWith(asking.service, asking.list.items)} apps={keepFiles}
      manual={asking.list.restart === "manual"} busy={busy} error={error}
      onConfirm={() => void turnOff(asking.service.id).then((done) => { if (done) setAsking(null); })} onClose={() => setAsking(null)} />
  ) : offered ? (
    <ServiceOnDialog service={offered.service} withDrive={offered.withDrive} busy={busy} slow={slow} error={error}
      onConfirm={() => {
        const place = opens?.(offered.service);
        void turnOn(offered.service).then((done) => {
          if (done) setOffered(null);
          if (done) place?.to();
          else place?.no();
        });
      }} onClose={() => { setError(""); setOffered(null); }} />
  ) : null;
  return {
    /** Asks whether to turn a service off, given the server's services as last read. */
    askOff: (service: AdministratorService, list: AdministratorServiceList) => {
      setError("");
      setAsking({ service, list });
      setKeepFiles([]);
      // The question is there at once; which apps keep files in the drive comes to it as it is read.
      if (service.id === "drive") {
        void readServerPlatformApps(session).then((overview) => setKeepFiles((overview?.apps ?? []).filter((app) => app.storage?.filesKept).map((app) => app.name)), () => undefined);
      }
    },
    /** Says what a service never on here is, to turn it on; `withDrive`, the drive comes on with it. */
    askOn: (service: SwitchedService, withDrive: boolean) => {
      setError("");
      setOffered({ service, withDrive });
    },
    turnOn: (id: string) => void turnOn(id),
    restartNow: () => void restartNow(),
    busy, error: asking || offered ? "" : error, restarting, dialog,
  };
}
