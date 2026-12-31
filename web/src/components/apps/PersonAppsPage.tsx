import { useEffect, useMemo, useState } from "react";
import { useTranslation } from "react-i18next";
import { api } from "@/api";
import type { UsableApp } from "@/appPlatformWire.generated";
import { appText } from "@/components/admin/administratorAppsApi";
import { AppRowIcon } from "@/components/admin/AppRowIcon";
import { AppMarket } from "@/components/appMarket/AppMarket";
import { TopBar } from "@/components/page/TopBar";
import { useProductPages } from "@/components/product/productPagesContext";
import { serverAdminHref } from "@/components/serverAdmin/serverAdminModel";
import { requestSettingsWindow } from "@/components/settings/settingsWindowRequest";
import { onAppsChanged } from "@/lib/appsChangedEvents";
import { setDocumentChrome } from "@/lib/documentChrome";
import { pushRoute } from "@/lib/router";
import { isServerUnreachable, retryWhenServerMayAnswer } from "@/lib/serverReach";
import { settingsErrorMessage } from "@/lib/settingsErrors";
import { openAppInTenancy } from "./appTenancyChoice";
import { PersonAppCredentials } from "./PersonAppCredentials";
import { PersonAppPasswords } from "./PersonAppPasswords";
import { PersonAppLocations } from "./PersonAppLocations";
import { PersonAppSchedules } from "./PersonAppSchedules";
import { latestReads, readUsableAppsNow } from "./useUsableApps";
import { usePluginsLeavingMeOut } from "./usePluginsLeavingMeOut";
import adminStyles from "@/components/admin/AdministratorApps.module.css";
import rowButtonStyles from "@/components/admin/AdministratorSettingsPage.module.css";
import browseStyles from "@/components/admin/AppBrowsePanel.module.css";
import styles from "./PersonAppsPage.module.css";

// The list last read in this tab, by the person: shown at once when "페이지 플러그인"
// opens again, the server's answer replacing it (2026-11-15: offline, the
// list read minutes before was gone, the screen empty for 55 s).
let lastApps: { userId: string; apps: UsableApp[] } | null = null;

/**
 * "페이지 플러그인" (/apps): the page plugins a person may use — each in the
 * organization it is given to them in — opened from here, and below them what
 * they gave plugins, their app passwords and their schedules. Someone who
 * chooses their organization's people for its plugins finds below the list
 * those on there for others than them, with the way to its settings. The
 * server's administrators install every plugin, and each organization chooses
 * who uses it (docs/app-platform.md 3); for an administrator, "플러그인 추가" opens the market
 * of page plugins over the page, as the organization's settings do — the
 * apps of the platform are added on the start screen.
 */
export default function PersonAppsPage() {
  const { t, i18n } = useTranslation(["common", "serverConsole"]);
  // The tab says the page plugins, not the page opened before.
  useEffect(() => { setDocumentChrome({ title: t("appShell:route.apps") }); }, [t]);
  const pages = useProductPages();
  const session = pages?.session;
  const [apps, setApps] = useState<UsableApp[] | null>(() => (lastApps && lastApps.userId === session?.user.id ? lastApps.apps : null));
  const [error, setError] = useState("");
  // The list couldn't be read because the server didn't answer: it is read again once the server may answer.
  const [unreachable, setUnreachable] = useState(false);
  const [query, setQuery] = useState("");
  const [administrator, setAdministrator] = useState(false);
  const [market, setMarket] = useState(false);

  // Read again as apps change, the list read last begun is the one shown (latestReads).
  const [readTurn] = useState(latestReads);
  async function load() {
    if (!session) return;
    const latest = readTurn();
    try {
      const read = await readUsableAppsNow(session);
      if (!latest()) return;
      lastApps = { userId: session.user.id, apps: read };
      setApps(read);
      setError("");
      setUnreachable(false);
    } catch (failure) {
      if (!latest()) return;
      setUnreachable(isServerUnreachable(failure));
      setError(settingsErrorMessage(failure, t("appPeople.readFailed")));
    }
  }

  useEffect(() => {
    void load();
    // Read again when the account changes, or when apps changed in a window over this page.
    return onAppsChanged(() => { void load(); });
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [session]);
  // Back online, the page reads the list again instead of staying on "can't reach the server".
  useEffect(() => {
    if (!unreachable) return undefined;
    return retryWhenServerMayAnswer(() => { void load(); });
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [unreachable, session]);
  // Whether the person administers the server, who installs plugins from here.
  useEffect(() => {
    if (!session) return undefined;
    let current = true;
    void api.readAccountState(session).then((state) => { if (current) setAdministrator(state.administrator === true); }, () => undefined);
    return () => { current = false; };
  }, [session]);

  const name = (app: UsableApp) => appText(app.name, i18n.language);
  // An app given to them in more than one organization says which, on each of its lines.
  const shown = useMemo(() => {
    const words = query.trim().toLowerCase();
    return (apps ?? []).filter((app) => !words || [name(app), appText(app.description, i18n.language), app.tenancyName].join(" ").toLowerCase().includes(words))
      .sort((left, right) => name(left).localeCompare(name(right)) || left.tenancyName.localeCompare(right.tenancyName));
    // The list follows the search and the reader's language.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [apps, i18n.language, query]);
  const without = usePluginsLeavingMeOut(session, pages?.organizationId, apps);
  const several = (app: UsableApp) => (apps ?? []).filter((other) => other.installId === app.installId).length > 1;

  return (
    <>
    {/* As every screen's: the sidebar button on a phone and when the sidebar is closed. */}
    <TopBar title={t("appPeople.title")} />
    <div className={styles.page} data-person-apps>
      <div className={styles.head}>
        <h1 className={styles.title}>{t("appPeople.title")}</h1>
        {administrator && session ? (
          <button type="button" className={rowButtonStyles.primaryButton} onClick={() => setMarket(true)} data-person-apps-add>
            {t("serverConsole:apps.market.pluginsTitle")}</button>
        ) : null}
      </div>
      <p className={styles.note} data-person-apps-policy={administrator ? "manager" : "admins"}>
        {t(administrator ? "appPeople.policy.manager" : "appPeople.policy.admins")}</p>
      <input className={`${browseStyles.browseSearch} ${styles.search}`} type="search" value={query} placeholder={t("appPeople.search")}
        aria-label={t("appPeople.search")} onChange={(event) => setQuery(event.target.value)} />
      {error ? <div className={adminStyles.error} role="alert">{error}</div> : null}
      {apps ? (
        shown.length ? (
          <section className={styles.section} data-person-app-list>
            <h2 className={styles.sectionTitle}>{t("appPeople.sections.usable")}</h2>
            <ul className={styles.apps}>
              {shown.map((app) => (
                <li key={`${app.installId}/${app.tenancyKey}`} className={styles.app} data-person-app={app.appId}>
                  <AppRowIcon tile name={name(app)} iconUrl={app.iconUrl} />
                  <div className={styles.appText}>
                    <span className={styles.appName}>{name(app)}</span>
                    <span className={styles.appSummary}>{appText(app.description, i18n.language)}</span>
                    {several(app) ? <span className={styles.appMeta}>{app.tenancyName}</span> : null}
                  </div>
                  <div className={styles.appAction} data-person-app-action>
                    {app.fullPage ? (
                      <button type="button" className={rowButtonStyles.secondaryButton} data-person-app-open
                        onClick={() => openAppInTenancy(app.slug, app.tenancyKey)}>{t("appPeople.open")}</button>
                    ) : <span className={styles.appMeta} data-person-app-files>{t("appPeople.opensFromFiles")}</span>}
                  </div>
                </li>
              ))}
            </ul>
          </section>
        ) : apps.length || !without?.length ? (
          <p className={styles.note} role={without ? undefined : "status"}>{t(apps.length ? "appPeople.none" : without ? "appPeople.empty" : "appPeople.loading")}</p>
        ) : null
      ) : error ? null : <p className={`${styles.note} ${styles.loading}`} role="status" data-person-apps-loading>{t("appPeople.loading")}</p>}
      {without?.length ? (
        <section className={styles.section} data-person-apps-without-me>
          <h2 className={styles.sectionTitle}>{t("appPeople.sections.withoutMe")}</h2>
          <ul className={styles.apps}>
            {without.map((app) => (
              <li key={app.installId} className={styles.app} data-person-app-without-me={app.slug}>
                <AppRowIcon tile name={appText(app.name, i18n.language)} iconUrl={app.iconUrl} />
                <div className={styles.appText}>
                  <span className={styles.appName}>{appText(app.name, i18n.language)}</span>
                  <span className={styles.appReason}>{t("appHost.unavailable.notGrantedOrganization")}</span>
                </div>
                <div className={styles.appAction}>
                  <button type="button" className={rowButtonStyles.secondaryButton} data-focus-return={`app-settings:${app.slug}`}
                    onClick={() => requestSettingsWindow({ section: "organization", part: "apps", appRow: app.slug })}>
                    {t("appHost.unavailable.openOrganizationApps")}
                  </button>
                </div>
              </li>
            ))}
          </ul>
        </section>
      ) : null}
      {/* After the list, so it doesn't push them down as it comes. */}
      {session && apps ? <PersonAppCredentials session={session} /> : null}
      {session && apps ? <PersonAppPasswords session={session} ready /> : null}
      {session && apps ? <PersonAppSchedules session={session} /> : null}
      {session && apps ? <PersonAppLocations session={session} /> : null}
      {market && session ? (
        <AppMarket session={session} kind="page-plugin" back={t("appPeople.title")} onClose={() => setMarket(false)} open={pushRoute}
          onInstalledApps={() => pushRoute(serverAdminHref({ section: "server-apps", part: "installed" }))} />
      ) : null}
    </div>
    </>
  );
}
