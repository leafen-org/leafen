import { Fragment, useCallback, useEffect, useLayoutEffect, useMemo, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { api } from "@/api";
import { AdministratorSettingsContent, type AdministratorSettingsSection } from "@/components/admin/AdministratorSettingsPage";
import { PersonSteps } from "@/components/admin/PersonSteps";
import { noteUpdatesSeen } from "@/components/admin/updatesSeen";
import { useAdministratorAccess } from "@/components/product/useAdministratorAccess";
import { useFoundSettingsRow, type FoundSettingsRow } from "@/components/settings/settingsFoundRow";
import { useSettingsRowWrap } from "@/components/settings/settingsRowWrap";
import { useSelectedInSight } from "@/components/settings/useSelectedInSight";
import { InSettingsContext } from "@/components/settings/settingsSurface";
import { SettingsPageTitle } from "@/components/settings/SettingsSectionTitle";
import { mayLeaveSettings } from "@/components/settings/settingsUnsaved";
import { SettingsSectionIcon, useSettingsLabels } from "@/components/settings/settingsWindowLabels";
import type { SettingsAccess } from "@/components/settings/settingsWindowModel";
import { useSettingsPartReveal } from "@/components/settings/useSettingsPartReveal";
import { useSettingsReadAgain } from "@/components/settings/useSettingsReadAgain";
import { useWorkspaceSettingsAccess } from "@/components/settings/WorkspaceSettingsPage";
import { useSidebarLayout } from "@/components/shell/AppShell";
import windowStyles from "@/components/settings/SettingsWindow.module.css";
import { ChevronLeft } from "@/icons/leafen";
import { afterNextPaint } from "@/lib/afterPress";
import { coverDocumentChrome, resetDocumentChrome } from "@/lib/documentChrome";
import { rememberedWorkspace } from "@/lib/landingWorkspace";
import { pageMarkSource } from "@/lib/pageMark";
import { pushRoute, replaceRoute, usePathname, useSearchParams } from "@/lib/router";
import { AUDIT_LOG_PART } from "@/components/settings/WorkspaceOrganizationAudit";
import { userFailureText } from "@/lib/settingsErrors";
import { ListNotice } from "@/components/settings/SettingsRowNotice";
import { organizationModule } from "@/lib/organizationModule";
import { scrollStartBeforePaint } from "@/lib/scrollStartBeforePaint";
import { serverDisplayName } from "@/lib/serverName";
import type { Session, Workspace } from "@/types";
import { manageAppsPlaceOf, serverAdminHref, serverAdminPlaceAt, serverAdminSections, serverAdminWayBack, takeArrivingLit, type ServerAdminSection } from "./serverAdminModel";
import { useServerSettingsFollow } from "./useServerSettingsFollow";
import { useServerAdminStart } from "./useServerAdminStart";
import { ServerMovedWorkspaces } from "./ServerMovedWorkspaces";
import type { ManageAppsPlace } from "@/components/manageApps/ManageApps";
import styles from "./ServerAdminPage.module.css";
import { ownWords } from "@/lib/textDirection";
import { RevokedImport } from "../bringIn/RevokedImport";

// Stands in while no workspace of the person's is known: its settings are read only for one.
const NO_WORKSPACE = { id: "", organizationId: "" } as Workspace;
// The subtitles of the page's sections read nothing of a workspace's access.
const NO_WORKSPACE_ACCESS: SettingsAccess = {
  workspace: false, canManage: false, canUseImports: false, canViewEnterprise: false,
  enterpriseItems: { security: false, identity: false }, canReadOrganization: false, administrator: true,
};

/**
 * The server management page (serverAdminModel.ts): the server's sections
 * listed at its side and the one chosen beside them, as the settings window
 * lays out its own, on a page of its own — the whole window in a browser, a
 * phone's screen with the list across its top. Its sections are those the
 * settings window held, moving here whole: one form of the server's settings
 * across them, a change not saved asked about before another section drops
 * it. "리펜으로 돌아가기" at its top goes back where it was come to from —
 * a page, an app — or else to the services. Its place in the pages
 * — the workspace the person came from — still says whether its audit log
 * points to the organization's, and whose managed accounts it shows. Someone who sees no section of it finds no page here.
 */
export function ServerAdminPage({ session }: { session: Session }) {
  const { t } = useTranslation("serverConsole");
  const { t: tr } = useTranslation("routeState");
  const { t: tw } = useTranslation("workspaceSettingsDialog");
  const labels = useSettingsLabels();
  const pathname = usePathname();
  const search = useSearchParams();
  const place = useMemo(() => serverAdminPlaceAt(pathname, `?${search}`), [pathname, search]);
  const administrator = useAdministratorAccess(session);
  const { phone } = useSidebarLayout(true);
  const panelRef = useRef<HTMLDivElement>(null);
  const sectionsRef = useRef<HTMLDivElement>(null);

  // The person's workspace this page was come to from, the one this browser
  // remembers them in, else their first they are a member of; null for none.
  // Undefined while that is read, and when the read failed, which is no
  // answer (`workspaceFailure`, read again by `workspaceReads`).
  const [workspace, setWorkspace] = useState<Workspace | null | undefined>(undefined);
  const [workspaceFailure, setWorkspaceFailure] = useState<unknown>(null);
  const [workspaceReads, setWorkspaceReads] = useState(0);
  // What an agent left to the person on the SSO connections and they finished: the connections are read again.
  const [ssoStepsDone, setSsoStepsDone] = useState(0);
  useEffect(() => {
    const controller = new AbortController();
    void api.bootstrap(session, null, controller.signal, { pageLimit: 1 }).then((answer) => {
      const remembered = rememberedWorkspace(session.user.id);
      const members = answer.workspaces.filter((candidate) => !candidate.guest);
      setWorkspaceFailure(null);
      setWorkspace(members.find((candidate) => candidate.id === remembered) ?? members[0] ?? null);
    }, (cause: unknown) => { if (!controller.signal.aborted) setWorkspaceFailure(cause ?? new Error("The workspaces weren't read.")); });
    return () => controller.abort();
  }, [session, workspaceReads]);
  useServerSettingsFollow(session, workspace === undefined && !workspaceFailure ? undefined : workspace?.id ?? null);
  const { ManagedUsers, ServerSSO, serverSignInReach } = organizationModule() ?? {};
  // What the page reads before it knows its sections — one's administration and SSO connections — and what a failed or
  // unanswered read says (useServerAdminStart.ts).
  const start = useServerAdminStart(session, administrator, serverSignInReach);
  const { ssoAdministrator, ready } = start;
  const sections = serverAdminSections({ administrator: administrator.settings !== null, managedUsers: ManagedUsers !== undefined,
    ssoConnections: ServerSSO !== undefined, ssoAdministrator: ssoAdministrator === true });
  const section: ServerAdminSection = sections.includes(place.section) ? place.section : "server-general";
  const workspaceAccess = useWorkspaceSettingsAccess({
    section: workspace && section === "server-audit" ? "organization" : "account", session, workspace: workspace ?? NO_WORKSPACE, workspaces: workspace ? [workspace] : [],
  });
  const organizationAudit = !workspace ? undefined : workspaceAccess.organizationAudit === null ? null
    : workspaceAccess.organizationAudit ? () => pushRoute(`/settings/organization?part=${AUDIT_LOG_PART}`) : undefined;

  const title = t("page.title");
  // The window is named for the page while it shows; to one who sees none of it, plainly Leafen.
  const named = sections.length > 0;
  useLayoutEffect(() => {
    resetDocumentChrome();
    return named ? coverDocumentChrome(title) : undefined;
  }, [named, title]);

  // Another section opens at its top before its frame paints; a part asked for is brought into sight there.
  useLayoutEffect(() => scrollStartBeforePaint([panelRef.current]), [section]);
  useSettingsPartReveal(panelRef, place.part, section);
  // The rows the settings search found here, lit as the page opens at them once it knows its sections.
  const [foundRow, setFoundRow] = useState<FoundSettingsRow | null>(null);
  useEffect(() => {
    if (!ready) return;
    const lit = takeArrivingLit(section);
    if (lit) setFoundRow({ section, titles: lit, picked: Date.now() });
  }, [ready, section]);
  useFoundSettingsRow(panelRef, foundRow, section);
  const readAgain = useSettingsReadAgain(panelRef, null, async () => undefined, section);
  // Updates shown on a newer version is that version seen by this
  // administrator: the lines to it mark it no more (updatesSeen.ts), past
  // the frame that shows the section.
  const shownSettings = administrator.settings;
  const setShownSettings = administrator.setSettings;
  useEffect(() => {
    if (!ready || section !== "server-updates" || !shownSettings) return undefined;
    return afterNextPaint(() => noteUpdatesSeen(session, shownSettings, setShownSettings));
  }, [ready, section, session, shownSettings, setShownSettings]);
  useSettingsRowWrap(panelRef, section);
  // The section shown stays in sight in the list, which scrolls sideways on a phone (useSelectedInSight.ts).
  useSelectedInSight(sectionsRef, section, `${ready}:${sections.join()}`);

  const open = (next: ServerAdminSection, part?: string) => {
    if (next === section && !part) return;
    void mayLeaveSettings(next).then((leave) => { if (leave) pushRoute(serverAdminHref({ section: next, part })); });
  };
  // "앱 관리" names the tab or the app it shows in the address, for a page opened again and a link of it.
  const showApps = useCallback((shown: ManageAppsPlace) => replaceRoute(serverAdminHref({ section: "server-apps",
    ...(shown.app ? { appRow: shown.app } : shown.tab && shown.tab !== "installed" ? { part: shown.tab } : {}) })), []);
  const leave = () => void mayLeaveSettings().then((go) => { if (go) pushRoute(serverAdminWayBack()); });
  const serverName = administrator.settings ? serverDisplayName({ name: administrator.settings.serverName, alias: administrator.settings.serverAlias }) : "";
  const back = (
    <button type="button" className={styles.back} onClick={leave} data-server-admin-back>
      <ChevronLeft size="small" aria-hidden="true" />
      <img className={styles.mark} src={pageMarkSource()} alt="" aria-hidden="true" />
      <span>{t("page.back")}</span>
    </button>
  );

  // The press that opens it draws its frame at once, the way back in it; what
  // the page holds, and whether it is the person's at all, follow as the
  // server says (a NAS's answers take some hundred milliseconds).
  // A read that failed, or one unanswered a few seconds on, says so in the
  // panel with a way to read again, which turns back to the waiting frame.
  if (!ready) {
    const said = start.failure !== null ? userFailureText(start.failure, t("page.readFailed"), tw("common:labels.reference"))
      : start.unanswered ? t("page.unanswered") : "";
    return (
      <div className={styles.page} data-server-admin="loading" aria-busy={said ? undefined : "true"} data-phone={phone ? "true" : undefined}>
        <nav className={styles.nav}>{back}</nav>
        <div className={windowStyles.panel}>
          {said ? (
            <div className={windowStyles.content}>
              <ListNotice role="alert" onRetry={start.retry} data-server-admin-read-failed={start.failure !== null ? "failed" : "unanswered"}>{said}</ListNotice>
            </div>
          ) : null}
        </div>
      </div>
    );
  }
  // The former list of every workspace, the organizations' own now: there for one who administers theirs.
  if (place.moved === "workspaces") {
    return (
      <div className={styles.page} data-server-admin="moved" data-phone={phone ? "true" : undefined}>
        <nav className={styles.nav}>{back}</nav>
        <main className={windowStyles.panel}><ServerMovedWorkspaces session={session} workspace={workspace} failure={workspaceFailure}
          onReadAgain={() => setWorkspaceReads((count) => count + 1)} /></main>
      </div>
    );
  }
  if (sections.length === 0) {
    return (
      <main className={styles.missing} data-server-admin="missing">
        <img className={styles.missingMark} src={pageMarkSource()} alt="" aria-hidden="true" />
        <h1>{tr("notFoundTitle")}</h1>
        <p>{tr("notFoundBody")}</p>
        <button type="button" onClick={() => pushRoute("/")}>{tr("openHome")}</button>
      </main>
    );
  }
  return (
    <InSettingsContext.Provider value>
      <div className={styles.page} data-server-admin={section} data-phone={phone ? "true" : undefined}>
        <nav className={styles.nav} aria-label={title}>
          {back}
          <div className={styles.head}>
            <h1 className={styles.headTitle}>{title}</h1>
            {serverName ? <span className={styles.headServer} data-server-admin-name {...ownWords()}>{serverName}</span> : null}
          </div>
          <div ref={sectionsRef} className={styles.sections}>
            {sections.map((item) => (
              <button key={item} type="button" className={windowStyles.navItem}
                data-server-admin-section={item} data-active={item === section ? "true" : undefined}
                aria-current={item === section ? "page" : undefined} onClick={() => open(item)}>
                <SettingsSectionIcon section={item} />
                <span className={windowStyles.navLabel}>{labels.section(item)}</span>
                {item === "server-updates" && administrator.settings?.updates.marked ? (
                  <span className={windowStyles.updateMarker} data-update-available aria-label={labels.newVersion} />
                ) : null}
              </button>
            ))}
          </div>
        </nav>
        <main ref={panelRef} className={windowStyles.panel} aria-labelledby="server-admin-section-title">
          <div className={windowStyles.content} data-settings-content={section}>
            <h2 id="server-admin-section-title" className={windowStyles.title}>{labels.section(section)}</h2>
            {labels.subtitle(section, NO_WORKSPACE_ACCESS) ? <p className={windowStyles.subtitle}>{labels.subtitle(section, NO_WORKSPACE_ACCESS)}</p> : null}
            {section === "server-sso" && ServerSSO ? (
              <>
              {administrator.settings ? <PersonSteps session={session} section="sso" onDone={() => setSsoStepsDone((done) => done + 1)} /> : null}
              <ServerSSO key={ssoStepsDone} session={session}
                onOpenManagedPeople={sections.includes("server-managed") ? () => open("server-managed") : undefined} />
              </>
            ) : section === "server-managed" && !administrator.settings && ManagedUsers ? (
              <ManagedUsers session={session} organizationId={workspace?.organizationId ?? ""} place="server" account={place.account} />
            ) : administrator.settings ? (
              <SettingsPageTitle.Provider value={labels.section(section)}>
                <RevokedImport session={session} id={place.revokedImport ?? ""} />
                <Fragment key={readAgain}>
                  <AdministratorSettingsContent
                    key="server"
                    section={section.slice("server-".length) as AdministratorSettingsSection}
                    session={session}
                    initialSettings={administrator.settings}
                    onSettingsChange={administrator.setSettings}
                    apps={section === "server-apps" ? manageAppsPlaceOf(place) : undefined}
                    onAppsPlace={showApps}
                    heldMove={place.heldMove}
                    askedBelongings={place.part === "belongings"}
                    askedAccount={section === "server-users" ? place.account : undefined}
                    onSelectSection={(next) => open(`server-${next}` as ServerAdminSection)}
                    onOpenConnections={sections.includes("server-sso") ? () => open("server-sso") : undefined}
                    onOpenOrganizationAudit={organizationAudit}
                    managed={ManagedUsers ? (
                      <ManagedUsers session={session} organizationId={workspace?.organizationId ?? ""} place="server" account={place.account} />
                    ) : <p className={styles.none}>{tw("managedUsersEmpty")}</p>}
                  />
                </Fragment>
              </SettingsPageTitle.Provider>
            ) : null}
          </div>
        </main>
      </div>
    </InSettingsContext.Provider>
  );
}
