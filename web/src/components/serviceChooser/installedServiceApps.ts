import { useEffect, useState } from "react";
import { fetchFromPlatform, platformAnswers } from "@/lib/appPlatform";
import { onAppsChanged } from "@/lib/appsChangedEvents";
import { retryWhenServerMayAnswer } from "@/lib/serverReach";
import { onWindowReturn } from "@/lib/windowReturn";
import type { Session } from "@/types";

/**
 * An app the platform installed, as the service chooser shows it: a card that
 * opens its address. `id` is the one its maker gave it, which a person's
 * connection to it is kept by ("app:" and it).
 */
export type InstalledServiceApp = { id?: string; slug: string; name: string; path: string; icon: string };

/** The platform's installed apps as the chooser has them: whether the server's platform answers, and the apps this person may open. */
export type ServiceApps = { platform: boolean; apps: InstalledServiceApp[] };

/** The installed apps this person may open; null, or a failure, when the server didn't say: a read to try again. */
export async function readInstalledServiceApps(session: Session): Promise<ServiceApps | null> {
  if (!await platformAnswers()) return { platform: false, apps: [] };
  const response = await fetchFromPlatform("/a/_platform/api/cards", {}, session);
  if (response.status >= 500 || response.status === 429) return null;
  if (!response.ok) return { platform: true, apps: [] };
  const { cards = [] } = (await response.json()) as { cards?: InstalledServiceApp[] };
  return {
    platform: true,
    apps: cards.filter((card) => typeof card.name === "string" && /^\/a\/[a-z0-9-]{2,40}\/$/u.test(card.path)
      && typeof card.icon === "string" && card.icon.startsWith(card.path)),
  };
}

/**
 * The apps the platform layer has installed that this person may open, while
 * the server's platform answers (the runtime settings' services name it):
 * each stands in the chooser as a service of its own, beside the pages and
 * the messenger — and whether it answers, where the server's administrator
 * adds an app. None while it doesn't answer; a read the server didn't answer
 * is made again once it may, as the chooser's other reads are, and the list
 * is read again as apps change here — one just installed in the market opens
 * from there — and as the window comes back — from an agent that installed an
 * app meanwhile, or the platform's page.
 */
export function useInstalledServiceApps(session: Session): ServiceApps {
  const [apps, setApps] = useState<ServiceApps>({ platform: false, apps: [] });
  useEffect(() => {
    let live = true, latest = 0;
    let stop = () => {};
    const read = () => {
      const mine = ++latest;
      void readInstalledServiceApps(session).then((cards) => {
        if (!live || cards === null || mine !== latest) return;
        stop();
        setApps(cards);
      }, () => undefined);
    };
    stop = retryWhenServerMayAnswer(read);
    const stopReturn = onWindowReturn(read);
    const stopChanged = onAppsChanged(read);
    read();
    return () => {
      live = false;
      stop();
      stopReturn();
      stopChanged();
    };
  }, [session]);
  return apps;
}
