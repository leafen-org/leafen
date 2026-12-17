import { servicePathOf } from "@/components/auth/commonSignIn";
import { activeProfileId } from "@/lib/profileRegistry";
import { fetchRuntimeConfig } from "@/lib/runtimeConfigService";
import { serverIdentity } from "@/lib/serverOrigin";
import { takeWindowStartPlace, type KeptWindowPlace } from "@/lib/serviceWindow";
import type { Session } from "@/types";
import { readInstalledServiceApps } from "./installedServiceApps";

/**
 * The app's window opens where it was when the app last ended
 * (desktop/window_place.go), and its page checks that place as it first
 * comes up there: still on the server and as the account the window has open
 * now, and for a service's place the service still running there — the
 * messenger, the drive or the office by the server's settings, an installed
 * app among those the account may open. Where it isn't, the window goes to
 * its start screen (ServiceWindow.tsx). A server that doesn't answer can't
 * say, and the place stands: the pages show that they are offline, and a
 * service the window can't reach says so on the start screen.
 */

// The name the server's settings give the service each path is under
// (lib/serverServices.ts); a path not here names a service Leafen doesn't make.
const SERVICE_NAMES: Record<string, string> = {
  "/messenger/": "messenger", "/chat/": "messenger", "/drive/": "drive", "/upload/drive/": "drive", "/batch/drive/": "drive",
  "/office/": "office", "/a/": "platform",
};

const pathnameOf = (place: string) => new URL(place, "https://leafen.invalid").pathname;

// The start place, taken once as the page first asks.
let start: Promise<KeptWindowPlace | null> | undefined;

/** Whether a service's place is one the server runs now for the account; true where it can't say. */
async function serviceRuns(session: Session, place: string): Promise<boolean> {
  const service = servicePathOf(place);
  const name = SERVICE_NAMES[service];
  if (!name) return false;
  const { config, unreachable, degradation } = await fetchRuntimeConfig();
  if (unreachable || degradation) return true;
  if (!config.services?.includes(name)) return false;
  const pathname = pathnameOf(place);
  if (service !== "/a/" || pathname.startsWith("/a/_platform/")) return true;
  const installed = await readInstalledServiceApps(session).catch(() => null);
  return installed === null || installed.apps.some(({ path }) => pathname.startsWith(path) || pathname === path.slice(0, -1));
}

/**
 * Whether the window may stay at the place it shows (`place`), asked as its
 * page first shows a screen of the server's: false only where the window
 * opened there as the app started and the place is no longer this window's.
 */
export async function windowStartHolds(session: Session, place: string): Promise<boolean> {
  const first = start === undefined;
  if (first) start = takeWindowStartPlace();
  const kept = await start;
  if (!first || !kept || pathnameOf(kept.path) !== pathnameOf(place)) return true;
  if (kept.profile !== activeProfileId() || kept.server !== serverIdentity() || kept.user !== session.user.id) return false;
  return servicePathOf(place) ? serviceRuns(session, place) : true;
}
