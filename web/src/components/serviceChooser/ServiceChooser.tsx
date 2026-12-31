import { useCallback, useEffect, useLayoutEffect, useState } from "react";
import { useTranslation } from "react-i18next";
import { api } from "@/api";
import { afterNextPaint } from "@/lib/afterPress";
import { hearAppsOnServer } from "@/lib/appsChangedEvents";
import { followAccountUsed } from "@/lib/authSessionStore";
import type { AdministratorUpdateSettings } from "@/administratorWire.generated";
import SyncStatusBadge from "@/components/SyncStatusBadge";
import { useHeldAppWorkNotice } from "@/components/admin/useHeldAppWorkNotice";
import { useBackupNotice } from "@/components/admin/BackupFailureNotice";
import type { BackupSection } from "@/components/admin/backupStanding";
import { useSteadyBand } from "@/components/shell/useSteadyBand";
import { useAppUpdateNotice } from "@/components/product/AppUpdateNotice";
import { useFirstRun } from "@/components/product/useFirstRun";
import { useNativeSyncStatus } from "@/components/product/useNativeSyncStatus";
import { onDesktopSettingsCommand, packagedWithoutMenuBar } from "@/lib/desktopMenuCommands";
import { usePersonNotices } from "@/lib/appNotices";
import { serverOnThisComputer } from "@/lib/deviceFolder";
import { resetDocumentChrome } from "@/lib/documentChrome";
import type { NativePageMutationBrowser } from "@/lib/nativePageMutationBrowser";
import { pushRoute } from "@/lib/router";
import { openOtherAccount } from "@/lib/serverAccounts";
import { retryWhenServerMayAnswer } from "@/lib/serverReach";
import { openServiceInWindow, takePreferencesAsked } from "@/lib/serviceWindow";
import { ifOpensInBrowser, openInTab, underTabs } from "@/lib/windowTab";
import { keepStartScreen, keptStartScreen, type StartScreen as KeptStartScreen } from "@/lib/startScreenKept";
import { onWindowReturn } from "@/lib/windowReturn";
import { isServicePlace } from "@/components/auth/commonSignIn";
import type { Session } from "@/types";
import css from "./ServiceChooser.module.css";
import { SERVER_ADMIN_PATH, serverAdminAddress, serverAdminHref, serverAdminSections } from "@/components/serverAdmin/serverAdminModel";
import { DesktopPreferences, usePreferencesAhead } from "./DesktopPreferences";
import { usePagesAtLaunch } from "./pagesAtLaunch";
import { useServiceLooksAhead } from "./driveLookAhead";
import { useInstalledServiceApps } from "./installedServiceApps";
import { useOpenOnWeb } from "./useOpenOnWeb";
import { useLinkTo } from "./placeLink";
import { StartScreen, type Opening, type OpenPlace } from "@/components/startScreen/StartScreen";
import { useStartPlaces } from "@/components/startScreen/startPlaces";
import { useKnownServices, useServiceTurnedOff } from "@/lib/serverServices";
import { useChooserLinks } from "./ChooserLinks";
import { movedAway, MovedWorkspacesBand } from "./MovedWorkspacesBand";
import { holdOpenOnServer } from "../../../../shared-web/src/openOnServer";

/**
 * The server's start screen: one screen, the same at the server's root in a
 * browser and as the desktop app's window starts — a desktop of what the
 * server runs (components/startScreen/StartScreen.tsx): the services and the
 * installed apps in the person's own order, and at its foot the server, the
 * search, the administrator's "앱 관리", the account's ways in for a new
 * device and an agent, and for the server's administrators one link to the
 * server management page, with the dot its Updates section shows while a
 * newer version marks it (updatesSeen.ts; ChooserLinks.tsx).
 * In a computer's browser a place's icon is a link that opens in a tab of its
 * own, this screen staying in its tab (placeLink.ts): "페이지" to the pages'
 * entrance, which opens the start page (lib/pagesEntrance.ts). A phone's
 * browser goes there in place, and so does the app's window — to the pages on
 * its own page, and to a service beside them at the server's own address,
 * signed in there (lib/serviceWindow.ts) —; its icon's menu opens the place
 * in this computer's browser instead, logged in, once the window has sent
 * what it holds (useOpenOnWeb.ts). The first run's steps that are left show
 * over it, as they did over the pages; the changes kept unsent here still go
 * to the server (useNativeSyncStatus), and a lost connection says itself as
 * it does there (SyncStatusBadge). In the app's window, the window still
 * hands the menu bar, which shows the account's notifications, the person's
 * choices for them (appNotices.ts); the app's own update says itself over it
 * as it did over the pages (AppUpdateNotice), and so do the server's backups
 * that fail or are off to its administrators (BackupFailureNotice.tsx), who
 * may open the messenger or the drive from here and never the pages; the app's
 * own preferences (⌘, on a Mac, Ctrl+, on Windows, or the tray's 환경설정…) open
 * over it.
 */
export function ServiceChooser({ session, onSession, outbox, inApp }: {
  session: Session;
  onSession(session: Session | null): void;
  outbox: NativePageMutationBrowser<unknown>;
  /** The Mac and Windows app's window (lib/desktopLanding.ts), not a browser. */
  inApp: boolean;
}) {
  const { t } = useTranslation("desktopLanding");
  // The platform's installed apps, each a service of its own (installedServiceApps.ts).
  const serviceApps = useInstalledServiceApps(session);
  // The drive, the office and the messenger open in the look the person has them in (driveLookAhead.ts).
  useServiceLooksAhead(session);
  const [place, setPlace] = useState<Opening>("");
  // What the server last said of this account here, which the first picture is drawn with (lib/startScreenKept.ts).
  const [first] = useState(() => keptStartScreen(session.user.id));
  const [administrator, setAdministrator] = useState(first.administrator ?? false);
  // Whether that is known: the GitHub star an administrator has takes cells the places go around.
  const [administratorRead, setAdministratorRead] = useState(first.administrator !== undefined);
  // Whether it, and the mark on the administrator's link, are known: read, or kept.
  const [administratorKnown, setAdministratorKnown] = useState(first.administrator !== undefined);
  // The servers this one's workspaces have all moved to, said over the places.
  const [away, setAway] = useState<ReturnType<typeof movedAway>>([]);
  // The app's own server's version, as its administrators read it.
  const [updates, setUpdates] = useState<AdministratorUpdateSettings | null>(null);
  // A newer version of the server marks the server management link as it marks its Updates section (updatesSeen.ts).
  const [updateWaits, setUpdateWaits] = useState(first.updateWaits ?? false);
  const [workspaceIds, setWorkspaceIds] = useState<string[]>([]);
  // The first of them, which the agent's window is made from (ChooserLinks): undefined until read, null for none.
  const [firstWorkspace, setFirstWorkspace] = useState<{ id: string; guest: boolean } | null | undefined>(first.hasWorkspace === false ? null : undefined);
  // Asked for on a screen they don't open over, the app's preferences open as this one comes (ServiceWindow.tsx).
  const [preferences, setPreferences] = useState(() => inApp && takePreferencesAsked());
  // The preferences' values, read ahead so ⌘, draws them at once; again
  // once they close, with what was changed in them.
  const preferencesAhead = usePreferencesAhead(inApp);
  const takePreferencesAhead = preferencesAhead.take;
  const closePreferences = useCallback(() => {
    setPreferences(false);
    if (inApp) takePreferencesAhead();
  }, [inApp, takePreferencesAhead]);
  // Whether the app's window starts on the pages, in a tab (pagesAtLaunch.tsx).
  const pagesAtLaunch = usePagesAtLaunch(inApp);

  // The window and its tab are named Leafen, not the page a tab last showed.
  useLayoutEffect(() => resetDocumentChrome(), []);
  // The changes kept here unsent go once the server answers, and the
  // connection's state has its one owner here as over the pages
  // (SyncStatusBadge): a first run's step over this screen covers all of it,
  // and says "오프라인" in its own corner from what that owner tells
  // (FirstRunOffline), as over the pages.
  const syncStatus = useNativeSyncStatus({ blocked: false, mutationOutbox: outbox, onStatus: () => undefined, refresh: async () => undefined, session });
  // The account's workspaces as the first window of its start has them, for
  // the first run's agent step, which takes the first of them (the menu bar
  // reads the account's notices itself). The whole list, which names this
  // server beside the others, is read on its own (useStartServer.ts).
  useEffect(() => {
    const controller = new AbortController();
    let stop = () => {};
    const read = () => {
      void api.bootstrap(session, null, controller.signal, { pageLimit: 1 }).then((answer) => {
        stop();
        setWorkspaceIds(answer.workspaces.map(({ id }) => id));
        setAway(movedAway(answer.workspaces));
        keepStartScreen(session.user.id, { hasWorkspace: answer.workspaces.length > 0 });
        setFirstWorkspace(answer.workspaces[0] ? { id: answer.workspaces[0].id, guest: answer.workspaces[0].guest === true } : null);
      }, () => undefined);
    };
    stop = retryWhenServerMayAnswer(read);
    read();
    return () => {
      controller.abort();
      stop();
    };
  }, [session]);
  usePersonNotices(session, workspaceIds);
  // The person has the server open here, as on every signed-in screen of it
  // (openOnServer.ts), with a workspace or none: the server's setup link and
  // status then say where an administrator logs in rather than print a
  // one-time code for them.
  useEffect(() => holdOpenOnServer(), []);
  // Holding no workspace's change socket, it hears there of the apps changed
  // anywhere — installed, removed, given or taken —, and its lists of them read
  // again (lib/appsChangedEvents.ts).
  useEffect(() => hearAppsOnServer(), []);
  // The app's start screen under the tabs is its server's account used last, which the person may change in a page's tab.
  useEffect(() => (underTabs() ? followAccountUsed((userId) => void openOtherAccount(userId, "", "/")) : undefined), []);
  // Whether the account administers the server, for its settings' line; read
  // again as the window comes back — from the server management page in the
  // browser, whose Updates seen takes the link's mark away.
  useEffect(() => {
    let current = true;
    let stop = () => {};
    const read = () => {
      void api.readAccountState(session).then(async (state) => {
        stop();
        if (!current) return;
        setAdministrator(state.administrator === true);
        setAdministratorRead(true);
        const settings = state.administrator === true ? await api.administratorSettings(session).catch(() => null) : null;
        if (!current) return;
        setAdministratorKnown(true);
        if (!settings) return;
        setUpdateWaits(settings.updates.marked);
        keepStartScreen(session.user.id, { updateWaits: settings.updates.marked });
        if (serverOnThisComputer()) setUpdates(settings.updates);
      }, () => undefined);
    };
    stop = retryWhenServerMayAnswer(read);
    const stopReturn = onWindowReturn(read);
    read();
    return () => {
      current = false;
      stop();
      stopReturn();
    };
  }, [session]);
  const serverAdmin = serverAdminSections({ administrator }).length > 0;
  const firstRun = useFirstRun({ session, workspaceId: firstWorkspace && firstWorkspace.id, onSession, onCloseSettings: closePreferences });

  const answering = useKnownServices();
  const places = useStartPlaces({ answering, messengerOff: useServiceTurnedOff("messenger"), apps: serviceApps.apps });
  const keepPart = useCallback((part: Partial<KeptStartScreen>) => keepStartScreen(session.user.id, part), [session]);

  // To a place of the server's on the web: a browser's tab moves in place —
  // the press shows first, and the pages, a large screen to draw, come past
  // its frame —, the app's window opens it in this computer's browser, logged
  // in, once it has sent what it holds (useOpenOnWeb.ts).
  const openOnWeb = useOpenOnWeb(session, outbox);
  const linkTo = useLinkTo(inApp);
  const openPath = useCallback<OpenPlace>(async (path, show) => {
    show("busy");
    if (!inApp) {
      afterNextPaint(() => pushRoute(path));
      return true;
    }
    const opened = await openOnWeb(() => path);
    show(opened === null ? "" : opened ? "opened" : "failed");
    return opened === true;
  }, [inApp, openOnWeb]);
  // The app's window itself goes to a place: where it has tabs, the one this
  // screen is in becomes the place, and the screen is as it was the next time
  // it is seen (lib/windowTab.ts); else to the pages on its own page, past the
  // press's frame, and to a service beside them at the server's own address,
  // signed in there (lib/serviceWindow.ts).
  const openInWindow = useCallback<OpenPlace>(async (path, show) => {
    if (underTabs()) {
      await ifOpensInBrowser(path, () => show("openedApart"));
      const went = await openInTab(path).then(() => true, () => false);
      show(went ? "" : "failed");
      return went;
    }
    show("busy");
    if (!isServicePlace(path)) {
      afterNextPaint(() => pushRoute(path));
      return true;
    }
    const went = await openServiceInWindow(path, false, () => show("failed"));
    if (went === "browser") show("opened");
    return went !== "failed";
  }, []);
  // The server's own pages and a section of the settings: in a tab where the window has them, else on the web.
  const openBeside = underTabs() ? openInWindow : openPath;

  // The app's own update says itself here, as over the pages: a version ready
  // to restart into, and a security release the app's own server found,
  // whose band opens the app's update switch (in its preferences) where
  // updating is off, and a server newer than the app (lib/serverNewerThanApp.ts).
  const appUpdate = useAppUpdateNotice(updates?.newer && updates.security && updates.latestVersion ? { version: updates.latestVersion } : null,
    () => setPreferences(true), session);

  // What the apps do on their own waits for an administrator's word after a restore.
  const heldAppWork = useHeldAppWorkNotice(session, administrator && administratorRead);
  // The server's backups that keep failing, or are off, over the places for its administrators, as over the pages.
  const openBackups = useCallback((section: BackupSection = "data") => void openBeside(
    serverAdminHref({ section: `server-${section}`, ...(section === "data" ? { part: "scheduled-backup" } : {}) }), setPlace), [openBeside]);
  const backups = useSteadyBand(useBackupNotice(session, administrator, openBackups, administratorRead), "", { noNextPage: true });

  // The app's preferences open here; another section of the settings in
  // place, a server's at the server management page.
  useEffect(() => (inApp ? onDesktopSettingsCommand((asked) => {
    if (!asked || asked.section === "servers") setPreferences(true);
    else void openBeside(serverAdminAddress(asked) ?? `/settings/${asked.section}`, setPlace);
  }) : undefined), [inApp, openBeside]);
  // Ctrl+, opens them in the Windows and Linux apps as the tray's 환경설정…
  // does, answered here: their window has no menu of its own, and the app's own keys can't
  // name a comma (the Mac's ⌘, is its menu bar's).
  useEffect(() => {
    if (!inApp || !packagedWithoutMenuBar()) return undefined;
    const press = (event: KeyboardEvent) => {
      if (event.key !== "," || !event.ctrlKey || event.altKey || event.shiftKey || event.metaKey) return;
      event.preventDefault();
      setPreferences(true);
    };
    window.addEventListener("keydown", press);
    return () => window.removeEventListener("keydown", press);
  }, [inApp]);

  const ways = useChooserLinks({ session, workspace: firstWorkspace, known: administratorKnown });
  const links = ways.links && serverAdmin ? [...ways.links, {
    key: "server", label: t("serverTitle"), waits: updateWaits ? t("server.updateWaits") : undefined, disabled: place === "busy",
    run: () => void openBeside(SERVER_ADMIN_PATH, setPlace), attributes: { "data-desktop-landing-server-admin": true },
  }] : ways.links;

  return (
    <main className={css.screen} data-desktop-landing data-service-chooser={inApp ? "app" : "browser"}>
      {appUpdate.notice ? <div className={css.band} data-desktop-landing-band>{appUpdate.notice}</div> : null}
      {heldAppWork ? <div className={css.band}>{heldAppWork}</div> : null}
      {away.length ? <div className={css.band}><MovedWorkspacesBand moved={away} /></div> : null}
      {backups ? <div className={css.band} data-app-band="">{backups}</div> : null}
      <StartScreen session={session} inApp={inApp} places={places} placesKnown={answering !== null && serviceApps.known && administratorRead} first={first} keep={keepPart}
        administrator={administrator} platform={serviceApps.platform} linkTo={linkTo} open={inApp ? openInWindow : openPath} openOnWeb={openPath}
        links={links} linkFailed={place === "failed" ? t("openFailed") : ""} />
      {ways.dialog}
      {inApp && preferences ? (
        <DesktopPreferences ahead={preferencesAhead.read} onClose={closePreferences} pagesAtLaunch={pagesAtLaunch.atLaunch}
          onPagesAtLaunch={pagesAtLaunch.choose} />
      ) : null}
      {firstRun}
      <SyncStatusBadge bounds={syncStatus.bounds} degraded={syncStatus.degraded} service={syncStatus.service} userId={session.user.id} realtimeLost={false} />
    </main>
  );
}
