import { useEffect, useId, useRef, useState, type KeyboardEvent } from "react";
import { createPortal } from "react-dom";
import { useTranslation } from "react-i18next";
import { AdministratorApps } from "@/components/admin/AdministratorApps";
import { PlatformAppAbout } from "@/components/admin/PlatformAppAbout";
import { changePlatformApp, keepPlatformChange } from "@/components/admin/platformAppsApi";
import { PlatformAppExportDialog, PlatformExportFirst, PlatformUntakenNote } from "@/components/admin/PlatformAppExportDialog";
import { takeAskedExport, type PlatformRemoved } from "@/components/admin/platformExportApi";
import { platformRefusalText } from "@/components/admin/platformRefusals";
import { usePlatformAppInstall } from "@/components/admin/usePlatformAppInstall";
import { installedLine } from "@/components/admin/appInstallWords";
import { AppMarket } from "@/components/appMarket/AppMarket";
import { confirmAction } from "@/components/ConfirmActionDialog";
import { ReadFailed } from "@/components/ReadFailed";
import { announceAppsChanged } from "@/lib/appsChangedEvents";
import { useOverlayLayer } from "@/lib/overlayLayer";
import { useOptionalProductToast } from "@/lib/productToast";
import { showInScreen } from "@/lib/scrollStartBeforePaint";
import type { Session } from "@/types";
import { AppUpdatesCheck } from "./AppUpdatesCheck";
import { ManagedAppsLeft } from "./ManagedAppsLeft";
import { ManagedAppsList } from "./ManagedAppsList";
import { PlatformLaterQuestion } from "./PlatformLaterQuestion";
import { ServiceWorkspaceOwners } from "./ServiceWorkspaceOwners";
import { CallsSettingTroubles } from "./CallsSettingTroubles";
import { ServicesSettingMistakes } from "./ServicesSettingMistakes";
import { useAppRemoval } from "./useAppRemoval";
import { useManagedApps } from "./useManagedApps";
import { useServiceSwitch } from "./useServiceSwitch";
import css from "./ManageApps.module.css";

export type ManageAppsTab = "installed" | "browse" | "updates";
const TABS: readonly ManageAppsTab[] = ["installed", "browse", "updates"];

export type ManageAppsPlace = {
  tab?: ManageAppsTab;
  /** An installed app whose "앱 정보와 권한" it opens at, by its slug. */
  app?: string;
  /** A catalog's page plugin whose review it opens, as a link names it ("<catalog>/<id>"). */
  install?: string;
  /** Opens on the market of the page plugins, over "설치됨". */
  plugins?: boolean;
  /** The words the market ("둘러보기") opens searched for. */
  words?: string;
};

/**
 * "앱 관리": the server's apps in one place, for its administrator, as a
 * NAS's package center has them — what is installed and turned on, with its
 * one thing to do a line (ManagedAppsList), when the lists of apps were last
 * read and a way to read them now (AppUpdatesCheck), the market to look through
 * ("둘러보기", AppMarket), and what has a newer version. An installed app's
 * line opens what it is and may do, where who may use it, its settings and
 * its calls are. Under the list come the page plugins and the server's rules
 * for apps (AdministratorApps). It is the same wherever it opens: the panel of
 * the server management page, or over the start screen in a window
 * (ManageAppsWindow). On a build without the app platform it has the services
 * alone.
 */
export function ManageApps({ session, place, platform, opensBeside = false, open, onPlace }: {
  session: Session;
  place: ManageAppsPlace;
  /** Whether the server has the app platform; a certified build has none. */
  platform: boolean;
  /** A place it opens comes in a tab or window beside it, not in its place: `open` says what came of it, and ends with it. */
  opensBeside?: boolean;
  open(path: string): void | Promise<unknown>;
  /** Another tab or an app's page was opened, for an address that names it. */
  onPlace?(place: ManageAppsPlace): void;
}) {
  const { t } = useTranslation(["desktopLanding", "serverConsole"]);
  const toast = useOptionalProductToast();
  const tabsId = useId();
  const [tab, setTab] = useState<ManageAppsTab>(place.tab ?? "installed");
  const [about, setAbout] = useState(place.app ?? "");
  const { managed, list, platform: overview, catalog, catalogRead, sources, autoUpdateOff, loading, failed, again, takeServices, takeCatalogs } = useManagedApps(session, true);
  const [plugins, setPlugins] = useState(0);
  const services = useServiceSwitch(session, takeServices);
  const removal = useAppRemoval(session);
  const [deleting, setDeleting] = useState(false);
  const [owners, setOwners] = useState<{ id: string; name: string } | null>(null);
  const [exporting, setExporting] = useState<{ id: string; name: string } | null>(null);
  const install = usePlatformAppInstall(session, {
    installed: (_slug, name, version, change) => toast?.notify(t(`serverConsole:${installedLine(change)}`, { name, version }), "success"),
  });
  useEffect(() => {
    setTab(place.tab ?? "installed");
    setAbout(place.app ?? "");
  }, [place.app, place.tab]);

  // From the notice that a bundle is made: its window, over the app or the list.
  useEffect(() => {
    if (!overview) return;
    const asked = takeAskedExport();
    const found = asked ? [...overview.apps, ...overview.removed].find((app) => app.id === asked && app.takesOut) ?? overview.taken?.find((app) => app.id === asked) : undefined;
    if (found) setExporting({ id: found.id, name: found.name });
  }, [overview, place]);

  const choose = (next: ManageAppsTab) => {
    setTab(next);
    setAbout("");
    onPlace?.({ tab: next });
  };
  const openAbout = (slug: string) => {
    setTab("installed");
    setAbout(slug);
    onPlace?.({ tab: "installed", ...(slug ? { app: slug } : {}) });
  };
  async function deleteData(app: PlatformRemoved) {
    if (!await confirmAction({ message: t("serverConsole:apps.platform.emptyTitle", { name: app.name }),
      detail: <>{t("serverConsole:apps.platform.emptyAsk")} <PlatformUntakenNote untaken={app.untaken} />{app.takesOut ? <PlatformExportFirst session={session} app={app} /> : null}</>,
      confirmLabel: t("manageApps.deleteData"), danger: true })) return;
    setDeleting(true);
    try {
      const left = await changePlatformApp(session, "empty", { app: app.id });
      keepPlatformChange(session, "empty", app.id);
      announceAppsChanged();
      if (left.filesLater) toast?.notify(t("serverConsole:apps.platform.emptiedLater"), "default");
      else if (left.filesKept) toast?.notify(t("serverConsole:apps.platform.emptiedKept", { count: left.filesKept }), "default");
    } catch (failure) {
      toast?.notify(platformRefusalText(failure, (key: string, values?: Record<string, unknown>) => t(`serverConsole:${key}`, values), t("serverConsole:apps.changeFailed")), "error");
    } finally {
      setDeleting(false);
    }
  }

  /** To the switch of the apps' own updates, among the server's rules for apps under "설치됨", once they are drawn. */
  const openPolicies = () => {
    choose("installed");
    let tries = 40;
    const look = () => {
      const row = document.querySelector<HTMLElement>("[data-manage-apps] [data-app-auto-update]");
      if (row?.offsetParent) {
        showInScreen(row, "center");
        row.querySelector<HTMLElement>('[role="switch"]')?.focus({ preventScroll: true });
      } else if (tries-- > 0) window.setTimeout(look, 50);
    };
    look();
  };

  const tabs = platform ? TABS : TABS.slice(0, 1);
  const words = (each: ManageAppsTab) => (each === "updates" && managed.updates.length
    ? t("start.updates", { count: managed.updates.length }) : t(`manageApps.${each}`));
  const keys = (event: KeyboardEvent<HTMLDivElement>) => {
    const step = event.key === "ArrowRight" ? 1 : event.key === "ArrowLeft" ? -1 : 0;
    if (!step) return;
    event.preventDefault();
    const forward = getComputedStyle(event.currentTarget).direction === "rtl" ? -step : step;
    const next = tabs[(tabs.indexOf(tab) + forward + tabs.length) % tabs.length];
    choose(next);
    event.currentTarget.querySelector<HTMLElement>(`[data-manage-tab="${next}"]`)?.focus();
  };
  const busy = services.busy || services.restarting || deleting;
  // A name that is no app's here — one removed since, or a page plugin's, whose row is under the list — shows the list.
  const details = about && (!overview || overview.apps.some((app) => app.slug === about)) ? about : "";
  const listed = (
    <>
      {failed ? <ReadFailed message={failed} onRetry={again} /> : null}
      {tab === "installed" ? <ServicesSettingMistakes list={list} /> : null}
      {tab === "installed" ? <CallsSettingTroubles list={list} /> : null}
      {tab === "installed" && overview ? <PlatformLaterQuestion session={session} overview={overview} /> : null}
      {loading && !list ? <p className={css.note} role="status">{t("serverConsole:apps.loading")}</p> : (
        <ManagedAppsList managed={tab === "updates" ? { ...managed, services: [], apps: [], off: [], removed: [], taken: [], left: [] } : managed} list={list}
          groups={overview?.groups ?? []} inviteLinksBlocked={overview?.guestsBlocked === true} busy={busy} onAbout={(app) => openAbout(app.slug)} onUpdate={install.fromCatalog}
          onRemove={(app) => removal.ask(app, list?.accounts ?? null)} onTurnOff={(service) => { if (list) services.askOff(service, list); }}
          onTurnOn={(service) => services.turnOn(service.id)} onOwners={(service, name) => setOwners({ id: service.id, name })}
          onExportData={setExporting} onDeleteData={(app) => void deleteData(app)} />
      )}
      {tab === "installed" ? <ManagedAppsLeft session={session} left={managed.left} busy={busy} /> : null}
      {services.error ? <p className={css.said} data-error="" role="alert">{services.error}</p> : null}
      {services.restarting ? <p className={css.said} role="status" data-manage-restarting="">{t("manageApps.restarting")}</p>
        : list?.restart === "manual" && list.items.some((each) => each.next) ? (
          <div className={css.waiting} data-manage-waiting="">
            <span role="status">{t("serverConsole:services.switch.waiting")}</span>
            <button type="button" className={css.primary} disabled={busy} onClick={services.restartNow} data-manage-restart-now="">{t("serverConsole:restore.restartNow")}</button>
          </div>
        ) : null}
    </>
  );
  return (
    <div className={css.manage} data-manage-apps={details ? "about" : tab}>
      {tabs.length > 1 ? (
        <div className={css.tabs} role="tablist" aria-label={t("manageApps.tabs")} onKeyDown={keys}>
          {tabs.map((each) => (
            <button key={each} type="button" role="tab" id={`${tabsId}-${each}`} aria-selected={tab === each} aria-controls={`${tabsId}-panel`}
              tabIndex={tab === each ? 0 : -1} className={css.tab} onClick={() => choose(each)} data-manage-tab={each}>{words(each)}</button>
          ))}
        </div>
      ) : null}
      {platform && tab !== "browse" && !details ? (
        <AppUpdatesCheck session={session} sources={sources} autoUpdateOff={autoUpdateOff} known={catalogRead} onPolicies={openPolicies}
          onChecked={(browse) => { takeCatalogs(browse); setPlugins((turn) => turn + 1); }} />
      ) : null}
      <div id={`${tabsId}-panel`} role={tabs.length > 1 ? "tabpanel" : undefined} aria-labelledby={tabs.length > 1 ? `${tabsId}-${tab}` : undefined}>
        {tab === "browse" && platform ? (
          <AppMarket session={session} frame="panel" back="" onClose={() => undefined} open={open} opensBeside={opensBeside} onInstalledApps={() => choose("installed")}
            words={place.words} />
        ) : details ? (
          <>
            <button type="button" className={css.back} onClick={() => openAbout("")} data-manage-about-back=""><span aria-hidden="true">←</span> {t("manageApps.installed")}</button>
            <PlatformAppAbout session={session} slug={details} catalog={catalog} busy={busy}
              onFailed={(message) => toast?.notify(message, "error")} onUpdate={install.fromCatalog} onRemove={(app) => removal.ask(app, list?.accounts ?? null)}
              onCheckGitHub={(app) => install.fromGitHub({ app: app.slug }, { name: app.name, detail: app.source?.repo,
                upToDate: (version) => toast?.notify(t("serverConsole:apps.platform.upToDate", { name: app.name, version }), "success") })} />
          </>
        ) : tab === "updates" ? (
          managed.updates.length || loading ? listed : <p className={css.note} data-manage-up-to-date="">{t("manageApps.upToDate")}</p>
        ) : (
          <>
            {listed}
            {platform ? (
              <section className={css.plugins}>
                <h3 className={css.heading}>{t("serverConsole:apps.pluginsHeading")}</h3>
                <AdministratorApps session={session} market={place.plugins} appRow={place.app} appInstall={place.install} turn={plugins} />
              </section>
            ) : null}
          </>
        )}
      </div>
      {services.dialog}
      {removal.dialog}
      {owners ? <ServiceWorkspaceOwners session={session} service={owners} onClose={() => setOwners(null)}
        onHandedOn={(said) => toast?.notify(said, "success")} /> : null}
      {exporting ? <PlatformAppExportDialog session={session} app={exporting} onClose={() => {
        // One of an app whose data is gone leaves the list with its bundle.
        if (managed.taken.some((app) => app.id === exporting.id)) announceAppsChanged();
        setExporting(null);
      }} /> : null}
      {install.dialog}
    </div>
  );
}

/** "앱 관리" over the start screen, in a window the whole screen's size with the way back at its head; closed, it gives the focus to `returnFocus` where there is one. */
export function ManageAppsWindow({ back, onClose, returnFocus = null, ...manage }: Parameters<typeof ManageApps>[0] & {
  back: string;
  onClose(): void;
  returnFocus?: HTMLElement | null;
}) {
  const { t } = useTranslation("desktopLanding");
  const titleId = useId();
  const layer = useRef<HTMLDivElement>(null);
  const opener = useRef(returnFocus);
  const { zIndex } = useOverlayLayer(true, { kind: "dialog", ref: layer, onEscape: onClose, returnFocusRef: opener });
  return createPortal(
    <div ref={layer} className={css.window} style={{ zIndex }} role="dialog" aria-modal="true" aria-labelledby={titleId} data-manage-apps-window="">
      <header className={css.head}>
        <button type="button" className={css.back} onClick={onClose} data-manage-back=""><span aria-hidden="true">←</span> {back}</button>
        <h1 id={titleId} className={css.title}>{t("start.manage")}</h1>
      </header>
      <div className={css.body}><div className={css.column}><ManageApps {...manage} /></div></div>
    </div>,
    document.body,
  );
}
