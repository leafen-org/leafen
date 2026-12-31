import { useEffect, useRef, useState } from "react";
import type { AppSession } from "@/appPlatformWire.generated";
import { onAppsChanged } from "@/lib/appsChangedEvents";
import { serverScopedName } from "@/lib/serverOrigin";
import type { Session } from "@/types";
import { followServed } from "../../../../shared-web/src/newVersion";
import { readUsableApps, readUsableAppsNow } from "./useUsableApps";

/** What was installed since: a new version, or an earlier one an administrator put back. */
export type AppNewer = "" | "newer" | "earlier";

/** Whether a version comes before another, as release versions do; one that reads as none doesn't. */
function comesBefore(version: string, other: string) {
  const parts = (text: string) => /^\d+(?:\.\d+)*(?=$|[-+])/u.exec(text)?.[0].split(".").map(Number);
  const one = parts(version), two = parts(other);
  if (!one || !two) return false;
  for (let index = 0; index < Math.max(one.length, two.length); index += 1) {
    const step = (one[index] ?? 0) - (two[index] ?? 0);
    if (step) return step < 0;
  }
  return false;
}

/**
 * Whether another version of the app was installed since its frame opened
 * with `app` — another package, a version installed anew too —, looked for
 * as every screen of Leafen's looks for a new version of what it was drawn
 * from (shared-web newVersion.ts): as the tab shows again and each minute it
 * shows, once in the browser for all of the app's frames, and at once as the
 * server tells that apps changed (appsChangedEvents.ts). A list read a few
 * seconds before the frame opened may name the package before; one that
 * names another is read again before it counts.
 */
export function useAppNewer(session: Session | null | undefined, app: AppSession | null): AppNewer {
  const [newer, setNewer] = useState<AppNewer>("");
  // The person's sign-in renews its token as the frame stays; what was found stays with it.
  const sessionRef = useRef(session);
  sessionRef.current = session;
  const person = session?.user.id ?? "";
  const installId = app?.installId ?? "";
  const drawn = app?.digest ?? "", version = app?.version ?? "";
  useEffect(() => {
    setNewer("");
    if (!person || !installId || !drawn) return undefined;
    let found = "";
    const installed = async (read: typeof readUsableApps) => {
      const now = sessionRef.current;
      const listed = now ? (await read(now)).find((one) => one.installId === installId) : undefined;
      found = listed?.version ?? "";
      return listed?.digest;
    };
    return followServed({
      key: serverScopedName(`leafen:page-app-installed:${installId}`),
      drawn,
      read: async () => {
        const digest = await installed(readUsableApps);
        return digest && digest !== drawn ? installed(readUsableAppsNow) : digest;
      },
      also: onAppsChanged,
    }, () => setNewer(comesBefore(found, version) ? "earlier" : "newer"));
  }, [person, installId, drawn, version]);
  return newer;
}
