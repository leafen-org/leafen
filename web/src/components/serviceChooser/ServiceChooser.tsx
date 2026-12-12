import { useCallback, useEffect, useLayoutEffect, useState } from "react";
import { useTranslation } from "react-i18next";
import { api } from "@/api";
import { afterNextPaint } from "@/lib/afterPress";
import type { AdministratorUpdateSettings } from "@/administratorWire.generated";
import auth from "@/components/AuthGate.module.css";
import SyncStatusBadge from "@/components/SyncStatusBadge";
import { useAppUpdateNotice } from "@/components/product/AppUpdateNotice";
import { useFirstRun } from "@/components/product/useFirstRun";
import { useNativeSyncStatus } from "@/components/product/useNativeSyncStatus";
import { openInBrowserAt, openInBrowserSignedIn, serverPagesPath } from "@/lib/desktopBrowserOpen";
import { takeHandoffNotice } from "@/lib/desktopHandoff";
import { onDesktopSettingsCommand, packagedWindows } from "@/lib/desktopMenuCommands";
import { usePersonNotices } from "@/lib/appNotices";
import { serverOnThisComputer } from "@/lib/deviceFolder";
import { resetDocumentChrome } from "@/lib/documentChrome";
import type { NativePageMutationBrowser } from "@/lib/nativePageMutationBrowser";
import { pageMarkSource } from "@/lib/pageMark";
import { linkSignsIn, onLandingAsked, opensInBrowser } from "@/lib/desktopLanding";
import { linksHandedToBrowser, showWindowForLink } from "@/lib/packagedLinks";
import { PAGES_PATH, pushRoute, replaceRoute, usePathname } from "@/lib/router";
import { retryWhenServerMayAnswer } from "@/lib/serverReach";
import { onWindowReturn } from "@/lib/windowReturn";
import type { Session } from "@/types";
import css from "./ServiceChooser.module.css";
import { ChooserServerStatus } from "./ChooserServerStatus";
import { SERVER_ADMIN_PATH, serverAdminAddress, serverAdminSections } from "@/components/serverAdmin/serverAdminModel";
import { DesktopPreferences } from "./DesktopPreferences";

type Opening = "" | "busy" | "opened" | "failed";

/**
 * The server's service chooser: one screen, the same at the server's root in
 * a browser and in the Mac and Windows app's window in place of the pages —
 * the server's state in one line; two cards, "페이지" and "메신저", under
 * construction, which says so in its card when pressed; and for the server's
 * administrators one link to the server management page, with the dot its
 * Updates section shows while a newer version marks it (updatesSeen.ts). Each card is one button, its title
 * over a line naming tools of its kind. Only a press differs: in a browser
 * the chooser moves in place, "페이지" to the pages' entrance, which opens
 * the start page (lib/pagesEntrance.ts), the server management link to that
 * page; the app's window opens them in this computer's browser,
 * signed in. The first run's steps that are left show over it, as they did
 * over the pages; the changes kept unsent here still go to the server
 * (useNativeSyncStatus), and a lost connection says itself as it does there
 * (SyncStatusBadge). In the app's window, the window still hands the
 * menu bar, which shows the account's notifications, the person's choices
 * for them (appNotices.ts); the app's own update says itself over it as it
 * did over the pages (AppUpdateNotice); the app's own preferences (⌘, on a
 * Mac, Ctrl+, on Windows, or the tray's 환경설정…) open over it; and any page
 * the window is asked to show opens in the browser.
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
  const [messenger, setMessenger] = useState(false);
  const [place, setPlace] = useState<Opening>("");
  const [administrator, setAdministrator] = useState(false);
  // The app's own server's version, as its administrators read it.
  const [updates, setUpdates] = useState<AdministratorUpdateSettings | null>(null);
  // A newer version of the server marks the server management link as it marks its Updates section (updatesSeen.ts).
  const [updateWaits, setUpdateWaits] = useState(false);
  const [workspaceIds, setWorkspaceIds] = useState<string[]>([]);
  const [preferences, setPreferences] = useState(false);
  const closePreferences = useCallback(() => setPreferences(false), []);

  // The window and its tab are named Leafen, not the page a tab last showed.
  useLayoutEffect(() => resetDocumentChrome(), []);
  // The first start after the window stopped showing pages says so, once,
  // with how many of its tabs opened in the browser and how many pages'
  // copies the server didn't take stayed here (lib/desktopHandoff.ts).
  const [handedOver, setHandedOver] = useState<{ opened: number; unopened: number; left: number } | null>(null);
  useEffect(() => {
    if (!inApp) return undefined;
    let current = true;
    void takeHandoffNotice().then((notice) => { if (current && notice !== null) setHandedOver(notice); });
    return () => { current = false; };
  }, [inApp]);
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
  const firstRun = useFirstRun({ session, workspaceId: workspaceIds[0] ?? null, onSession, onCloseSettings: closePreferences });

  const openPath = useCallback(async (path: string, show: (state: Opening) => void, asItIs = false) => {
    // A browser moves in place, as a link there does: the press shows first,
    // and the pages — a large screen to draw — come past its frame.
    if (!inApp) {
      show("busy");
      afterNextPaint(() => pushRoute(path));
      return true;
    }
    show("busy");
    try {
      await (asItIs ? openInBrowserAt(path) : openInBrowserSignedIn(session, path));
      show("opened");
      return true;
    } catch {
      show("failed");
      return false;
    }
  }, [inApp, session]);
  // "페이지": the pages' entrance, where they open on the start page; from the
  // app's window, the one its server names, which a server of a version
  // before the chooser names none of, opening its pages at its root.
  const openPages = useCallback(() => {
    if (!inApp) {
      void openPath(PAGES_PATH, setPages);
      return;
    }
    setPages("busy");
    void serverPagesPath().catch(() => "/").then((path) => openPath(path, setPages));
  }, [inApp, openPath]);

  // A page the window is asked to show — a link the app was opened with,
  // `leafen setup notion`'s import, an address it started over at — opens
  // in the browser, signed in, and the window stays on this screen where it
  // is, behind or hidden: only a page the browser couldn't open brings it
  // forward, saying so (lib/packagedLinks.ts). A sign-in step's link — an
  // invitation, a device's code — opens as it is, the browser answering it as
  // one opened there, not signed in as this window's account first.
  const openAsked = useCallback((asked: string) => {
    void openPath(asked, setPlace, linkSignsIn(asked)).then((opened) => (opened ? linksHandedToBrowser() : showWindowForLink()));
  }, [openPath]);
  useEffect(() => (inApp ? onLandingAsked(openAsked) : undefined), [inApp, openAsked]);
  const pathname = usePathname();
  useEffect(() => {
    if (!inApp || !opensInBrowser(pathname)) return;
    const asked = `${pathname}${window.location.search}${window.location.hash}`;
    replaceRoute("/");
    openAsked(asked);
  }, [inApp, openAsked, pathname]);

  // The app's own update says itself here, as over the pages: a version ready
  // to restart into, and a security release the app's own server found,
  // whose band opens the app's update switch (in its preferences) where
  // updating is off.
  const appUpdate = useAppUpdateNotice(updates?.newer && updates.security && updates.latestVersion ? { version: updates.latestVersion } : null,
    () => setPreferences(true));

  // The app's preferences open here; another section of the settings in the
  // browser, a server's at the server management page.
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
        {handedOver !== null ? (
          <div className={css.handedOver} role="status" data-desktop-landing-handed-over={handedOver.opened}>
            <strong>{t("handedOver.title")}</strong>
            {handedOver.opened > 0 ? <span>{t("handedOver.opened", { count: handedOver.opened })}</span> : null}
            {handedOver.unopened > 0 ? <span data-desktop-landing-unopened={handedOver.unopened}>{t("handedOver.unopened", { count: handedOver.unopened })}</span> : null}
            {handedOver.left > 0 ? <span data-desktop-landing-left={handedOver.left}>{t("handedOver.left", { count: handedOver.left })}</span> : null}
            <span>{t(packagedWindows() ? "handedOver.noticesWindows" : "handedOver.noticesMac")}</span>
          </div>
        ) : null}
        <ChooserServerStatus session={session} inApp={inApp} />
        <div className={css.cards}>
          <button type="button" className={css.card} disabled={pages === "busy"} aria-describedby="desktop-landing-pages-kinds"
            onClick={openPages} data-desktop-landing-card="pages" data-desktop-landing-opening={pages || undefined}>
            <span className={css.cardTitle}>{t("pages")}</span>
            <span id="desktop-landing-pages-kinds" className={css.kinds}>{t("pagesKinds")}</span>
            {pages && pages !== "busy" ? (
              <span className={pages === "failed" ? css.lineFailed : css.line} role={pages === "failed" ? "alert" : "status"}>
                {t(pages === "failed" ? "openFailed" : "opened")}
              </span>
            ) : pages === "busy" && inApp ? <span className={css.line} role="status">{t("opening")}</span> : null}
          </button>
          <button type="button" className={`${css.card} ${css.building}`} aria-describedby="desktop-landing-messenger-kinds"
            onClick={() => setMessenger(true)} data-desktop-landing-card="messenger">
            <span className={css.cardHead}>
              <span className={css.cardTitle}>{t("messenger")}</span>
              <span className={css.badge}>{t("building")}</span>
            </span>
            <span id="desktop-landing-messenger-kinds" className={css.kinds}>{t("messengerKinds")}</span>
            {messenger ? <span className={css.line} role="status">{t("messengerBuilding")}</span> : null}
          </button>
        </div>
        {serverAdmin ? (
          <nav className={css.server} aria-label={t("serverTitle")} data-desktop-landing-server>
            <button type="button" className={css.serverLink} disabled={place === "busy"}
              onClick={() => void openPath(SERVER_ADMIN_PATH, setPlace)} data-desktop-landing-server-admin>
              {t("serverTitle")}
              {updateWaits ? <span className={css.updateDot} data-update-available aria-label={t("server.updateWaits")} /> : null}
            </button>
          </nav>
        ) : null}
        {place === "failed" ? <p className={css.lineFailed} role="alert">{t("openFailed")}</p> : null}
      </section>
      {inApp && preferences ? <DesktopPreferences onClose={closePreferences} /> : null}
      {firstRun}
      <SyncStatusBadge bounds={syncStatus.bounds} degraded={syncStatus.degraded} service={syncStatus.service} userId={session.user.id} realtimeLost={false} />
    </main>
  );
}
