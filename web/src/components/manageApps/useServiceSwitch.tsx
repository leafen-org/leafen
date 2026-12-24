import { useState, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { api } from "@/api";
import type { AdministratorService, AdministratorServiceList } from "@/administratorWire.generated";
import { readServerPlatformApps } from "@/components/admin/platformAppsApi";
import { ServiceOffDialog, isSwitchedService } from "@/components/startScreen/ServiceOffDialog";
import { canRestartPackagedServer, restartPackagedServer } from "@/lib/packagedServerRestart";
import { userErrorText } from "@/lib/settingsErrors";
import type { Session } from "@/types";
import { officeGoesWith } from "./managedAppsModel";
import { reopenWhenBack } from "./serverRestart";

/**
 * Turning a service off or on for everyone on the server, from a place's menu
 * on the start screen and from "앱 관리" alike: off asks first
 * (ServiceOffDialog), on is one press, as it takes nothing from anyone. The
 * server then starts again by itself and the screen opens again once it is
 * back; the desktop app's own server waits for "지금 다시 시작" or the app's
 * next start (`waits`). The server asks again that the person administers it.
 */
export function useServiceSwitch(session: Session, changed: (list: AdministratorServiceList) => void) {
  const { t } = useTranslation("serverConsole");
  const [asking, setAsking] = useState<{ service: AdministratorService; list: AdministratorServiceList } | null>(null);
  const [keepFiles, setKeepFiles] = useState<string[]>([]);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [restarting, setRestarting] = useState(false);

  async function turn(id: string, on: boolean): Promise<boolean> {
    setBusy(true);
    setError("");
    try {
      const next = await api.switchAdministratorService(session, id, on);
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
      onConfirm={() => void turn(asking.service.id, false).then((done) => { if (done) setAsking(null); })} onClose={() => setAsking(null)} />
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
    turnOn: (id: string) => void turn(id, true),
    restartNow: () => void restartNow(),
    busy, error: asking ? "" : error, restarting, dialog,
  };
}
