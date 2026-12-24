import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { api } from "@/api";
import type { AdministratorServiceList } from "@/administratorWire.generated";
import type { AppCatalogBrowse, AppCatalogEntry, AppCatalogSource } from "@/appPlatformWire.generated";
import { listAppCatalogs } from "@/components/admin/administratorAppsApi";
import { readServerPlatformApps, SERVER_PLATFORM_APPS, type PlatformOverview } from "@/components/admin/platformAppsApi";
import { holdAppsList, keepAppsList, keptAppsList, onAppsChanged } from "@/lib/appsChangedEvents";
import { retryWhenServerMayAnswer } from "@/lib/serverReach";
import { userErrorText } from "@/lib/settingsErrors";
import { onWindowReturn } from "@/lib/windowReturn";
import type { Session } from "@/types";
import { managedApps } from "./managedAppsModel";

type Read = {
  list: AdministratorServiceList | null;
  platform: PlatformOverview | null;
  catalog: AppCatalogEntry[];
  catalogRead: boolean;
  /** The trusted catalogs, each with when it was read, and whether apps update themselves. */
  sources: AppCatalogSource[];
  autoUpdateOff: boolean;
};

const ofCatalogs = (browse: AppCatalogBrowse): Pick<Read, "catalog" | "catalogRead" | "sources" | "autoUpdateOff"> => ({
  catalog: browse.apps.filter((app) => app.kind === "service-app"), catalogRead: true, sources: browse.catalogs, autoUpdateOff: browse.autoUpdateOff === true,
});

/** Runs once the page has nothing else to do, or two seconds on; answers how to call it off. */
function whenIdle(run: () => void): () => void {
  if (!window.requestIdleCallback) {
    const timer = window.setTimeout(run, 500);
    return () => window.clearTimeout(timer);
  }
  const waiting = window.requestIdleCallback(run, { timeout: 2_000 });
  return () => window.cancelIdleCallback(waiting);
}

// What was last read in this tab for the person: drawn at once where it is shown again, the server's answer in its place.
const lastRead = new Map<string, Read>();

/**
 * What the server's administrator manages, for "앱 관리" and for the start
 * screen's menus: its services, the apps installed on the app platform, and
 * the newer versions the trusted catalogs list. Read while `on` — the person
 * administers the server —, again as apps change, as the screen comes back
 * into view and once a server that didn't answer may. Each of the three comes
 * by itself: one that can't be read leaves the others as they are, and
 * `failed` says so. The installed apps are the one list every screen that
 * shows them holds (SERVER_PLATFORM_APPS): a change taken on an app's "앱
 * 정보와 권한" or from its line shows here too, though the reading after it
 * fails.
 * Read `later`, the first waits until the screen has nothing else to do: the
 * start screen's own places come before what its head counts.
 */
export function useManagedApps(session: Session, on: boolean, later = false) {
  const { t } = useTranslation("serverConsole");
  const key = session.user.id;
  const [read, setRead] = useState<Read>(() => {
    const kept = lastRead.get(key) ?? { list: null, platform: null, catalog: [], catalogRead: false, sources: [], autoUpdateOff: false };
    const platform = keptAppsList<PlatformOverview | null>(session, SERVER_PLATFORM_APPS);
    return platform === undefined ? kept : { ...kept, platform };
  });
  const [loading, setLoading] = useState(!lastRead.has(key));
  const [failed, setFailed] = useState("");
  const latest = useRef(0);
  const holding = useRef<(platform: PlatformOverview | null) => void>(() => undefined);
  const take = useCallback((part: Partial<Read>) => setRead((now) => {
    const next = { ...now, ...part };
    lastRead.set(key, next);
    return next;
  }), [key]);

  const again = useCallback(async () => {
    const mine = ++latest.current;
    const [list, platform, catalog] = await Promise.allSettled([
      api.administratorServices(session), readServerPlatformApps(session), listAppCatalogs(session, "service-app"),
    ]);
    if (mine !== latest.current) return true;
    if (platform.status === "fulfilled") keepAppsList(session, SERVER_PLATFORM_APPS, platform.value, holding.current);
    take({
      ...(list.status === "fulfilled" ? { list: list.value } : {}),
      ...(platform.status === "fulfilled" ? { platform: platform.value } : {}),
      ...(catalog.status === "fulfilled" ? ofCatalogs(catalog.value) : {}),
    });
    setLoading(false);
    // The catalogs' list says only which app has a newer version: without it the rest stands.
    const unread = [list, platform].find((each) => each.status === "rejected");
    setFailed(unread?.status === "rejected" ? userErrorText(unread.reason, t(list.status === "rejected" ? "services.readFailed" : "apps.platform.readFailed")) : "");
    return !unread;
  }, [session, t, take]);

  useEffect(() => {
    if (!on) return undefined;
    const hold = (platform: PlatformOverview | null) => take({ platform });
    holding.current = hold;
    return holdAppsList(session, SERVER_PLATFORM_APPS, hold);
  }, [on, session, take]);

  useEffect(() => {
    if (!on) return undefined;
    let stopRetry = () => {};
    const reading = () => void again().then((whole) => { if (whole) stopRetry(); });
    stopRetry = retryWhenServerMayAnswer(reading);
    const stopReturn = onWindowReturn(reading);
    const stopChanged = onAppsChanged(reading);
    const stopWaiting = later ? whenIdle(reading) : (reading(), () => {});
    return () => {
      latest.current += 1;
      stopWaiting();
      stopRetry();
      stopReturn();
      stopChanged();
    };
  }, [again, later, on]);

  const managed = useMemo(() => managedApps(read.list, read.platform, read.catalog), [read]);
  return { ...read, managed, loading, failed, again: () => void again(), takeServices: (list: AdministratorServiceList) => take({ list }),
    takeCatalogs: (browse: AppCatalogBrowse) => take(ofCatalogs(browse)) };
}
