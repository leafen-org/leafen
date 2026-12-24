import { useEffect, useState } from "react";
import { fetchFromPlatform, platformAnswers } from "@/lib/appPlatform";
import { onAppsChanged } from "@/lib/appsChangedEvents";
import { retryWhenServerMayAnswer } from "@/lib/serverReach";
import { keepStartScreen, keptStartScreen, type KeptApp } from "@/lib/startScreenKept";
import { onWindowReturn } from "@/lib/windowReturn";
import type { Session } from "@/types";
import { letGoOfAppsBut } from "../../../../shared-web/src/appFilesKept";

/**
 * An app the platform installed, as the service chooser shows it: a card that
 * opens its address. `id` is the one its maker gave it, which a person's
 * connection to it is kept by ("app:" and it).
 */
export type InstalledServiceApp = KeptApp;

/** The platform's installed apps as the chooser has them: whether the server's platform answers, and the apps this person may open. */
export type ServiceApps = { platform: boolean; apps: InstalledServiceApp[] };

const none: ServiceApps = { platform: false, apps: [] };

/** The installed apps this person may open; null, or a failure, when the server didn't say: a read to try again. */
export async function readInstalledServiceApps(session: Session): Promise<ServiceApps | null> {
  if (!await platformAnswers()) return { platform: false, apps: [] };
  const response = await fetchFromPlatform("/a/_platform/api/cards", {}, session);
  if (response.status >= 500 || response.status === 429) return null;
  if (!response.ok) return { platform: true, apps: [] };
  const { cards = [] } = (await response.json()) as { cards?: InstalledServiceApp[] };
  // An app removed, or no longer this person's to open, leaves nothing in the browser: none of its files, nor what its screen kept for them.
  void letGoOfAppsBut(cards.map(({ slug }) => slug), session.user.id);
  return {
    platform: true,
    apps: cards.filter((card) => typeof card.name === "string" && /^\/a\/[a-z0-9-]{2,40}\/$/u.test(card.path)
      && typeof card.icon === "string" && card.icon.startsWith(card.path)),
  };
}

/**
 * Reads again, where this browser keeps the apps of the start screen's first
 * picture (lib/startScreenKept.ts), which they are now, for a screen that
 * shows none of them: an app may have been installed or removed elsewhere
 * while this one heard nothing. What is kept stands till the server answers.
 */
export async function readKeptAppsAgain(session: Session): Promise<void> {
  if (!keptStartScreen(session.user.id).apps) return;
  const apps = await readInstalledServiceApps(session).catch(() => null);
  if (apps && keptStartScreen(session.user.id).apps) keepStartScreen(session.user.id, { apps });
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
 * app meanwhile, or the platform's page. Till the server has answered they
 * are those it last said for this account here (lib/startScreenKept.ts), and
 * `known` says whether either has: with neither, none are drawn and nothing
 * is to be put where they will stand.
 */
export function useInstalledServiceApps(session: Session): ServiceApps & { known: boolean } {
  const [apps, setApps] = useState<ServiceApps & { known: boolean }>(() => {
    const kept = keptStartScreen(session.user.id).apps;
    return { ...(kept ?? none), known: kept !== undefined };
  });
  useEffect(() => {
    let live = true, latest = 0;
    let stop = () => {};
    const read = () => {
      const mine = ++latest;
      void readInstalledServiceApps(session).then((cards) => {
        if (!live || cards === null || mine !== latest) return;
        stop();
        setApps({ ...cards, known: true });
        keepStartScreen(session.user.id, { apps: cards });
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
