import { useCallback, useEffect, useLayoutEffect, useMemo, useState } from "react";
import { useTranslation } from "react-i18next";
import { api } from "@/api";
import { afterNextPaint } from "@/lib/afterPress";
import type { AdministratorUpdateSettings } from "@/administratorWire.generated";
import auth from "@/components/AuthGate.module.css";
import SyncStatusBadge from "@/components/SyncStatusBadge";
import { useAppUpdateNotice } from "@/components/product/AppUpdateNotice";
import { useFirstRun } from "@/components/product/useFirstRun";
import { useNativeSyncStatus } from "@/components/product/useNativeSyncStatus";
import { onDesktopSettingsCommand, packagedWindows } from "@/lib/desktopMenuCommands";
import { usePersonNotices } from "@/lib/appNotices";
import { serverOnThisComputer } from "@/lib/deviceFolder";
import { resetDocumentChrome } from "@/lib/documentChrome";
import type { NativePageMutationBrowser } from "@/lib/nativePageMutationBrowser";
import { pageMarkSource } from "@/lib/pageMark";
import { PAGES_PATH, pushRoute } from "@/lib/router";
import { retryWhenServerMayAnswer } from "@/lib/serverReach";
import { openServiceInWindow, takePreferencesAsked } from "@/lib/serviceWindow";
import { onWindowReturn } from "@/lib/windowReturn";
import { isServicePlace } from "@/components/auth/commonSignIn";
import type { Session } from "@/types";
import css from "./ServiceChooser.module.css";
import { ChooserServerStatus } from "./ChooserServerStatus";
import { SERVER_ADMIN_PATH, serverAdminAddress, serverAdminSections } from "@/components/serverAdmin/serverAdminModel";
import { DesktopPreferences, usePreferencesAhead } from "./DesktopPreferences";
import { usePagesAtLaunch, usePagesOpenedAtLaunch } from "./pagesAtLaunch";
import { ChooserCorner } from "./ChooserCorner";
import { useInstalledServiceApps } from "./installedServiceApps";
import { useOpenOnWeb } from "./useOpenOnWeb";
import { ServiceAppCard, type Opening, type OpenPlace, type OtherWays } from "./ServiceAppCard";
import { ServerServiceCards } from "./ServerServiceCards";
import { ChooserCell, ServiceIcon } from "./ChooserCell";
import { AddAppCell } from "./AddAppWindow";
import { ChooserLinks } from "./ChooserLinks";
import { holdOpenOnServer } from "../../../../shared-web/src/openOnServer";

/**
 * The server's service chooser: one screen, the same at the server's root in
 * a browser and as the Mac and Windows app's start screen —
 * the server's state in one line; then a grid of large icons, as a
 * computer's app launcher draws them (ChooserCell.tsx): on its first row
 * "페이지" and each service beside it the server runs now
 * (ServerServiceCards.tsx) — the messenger, under construction where the
 * server doesn't run it, which says so under its name when pressed —, under
 * a thin rule each app the platform installed, the same size, and after
 * them, for the server's administrator alone, "앱 추가" (AddAppWindow.tsx);
 * and under them the account's ways in for a new device and an agent, and for
 * the server's administrators one link to the server management page, with
 * the dot its Updates section shows while a newer version marks it
 * (updatesSeen.ts; ChooserLinks.tsx). Each place is one button, its icon
 * over its name, the tools of its kind in its tip. A press moves a browser's
 * chooser in place: "페이지" to the pages' entrance, which opens the start
 * page (lib/pagesEntrance.ts), the server management link to that page. From
 * the app's window the same press opens the place in this computer's
 * browser, logged in, once the window has sent what it holds (useOpenOnWeb.ts)
 * — the browser is where the services are used, with its tabs side by side;
 * the window keeps the chooser. The corner of each service's icon — the
 * pages', the services' beside them, each installed app's — is the other way
 * to it in the app's window (ChooserCorner.tsx): "앱 창에서 열기", the service
 * in that window itself, the pages on its own page and a service beside them
 * at the server's own address (lib/serviceWindow.ts); a browser's chooser
 * has no corner. What a press did says itself on
 * the line under its name, kept even while empty so no row changes its
 * height. The first run's steps that are left show over it, as they did
 * over the pages; the changes kept unsent here still go to the server
 * (useNativeSyncStatus), and a lost connection says itself as it does there
 * (SyncStatusBadge). In the app's window, the window still hands the
 * menu bar, which shows the account's notifications, the person's choices
 * for them (appNotices.ts); the app's own update says itself over it as it
 * did over the pages (AppUpdateNotice); the app's own preferences (⌘, on a
 * Mac, Ctrl+, on Windows, or the tray's 환경설정…) open over it. Where the
 * person chose the pages as the app starts, the window, hidden as it starts,
 * opens them on the web (pagesAtLaunch.tsx).
 */
export function ServiceChooser({ session, onSession, outbox, inApp }: {
  session: Session;
  onSession(session: Session | null): void;
  outbox: NativePageMutationBrowser<unknown>;
  /** The Mac and Windows app's window (lib/desktopLanding.ts), not a browser. */
  inApp: boolean;
}) {
  const { t } = useTranslation("desktopLanding");
  const [pages, setPages] = useState<Opening>("");
  // The platform's installed apps, each a service of its own (installedServiceApps.ts).
  const serviceApps = useInstalledServiceApps(session);
  const [place, setPlace] = useState<Opening>("");
  const [administrator, setAdministrator] = useState(false);
  // The app's own server's version, as its administrators read it.
  const [updates, setUpdates] = useState<AdministratorUpdateSettings | null>(null);
  // A newer version of the server marks the server management link as it marks its Updates section (updatesSeen.ts).
  const [updateWaits, setUpdateWaits] = useState(false);
  const [workspaceIds, setWorkspaceIds] = useState<string[]>([]);
  // The first of them, which the agent's window is made from (ChooserLinks): undefined until read, null for none.
  const [firstWorkspace, setFirstWorkspace] = useState<{ id: string; guest: boolean } | null>();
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
  // Whether the app's window starts on the pages (pagesAtLaunch.tsx).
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
  // server beside the others, is read on its own (ChooserServerStatus).
  useEffect(() => {
    const controller = new AbortController();
    let stop = () => {};
    const read = () => {
      void api.bootstrap(session, null, controller.signal, { pageLimit: 1 }).then((answer) => {
        stop();
        setWorkspaceIds(answer.workspaces.map(({ id }) => id));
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
        if (state.administrator !== true) return;
        const settings = await api.administratorSettings(session).catch(() => null);
        if (!current || !settings) return;
        setUpdateWaits(settings.updates.marked);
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
  const serverAdmin = serverAdminSections({ administrator, appPlatform: true }).length > 0;
  // Its administrator adds an app to the server where its platform answers (AddAppWindow.tsx).
  const addsApps = administrator && serviceApps.platform;
  const firstRun = useFirstRun({ session, workspaceId: workspaceIds[0] ?? null, onSession, onCloseSettings: closePreferences });

  // The one way to a place of the server's from this screen, whoever asks: a
  // card, the server management link, the menu. A browser's tab moves in
  // place, as a link there does: the press shows first, and the pages — a
  // large screen to draw — come past its frame. The app's window opens it in
  // this computer's browser, logged in, once it has sent what it holds
  // (useOpenOnWeb.ts), and the place pressed says so on its line.
  const openOnWeb = useOpenOnWeb(session, outbox);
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
  // "앱 창에서 열기", the corner of a service's icon in the app's window: the
  // window itself goes there — to the pages on its own page, past the press's
  // frame, and to a service beside them at the server's own address, signed
  // in there (lib/serviceWindow.ts).
  const openInWindow = useCallback<OpenPlace>(async (path, show) => {
    show("busy");
    if (!isServicePlace(path)) {
      afterNextPaint(() => pushRoute(path));
      return true;
    }
    const went = await openServiceInWindow(path, false, () => show("failed"));
    if (went === "browser") show("opened");
    return went !== "failed";
  }, []);
  // "페이지": the pages' entrance, where they open on the start page — on the
  // web from the app's window, whose card's line says so, and in the window
  // itself from its corner.
  const [onWeb, setOnWeb] = useState(false);
  const openPages = useCallback(() => {
    setOnWeb(inApp);
    return openPath(PAGES_PATH, setPages);
  }, [inApp, openPath]);
  const openPagesInWindow = useCallback(() => {
    setOnWeb(false);
    void openInWindow(PAGES_PATH, setPages);
  }, [openInWindow]);
  // A service's and an installed app's corner alike (ServiceAppCard.tsx ServiceCard).
  const otherWays = useMemo<OtherWays>(() => ({ openInWindow }), [openInWindow]);
  const pagesLine = pages === "failed" ? t(onWeb ? "openFailed" : "openAppFailed")
    : pages === "busy" && onWeb ? t("opening")
    : pages === "opened" ? t("opened")
    : "";
  // The pages as the app starts, where the person chose so: opened on the web as the cards open them (pagesAtLaunch.tsx).
  usePagesOpenedAtLaunch(inApp, openPages);

  // The app's own update says itself here, as over the pages: a version ready
  // to restart into, and a security release the app's own server found,
  // whose band opens the app's update switch (in its preferences) where
  // updating is off, and a server newer than the app (lib/serverNewerThanApp.ts).
  const appUpdate = useAppUpdateNotice(updates?.newer && updates.security && updates.latestVersion ? { version: updates.latestVersion } : null,
    () => setPreferences(true), session);

  // The app's preferences open here; another section of the settings in
  // place, a server's at the server management page.
  useEffect(() => (inApp ? onDesktopSettingsCommand((asked) => {
    if (!asked || asked.section === "servers") setPreferences(true);
    else void openPath(serverAdminAddress(asked) ?? `/settings/${asked.section}`, setPlace);
  }) : undefined), [inApp, openPath]);
  // Windows' Ctrl+, opens them as the tray's 환경설정… does, answered here:
  // the Windows window has no menu of its own, and the app's own keys can't
  // name a comma (the Mac's ⌘, is its menu bar's).
  useEffect(() => {
    if (!inApp || !packagedWindows()) return undefined;
    const press = (event: KeyboardEvent) => {
      if (event.key !== "," || !event.ctrlKey || event.altKey || event.shiftKey || event.metaKey) return;
      event.preventDefault();
      setPreferences(true);
    };
    window.addEventListener("keydown", press);
    return () => window.removeEventListener("keydown", press);
  }, [inApp]);

  return (
    <main className={auth.screen} data-desktop-landing data-service-chooser={inApp ? "app" : "browser"}>
      {appUpdate.notice ? <div className={css.band} data-desktop-landing-band>{appUpdate.notice}</div> : null}
      <section className={`${auth.panel} ${css.panel}`}>
        <div className={auth.brand}>
          <img className={auth.mark} src={pageMarkSource()} alt="" aria-hidden="true" />
          <div><h1>Leafen</h1></div>
        </div>
        <ChooserServerStatus session={session} inApp={inApp} />
        <div className={css.cards} data-desktop-landing-services>
          <ChooserCell name={t("pages")} icon={<ServiceIcon service="pages" />} about={t("pagesKinds")} line={pagesLine}
            failed={pages === "failed"} busy={pages === "busy"} onPress={() => void openPages()}
            attributes={{ "data-desktop-landing-card": "pages", "data-desktop-landing-opening": pages || undefined }}
            corner={inApp ? (
              <ChooserCorner disabled={pages === "busy"} onPress={openPagesInWindow} attributes={{ "data-desktop-landing-pages-way": "window" }} />
            ) : null} />
          <ServerServiceCards inApp={inApp} open={openPath} ways={otherWays} />
        </div>
        {serviceApps.apps.length > 0 || addsApps ? (
          <div className={`${css.cards} ${css.apps}`} data-desktop-landing-apps>
            {serviceApps.apps.map((serviceApp) => <ServiceAppCard key={serviceApp.slug} app={serviceApp} inApp={inApp} open={openPath} ways={otherWays} />)}
            {addsApps ? <AddAppCell session={session} inApp={inApp} open={openPath} /> : null}
          </div>
        ) : null}
        <ChooserLinks session={session} workspace={firstWorkspace}>
          {serverAdmin ? (
            <nav className={css.server} aria-label={t("serverTitle")} data-desktop-landing-server>
              <button type="button" className={css.serverLink} disabled={place === "busy"}
                onClick={() => void openPath(SERVER_ADMIN_PATH, setPlace)} data-desktop-landing-server-admin>
                {t("serverTitle")}
                {updateWaits ? <span className={css.updateDot} data-update-available aria-label={t("server.updateWaits")} /> : null}
              </button>
            </nav>
          ) : null}
        </ChooserLinks>
        {place === "failed" ? <p className={css.lineFailed} role="alert">{t("openFailed")}</p> : null}
      </section>
      {inApp && preferences ? (
        <DesktopPreferences ahead={preferencesAhead.read} onClose={closePreferences} pagesAtLaunch={pagesAtLaunch.atLaunch}
          onPagesAtLaunch={pagesAtLaunch.choose} />
      ) : null}
      {firstRun}
      <SyncStatusBadge bounds={syncStatus.bounds} degraded={syncStatus.degraded} service={syncStatus.service} userId={session.user.id} realtimeLost={false} />
    </main>
  );
}
