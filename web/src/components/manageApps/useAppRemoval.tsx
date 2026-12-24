import { useState, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { changePlatformApp, keepPlatformChange, type PlatformApp } from "@/components/admin/platformAppsApi";
import { PlatformExportFirst, PlatformUntakenNote } from "@/components/admin/PlatformAppExportDialog";
import { platformRefusalText } from "@/components/admin/platformRefusals";
import { RemoveAppDialog } from "@/components/startScreen/RemoveAppDialog";
import { announceAppsChanged } from "@/lib/appsChangedEvents";
import { useOptionalProductToast } from "@/lib/productToast";
import type { Session } from "@/types";

/**
 * Removing an installed app from the server, from its place's menu on the
 * start screen and from "앱 관리" alike: asked first (RemoveAppDialog), and
 * its data with it where the person ticked so — the app goes first, then
 * what it left, as the platform does either (internal/platform/remove.go).
 */
export function useAppRemoval(session: Session) {
  const { t } = useTranslation("serverConsole");
  const toast = useOptionalProductToast();
  const [asking, setAsking] = useState<{ app: PlatformApp; people: number | null } | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  async function remove(app: PlatformApp, withData: boolean) {
    setBusy(true);
    setError("");
    let gone = false;
    try {
      await changePlatformApp(session, "remove", { app: app.id });
      gone = true;
      keepPlatformChange(session, "remove", app.id);
      if (withData) {
        await changePlatformApp(session, "empty", { app: app.id });
        keepPlatformChange(session, "empty", app.id);
      }
      toast?.notify(t("apps.removedToast", { name: app.name }), "success");
      setAsking(null);
    } catch (failure) {
      // Removed, its data not: "앱 관리" lists what it left, to delete there.
      if (gone) setAsking(null);
      const said = platformRefusalText(failure, t, t("apps.changeFailed"));
      if (gone) toast?.notify(said, "error");
      else setError(said);
    } finally {
      setBusy(false);
      if (gone) announceAppsChanged();
    }
  }

  const dialog: ReactNode = asking ? (
    <RemoveAppDialog name={asking.app.name} people={asking.app.audience?.length || asking.app.who?.of === "some" ? null : asking.people} ends={asking.app.ends ?? []} busy={busy} error={error}
      exportFirst={asking.app.takesOut || asking.app.untaken ? (
        <><PlatformUntakenNote untaken={asking.app.untaken} />{asking.app.takesOut ? <PlatformExportFirst session={session} app={asking.app} disabled={busy} /> : null}</>
      ) : undefined}
      onConfirm={(withData) => void remove(asking.app, withData)} onClose={() => setAsking(null)} />
  ) : null;
  return {
    /** Asks whether to remove an app; `people` is how many accounts the server has, null while unknown. */
    ask: (app: PlatformApp, people: number | null) => {
      setError("");
      setAsking({ app, people });
    },
    dialog,
  };
}
