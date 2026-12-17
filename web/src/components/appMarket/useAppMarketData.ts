import { useCallback, useEffect, useMemo, useState } from "react";
import { useTranslation } from "react-i18next";
import type { AppCatalogBrowse, UsableApp } from "@/appPlatformWire.generated";
import { LeafenApiError } from "@/apiTransport";
import { type AppCatalogKind, listAppCatalogs } from "@/components/admin/administratorAppsApi";
import { latestReads, readUsableAppsNow } from "@/components/apps/useUsableApps";
import { useInstalledServiceApps } from "@/components/serviceChooser/installedServiceApps";
import { onAppsChanged } from "@/lib/appsChangedEvents";
import { isServerUnreachable, retryWhenServerMayAnswer } from "@/lib/serverReach";
import { settingsErrorMessage } from "@/lib/settingsErrors";
import type { Session } from "@/types";
import { type MarketInstalled, readMarketInstalled } from "./appMarketInstalled";
import { marketApps, type MarketApp } from "./appMarketModel";

// The lists last read in this tab, by the person and the kind of apps: drawn
// at once when the market opens again, the server's answer replacing them.
const lastRead = new Map<string, { browse: AppCatalogBrowse; usable: UsableApp[]; installed: MarketInstalled | null }>();

/**
 * What the market draws, for the server's administrator: the trusted
 * catalogs' list of one kind of apps with what installing does, the apps
 * installed here that none lists, and where an installed app opens — the
 * apps the platform installed that the person may open, and the page
 * plugins they may use. Where the installed apps couldn't be read,
 * `installedUnread` says so: one no catalog lists may be missing. Read as it opens and again whenever apps change —
 * here, in a window over it, or elsewhere — and once the server may answer if
 * it didn't. One who isn't the server's administrator is refused the list
 * (`refused`).
 */
export function useAppMarketData(session: Session, kind: AppCatalogKind) {
  const { t, i18n } = useTranslation("serverConsole");
  const keptKey = `${session.user.id}/${kind}`;
  const kept = lastRead.get(keptKey) ?? null;
  const [browse, setBrowse] = useState<AppCatalogBrowse | null>(kept?.browse ?? null);
  const [usable, setUsable] = useState<UsableApp[]>(kept?.usable ?? []);
  const [installed, setInstalled] = useState<MarketInstalled | null>(kept?.installed ?? null);
  const [installedUnread, setInstalledUnread] = useState("");
  const [error, setError] = useState("");
  const [refused, setRefused] = useState(false);
  const [unreachable, setUnreachable] = useState(false);
  const services = useInstalledServiceApps(session);
  const [readTurn] = useState(latestReads);

  const read = useCallback(async () => {
    const latest = readTurn();
    try {
      const [listed, theirs, here] = await Promise.all([listAppCatalogs(session, kind), readUsableAppsNow(session).catch(() => [] as UsableApp[]),
        readMarketInstalled(session, kind).then((apps) => ({ apps }), (failure: unknown) => ({ failure }))]);
      if (!latest()) return;
      const apps = "apps" in here ? here.apps : lastRead.get(keptKey)?.installed ?? null;
      lastRead.set(keptKey, { browse: listed, usable: theirs, installed: apps });
      setBrowse(listed);
      setUsable(theirs);
      setInstalled(apps);
      setInstalledUnread("apps" in here ? "" : settingsErrorMessage(here.failure, t("apps.platform.readFailed")));
      setError("");
      setRefused(false);
      setUnreachable(false);
    } catch (failure) {
      if (!latest()) return;
      setRefused(failure instanceof LeafenApiError && failure.status === 403);
      setUnreachable(isServerUnreachable(failure));
      setError(settingsErrorMessage(failure, t("apps.readFailed")));
    }
  }, [keptKey, kind, readTurn, session, t]);

  useEffect(() => {
    void read();
    return onAppsChanged(() => void read());
  }, [read]);
  useEffect(() => (unreachable ? retryWhenServerMayAnswer(() => void read()) : undefined), [read, unreachable]);

  const apps = useMemo<MarketApp[]>(() => (browse ? marketApps({ browse, installed, cards: services.apps, usable, language: i18n.language }) : []),
    [browse, i18n.language, installed, services.apps, usable]);
  return { apps, browse, setBrowse, installedUnread, error, refused, read };
}
