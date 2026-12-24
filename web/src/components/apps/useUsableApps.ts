import { useEffect, useState } from "react";
import { LeafenApiError, request } from "@/apiTransport";
import { appPlatformErrorCodes, appPlatformOperations, type UsableApp, type UsableAppListResponse } from "@/appPlatformWire.generated";
import { readAppPlatformAvailable } from "@/lib/appPlatformAvailability";
import { announceAppsChanged, onAppsChanged, onAppsChangedOrComingBack } from "@/lib/appsChangedEvents";
import { answeredUnlessAway, isServerUnreachable, retryWhenServerMayAnswer } from "@/lib/serverReach";
import type { Session } from "@/types";
import { letGoOfPluginsBut } from "../../../../shared-web/src/appFilesKept";

/**
 * Turns for reading a list of apps again as apps change: each read takes one,
 * and what it answers is taken only while it is still the latest begun — a
 * read begun earlier that answers later is dropped (2026-12-12: the list read
 * as a document app was removed answered after the one read as it was
 * installed again, and the page went on without the app). Every list read
 * again so goes by them: the page's, the switcher's, "앱"'s.
 */
export function latestReads(): () => () => boolean {
  let begun = 0;
  return () => {
    const mine = ++begun;
    return () => mine === begun;
  };
}

// A page's app blocks, its menus and the switcher share one reading of the
// list for a few seconds.
const FRESH_MS = 10_000;
let cached: { token: string; at: number; reading: Promise<UsableApp[]> } | null = null;
// The list last read for the person, which stays while the server doesn't answer
// (a session's token may change across it): offline the switcher's apps went
// missing until the page was opened again.
let lastRead: { person: string; apps: UsableApp[] } | null = null;
let changedSince = false;
const readings = latestReads();

/** The list the page's places read last for this person: empty before one was, null once apps changed since. */
export const lastUsableApps = (session: Session): readonly UsableApp[] | null => (changedSince ? null : lastRead?.person === session.user.id ? lastRead.apps : []);

/** The list as the server says it now. A plugin removed, stopped, or no longer the person's to use leaves none of its files in the browser. */
export async function listUsableApps(session: Session): Promise<UsableAppListResponse> {
  const listed = await request<UsableAppListResponse>(appPlatformOperations.usable.path, { method: appPlatformOperations.usable.method }, session);
  void letGoOfPluginsBut(listed.apps.map(({ installId }) => installId));
  return listed;
}

// Offline the list read last shows at once (answeredUnlessAway).
const listedApps = (session: Session) => answeredUnlessAway(listUsableApps(session)).then((listed) => listed.apps);

/** Shares a reading of the list with every place that asks within a few seconds. */
function share(session: Session, asked: Promise<UsableApp[]>): Promise<UsableApp[]> {
  const latest = readings();
  const reading = asked.then((apps) => {
    if (latest()) {
      lastRead = { person: session.user.id, apps };
      if (cached?.reading === reading) changedSince = false;
    }
    return apps;
  });
  cached = { token: session.token, at: Date.now(), reading };
  reading.catch(() => { if (cached?.reading === reading) cached = null; });
  return reading;
}

/** The list, read once for every place that asks within a few seconds, and again after apps change. */
export function readUsableApps(session: Session): Promise<UsableApp[]> {
  if (cached && cached.token === session.token && Date.now() - cached.at < FRESH_MS) return cached.reading;
  // A build without the app platform has none to list, and isn't asked.
  return share(session, readAppPlatformAvailable().then((available) => (available ? listedApps(session) : [])));
}

/** The list asked for as the page starts, by a server known to have the app platform; the places of the page's that read it then share it. */
export const readUsableAppsAtStart = (session: Session): Promise<UsableApp[]> => share(session, listedApps(session));

onAppsChanged(() => { cached = null; changedSince = true; });

/** The list read again now, past the shared few seconds: what a call that changes something checks first. */
export function readUsableAppsNow(session: Session): Promise<UsableApp[]> {
  cached = null;
  return readUsableApps(session);
}

/**
 * Runs `use` with an app as the page's list gave it, and once more with the
 * same app as the list reads now when the server says its install is gone:
 * an administrator removed the app and installed it again, in another window
 * or through the API, since the list was read (2026-11-19: a file pressed
 * then opened the removed install and said "앱을 열지 못했습니다" until the
 * window was left and come back to). Every open place reads its list again,
 * all of them on the one reading this takes; an app removed for good, or
 * not given to the person again, fails as before. An open frame whose call
 * finds its install gone opens again through here (AppPlaceFrame).
 */
export async function withAppInstalledAgain<T>(session: Session, listed: UsableApp, use: (app: UsableApp) => Promise<T>): Promise<T> {
  try {
    return await use(listed);
  } catch (failure) {
    if (!(failure instanceof LeafenApiError) || failure.code !== appPlatformErrorCodes.installNotFound) throw failure;
    announceAppsChanged();
    const now = await readUsableApps(session).catch(() => [] as UsableApp[]);
    const again = now.find((app) => app.appId === listed.appId && app.tenancyKey === listed.tenancyKey && app.installId !== listed.installId);
    if (!again) throw failure;
    return use(again);
  }
}

/** The installed apps the person may use, and whether the list has been read. */
export function useUsableAppList(session: Session | null | undefined, enabled = true): { apps: UsableApp[]; loaded: boolean } {
  const [state, setState] = useState<{ apps: UsableApp[]; loaded: boolean }>({ apps: [], loaded: false });
  useEffect(() => {
    if (!session || !enabled) return;
    let live = true;
    let stopRetrying: (() => void) | null = null;
    const turns = latestReads();
    const read = () => {
      const latest = turns();
      return readUsableApps(session).then((apps) => {
        if (!live || !latest()) return;
        stopRetrying?.();
        stopRetrying = null;
        setState({ apps, loaded: true });
      }, (failure) => {
        if (!live || !latest()) return;
        setState({ apps: lastRead?.person === session.user.id ? lastRead.apps : [], loaded: true });
        // Read again once the server may answer (lib/serverReach), as the rest of Leafen does offline.
        if (isServerUnreachable(failure) && !stopRetrying) stopRetrying = retryWhenServerMayAnswer(() => { void read(); });
      });
    };
    void read();
    // An administrator's stop, start or removal reaches the open places: at
    // once from this window, and when the person comes back to it from
    // another (2026-11-09: an open block kept running after an emergency
    // stop, and stayed "stopped" after the app was on again).
    const stopListening = onAppsChangedOrComingBack(() => { void read(); });
    return () => { live = false; stopRetrying?.(); stopListening(); };
  }, [enabled, session]);
  return state;
}

/** The installed apps the person may use, for the switcher; none while unread or unavailable. */
export function useUsableApps(session: Session | null | undefined, enabled = true): UsableApp[] {
  return useUsableAppList(session, enabled).apps;
}

/** The app with this id in the organization a page is in, or wherever the person may use it. */
export function usableAppFor(apps: readonly UsableApp[], appId: string, organizationId: string | undefined) {
  const choices = apps.filter((app) => app.appId === appId);
  return choices.find((app) => app.tenancyKey === `org:${organizationId}`) ?? choices[0];
}
