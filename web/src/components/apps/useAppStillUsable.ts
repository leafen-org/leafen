import { useEffect, useState } from "react";
import type { AppSession } from "@/appPlatformWire.generated";
import { onAppsChanged } from "@/lib/appsChangedEvents";
import type { Session } from "@/types";
import { readUsableApps } from "./useUsableApps";

/**
 * Whether the app open on its screen is still the person's to use, read
 * again each time apps change — on this screen, in a window over it, or by
 * an administrator elsewhere, which the workspace's change socket tells of
 * (appsChangedEvents.ts): an app taken from the person, stopped or removed
 * while its screen is open turns the screen to the notice saying why, and
 * given back it shows again. Only a list the server answered counts; one it
 * didn't leaves the screen as it is. (2026-12-10: an app taken from a member
 * stayed open on their screen until one of its calls failed.)
 */
export function useAppStillUsable(session: Session | null | undefined, app: AppSession | null): boolean {
  const [usable, setUsable] = useState(true);
  const installId = app?.installId ?? "";
  const tenancyKey = app?.tenancyKey ?? "";
  useEffect(() => {
    setUsable(true);
    if (!session || !installId) return undefined;
    let live = true;
    let latest = 0;
    const read = () => {
      const mine = ++latest;
      readUsableApps(session).then((apps) => {
        if (live && mine === latest) setUsable(apps.some((listed) => listed.installId === installId && listed.tenancyKey === tenancyKey));
      }, () => undefined);
    };
    const stop = onAppsChanged(read);
    return () => { live = false; stop(); };
  }, [session, installId, tenancyKey]);
  return usable;
}
