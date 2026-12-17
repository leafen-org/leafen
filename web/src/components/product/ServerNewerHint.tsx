import type { ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { packagedWindows } from "@/lib/desktopMenuCommands";
import { updateAppForServer, useServerNewerThanApp } from "@/lib/serverNewerThanApp";

/**
 * What a screen that can't open an address says while the server runs a
 * newer Leafen than the desktop app (lib/serverNewerThanApp.ts): the address
 * may be one only the newer screens know, so the screen says the app can be
 * updated and offers the update beside its way back — rather than reading as
 * a page that isn't there. The screen places the line and the button among
 * its own; null where the server isn't newer.
 */
export function useServerNewerHint(buttonClassName?: string): { text: string; action: ReactNode } | null {
  const { t } = useTranslation("app");
  const newer = useServerNewerThanApp();
  if (!newer) return null;
  const text = t(newer.noneYet ? "appUpdate.serverNewerNone" : "appUpdate.serverNewerHere", { version: newer.release });
  const store = packagedWindows() ? "Microsoft Store" : "App Store";
  const action = newer.noneYet ? null : (
    <button type="button" className={buttonClassName} disabled={newer.updating} data-server-newer-update=""
      onClick={() => { void updateAppForServer(); }}>
      {newer.store ? t("appUpdate.openStore", { store }) : t(newer.updating ? "appUpdate.fetching" : "appUpdate.update")}
    </button>
  );
  return { text, action };
}
