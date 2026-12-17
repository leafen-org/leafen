import { useEffect, useRef, useState } from "react";
import type { AppSession } from "@/appPlatformWire.generated";
import { onAppsChanged } from "@/lib/appsChangedEvents";
import { serverScopedName } from "@/lib/serverOrigin";
import type { Session } from "@/types";
import { followServed } from "../../../../shared-web/src/newVersion";
import { readUsableApps, readUsableAppsNow } from "./useUsableApps";

/**
 * Whether a new version of the app was installed since its frame opened
 * with `app` — another package, a version installed anew too —, looked for
 * as every screen of Leafen's looks for a new version of what it was drawn
 * from (shared-web newVersion.ts): as the tab shows again and each minute it
 * shows, once in the browser for all of the app's frames, and at once as the
 * server tells that apps changed (appsChangedEvents.ts). A list read a few
 * seconds before the frame opened may name the package before; one that
 * names another is read again before it counts.
 */
export function useAppNewer(session: Session | null | undefined, app: AppSession | null): boolean {
  const [newer, setNewer] = useState(false);
  // The person's sign-in renews its token as the frame stays; what was found stays with it.
  const sessionRef = useRef(session);
  sessionRef.current = session;
  const person = session?.user.id ?? "";
  const installId = app?.installId ?? "";
  const drawn = app?.digest ?? "";
  useEffect(() => {
    setNewer(false);
    if (!person || !installId || !drawn) return undefined;
    const installed = async (read: typeof readUsableApps) => {
      const now = sessionRef.current;
      return now ? (await read(now)).find((listed) => listed.installId === installId)?.digest : undefined;
    };
    return followServed({
      key: serverScopedName(`leafen:page-app-installed:${installId}`),
      drawn,
      read: async () => {
        const digest = await installed(readUsableApps);
        return digest && digest !== drawn ? installed(readUsableAppsNow) : digest;
      },
      also: onAppsChanged,
    }, () => setNewer(true));
  }, [person, installId, drawn]);
  return newer;
}
