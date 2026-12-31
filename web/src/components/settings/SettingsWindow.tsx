import { PersonAvatar } from "@/components/people/PersonAvatar";
import { SearchClearButton } from "@/components/PageActionSearch";
import { fieldEscape } from "@/lib/fieldKeyBoundary";
import { InSettingsContext } from "./settingsSurface";
import { Fragment, useCallback, useDeferredValue, useEffect, useId, useLayoutEffect, useMemo, useRef, useState, type ReactNode, type RefObject } from "react";
import { useTranslation } from "react-i18next";
import { AccountSettingsContent, type AccountSettingsSection } from "@/components/account/AccountSettingsPage";
import { fetchRuntimeConfig } from "@/lib/runtimeConfigService";
import { ImportSettingsSection } from "@/components/import/ImportSettingsSection";
import { OwnConnectionsSection } from "./OwnConnectionsSection";
import { WorkspaceAIConnections } from "./WorkspaceAIConnections";
import type { AdministratorSettings } from "@/administratorWire.generated";
import { api } from "@/api";
import { ArrowUpRightIcon, X } from "@/icons/leafen";
import { SERVER_ADMIN_LINE } from "@/components/serverAdmin/serverAdminModel";
import { Backdrop, useOverlayLayer } from "@/lib/overlayLayer";
import { clearSessionIfCurrent, loadSession } from "@/lib/authSessionStore";
import { forgetAccountOnDevice } from "@/lib/accountDeviceCopies";
import type { BrowserLocalLockSettings } from "@/lib/localLockBrowserSettings";
import { pageHref } from "@/lib/navigation";
import { developerToolsHref, pushRoute, pushRouteClosingWindow, replaceRoute } from "@/lib/router";
import { requestWorkspaceCreateFrom } from "@/lib/openWorkspace";
import { scrollStartBeforePaint } from "@/lib/scrollStartBeforePaint";
import type { Session, Workspace } from "@/types";
import { SettingsOrganizationName, SettingsSearchMark, SettingsSectionIcon, SettingsSubtitleGuide, useSettingsLabels } from "./settingsWindowLabels";
import { searchSettings } from "./settingsWindowSearch";
import { SettingsSearchResults } from "./SettingsSearchResults";
import { useFoundSettingsRow, type FoundSettingsRow } from "./settingsFoundRow";
import { useSettingsRowWrap } from "./settingsRowWrap";
import { useSelectedInSight } from "./useSelectedInSight";
import { useSettingsPartReveal } from "./useSettingsPartReveal";
import { backSettingsStep } from "./settingsSteps";
import {
  PHONE_SETTINGS_SECTIONS,
  settingsGroups,
  visibleSettingsSection,
  type SettingsAccess,
  type SettingsPlace,
  type SettingsSection,
  type SettingsWindowState,
} from "./settingsWindowModel";
import {
  useWorkspaceSettingsAccess,
  WorkspaceSettingsContent,
  type WorkspaceSettingsAccess,
} from "./WorkspaceSettingsPage";
import { mayLeaveSettings } from "./settingsUnsaved";
import { useSettingsReadAgain } from "./useSettingsReadAgain";
import styles from "./SettingsWindow.module.css";
import { SettingsPageTitle } from "./SettingsSectionTitle";
import { serverDisplayName } from "@/lib/serverName";
import { useSidebarLayout } from "@/components/shell/AppShell";
import { SettingsPhoneDangerZone, SettingsPhoneHead, phoneMoreGroups, SettingsPhoneMore, SettingsPhoneSection, useSettingsPhoneScreenFocus } from "./SettingsPhoneScreen";
import { AccountSecurityShareProvider } from "@/components/account/AccountSecurityShare";
import touchHead from "./SettingsTouchHead.module.css";
import touchWindow from "./SettingsTouchWindow.module.css";

type SettingsWindowProps = {
  /** What had the focus when the window was asked for, given it back on closing (useSettingsWindow). */
  opener?: RefObject<HTMLElement | null>;
  state: SettingsWindowState;
  /** Shows a section; the server management page's are its own, opening there with the rows found (`lit`) lit. */
  onSelect: (section: SettingsSection, lit?: string[]) => void;
  /** Shows the account's email page, or its section again. */
  onEmail: (shown: boolean) => void;
  /** Closes it as something else opens, which a phone's way back leads back from. */
  onClose: () => void;
  /** Closes it on the page under it. */
  onLeave: () => void;
  session: Session;
  onSession: (session: Session | null) => void;
  localLockSettings: BrowserLocalLockSettings;
  workspace: Workspace | null;
  workspaces: Workspace[];
  /** False while the person's workspaces are still being read: an address opened the window as the product started. */
  workspacesRead?: boolean;
  onImported: () => void;
  onWorkspaceChange: (workspace: Workspace) => void;
  onWorkspaceDeleted: (workspaceId: string) => void | Promise<void>;
  /** The person left the workspace shown: the window closes on the home of another. */
  onWorkspaceLeft: () => Promise<void>;
  onWorkspaceRefresh: () => Promise<void>;
  /** The server's settings, for its administrators only; whether the server has said if the account is one (false while it is read). */
  administratorSettings: AdministratorSettings | null; administratorKnown?: boolean;
  onAdministratorSettingsChange: (settings: AdministratorSettings) => void;
};

/**
 * Settings: a window over the current screen with the account,
 * the workspace and its administration listed at its side; Escape, its close button or a click beside it closes it.
 */
export function SettingsWindow(windowProps: SettingsWindowProps) {
  // Changes a section hasn't saved are asked about before the window closes
  // or moves to a section that drops them (settingsUnsaved.ts).
  const current = windowProps.state.section;
  const props: SettingsWindowProps = {
    ...windowProps,
    onClose: () => void mayLeaveSettings().then((leave) => { if (leave) windowProps.onClose(); }),
    onLeave: () => void mayLeaveSettings().then((leave) => { if (leave) windowProps.onLeave(); }),
    onSelect: (section, lit) => {
      if (section === current) windowProps.onSelect(section, lit);
      else void mayLeaveSettings(section).then((leave) => { if (leave) windowProps.onSelect(section, lit); });
    },
  };
  const { onLeave } = props;
  const labels = useSettingsLabels();
  const dialogRef = useRef<HTMLElement>(null);
  const searchRef = useRef<HTMLInputElement>(null);

  // A layer over the page: Escape closes it once whatever opened over it
  // has closed, and the page stays still under it. Focus enters the window
  // on "검색 설정" — unless a section took
  // it first (the invite field) — and returns to its opener. On a phone,
  // which has no search there, the window itself takes it (overlayLayer.ts).
  const { phone, touch } = useSidebarLayout(true);
  const { zIndex } = useOverlayLayer(true, { kind: "dialog", searchKeys: "p-over", ref: dialogRef, modalOwned: () => [dialogRef.current?.parentElement], onEscape: onLeave,
    initialFocus: phone ? dialogRef : searchRef, returnFocusRef: windowProps.opener });

  const workspace = props.workspace ?? null;
  // One tree whether or not the workspace is known yet: settings opened by an
  // address before it was read kept the layout above, and switched to another
  // once it came, dropping what its sections held.
  const workspaceAccess = useWorkspaceSettingsAccess({
    section: workspace ? props.state.section : "account", session: props.session,
    workspace: workspace ?? NO_WORKSPACE, workspaces: props.workspaces,
  });
  return (
    <div className={styles.overlay} style={{ zIndex }} data-settings-window>
      <Backdrop className={styles.backdrop} onClick={onLeave} />
      <section
        ref={dialogRef}
        className={`${styles.dialog} ${touch && !phone ? touchWindow.window : ""}`}
        role="dialog"
        aria-modal="true"
        aria-label={labels.title}
        tabIndex={-1}
      >
        <InSettingsContext.Provider value>
          <SettingsLayout {...props} workspace={workspace} workspaceAccess={workspace ? workspaceAccess : null} searchRef={searchRef} phone={phone}
            touchList={touch && !phone} />
        </InSettingsContext.Provider>
        {phone ? null : <button type="button" className={styles.close} aria-label={labels.close} onClick={onLeave}>
          <X size="regular" aria-hidden="true" />
        </button>}
      </section>
    </div>
  );
}

// Stands in while no workspace is known: its settings are read only for one.
const NO_WORKSPACE = { id: "", organizationId: "" } as Workspace;
// How long the list waits for the reads that add items before it shows what it has.
const SETTINGS_LIST_WAIT_MS = 3_000;

function SettingsLayout({
  workspace,
  workspaceAccess,
  searchRef,
  phone,
  touchList,
  ...props
}: SettingsWindowProps & { workspace: Workspace | null; workspaceAccess: WorkspaceSettingsAccess | null; searchRef: RefObject<HTMLInputElement | null>; phone: boolean; touchList: boolean }) {
  const { t } = useTranslation("workspaceSettingsDialog");
  const labels = useSettingsLabels();
  const titleId = useId();
  const navRef = useRef<HTMLElement>(null);
  const panelRef = useRef<HTMLDivElement>(null);
  const [query, setQuery] = useState("");
  const [foundRow, setFoundRow] = useState<FoundSettingsRow | null>(null);
  const { onSession } = props;
  // The server says whether it has the app platform; a certified build has
  // none, and the App Store edition says why there.
  const [appPlatform, setAppPlatform] = useState<boolean | null>(null);
  useEffect(() => {
    let live = true;
    void fetchRuntimeConfig()
      .then(({ config }) => { if (live) setAppPlatform(config.appPlatform || config.appPlatformMissing !== ""); })
      .catch(() => { if (live) setAppPlatform(false); });
    return () => { live = false; };
  }, []);
  // The list waits for the reads that add items to it: an item put in above the pointer moved the one under it as it was
  // pressed, and the press went nowhere. A read that failed
  // settles it too, without its items, and so does one that hasn't answered
  // in a few seconds (2026-11-07: on a network that stopped the list stayed
  // empty for over a minute).
  const [listWaitOver, setListWaitOver] = useState(false);
  useEffect(() => {
    const timer = window.setTimeout(() => setListWaitOver(true), SETTINGS_LIST_WAIT_MS);
    return () => window.clearTimeout(timer);
  }, []);
  const access: SettingsAccess = {
    workspace: workspaceAccess !== null,
    restricted: workspace?.restricted === true, guest: workspace?.guest === true,
    canManage: workspaceAccess?.canManage ?? false,
    canUseImports: workspaceAccess !== null,
    canViewEnterprise: workspaceAccess ? workspaceAccess.canViewEnterprise : false,
    enterpriseItems: workspaceAccess?.enterpriseItems ?? { security: false, identity: false },
    canReadOrganization: workspaceAccess ? workspaceAccess.canReadOrganization : false, organizationParts: workspaceAccess?.organizationParts,
    organizationBilling: workspaceAccess?.organizationBilling === true, administrator: props.administratorSettings !== null,
    appPlatform: appPlatform === true,
    touchList, userId: props.session.user.id, workspacePending: !listWaitOver && props.workspacesRead === false,
  };
  const listPending = !listWaitOver && (props.workspacesRead === false || props.administratorKnown === false || (props.administratorSettings !== null && appPlatform === null)
    || (workspaceAccess !== null && (
      (workspaceAccess.canViewEnterprise === null && workspaceAccess.enterprise.loading)
      || (workspaceAccess.canReadOrganization === null && workspaceAccess.organizationSettings.loading))));
  const section = visibleSettingsSection(props.state.section, access);
  const emailManagementOpen = section === "account" && props.state.email === true;
  // A phone lays the person's own sections on one long screen (SettingsPhoneScreen.tsx),
  // opening at the one asked for; another section is a screen of its own,
  // whose "‹" goes back to the screen it was opened from, where that was left (settingsSteps.ts).
  const phoneRoot = phone && (PHONE_SETTINGS_SECTIONS as readonly SettingsSection[]).includes(section);
  // The press that opens the window draws its frame — the list, the search,
  // the head and the section's title — on its own frame, and the section's
  // content in a draw after it (React's deferred value, which yields to the
  // frame): drawn in the press, the content's first drawing put the window's
  // first paint at 135–167 ms, past the 150 a press has, on a NAS's condition
  // with a device half as fast (2026-11-14; 77–103 ms so, the content 50–60
  // ms later).
  const contentDrawn = useDeferredValue(true, false);
  // The long screen draws the sections down to the one it opens at first and
  // the rest a frame after them, so the press shows the screen at once.
  const [phoneRestShown, setPhoneRestShown] = useState(false);
  useEffect(() => {
    if (!phoneRoot || phoneRestShown || !contentDrawn) return undefined;
    const frame = window.requestAnimationFrame(() => setPhoneRestShown(true));
    return () => window.cancelAnimationFrame(frame);
  }, [phoneRoot, phoneRestShown, contentDrawn]);
  // Another section, or the email page, opens at its title (2026-10-27: it
  // opened at the scroll the section before had, its title out of sight),
  // put there before the frame drawing it paints: set as the draw ended, the
  // scroll made the browser work out the new section's styles and layout
  // there and then, even at the top already. A part or found
  // row brought into sight in that frame puts it back first, measured from
  // the top.
  useLayoutEffect(() => scrollStartBeforePaint([panelRef.current]), [section, emailManagementOpen]);
  // A link to a part of the section (an organization's SSO, say) opens at that part (useSettingsPartReveal).
  const revealed: Partial<SettingsPlace> | undefined = props.state.step?.place
    ?? (phoneRoot && !emailManagementOpen ? { part: `section-${section}` } : undefined);
  const part = props.state.section === section ? props.state.part ?? revealed?.part : undefined;
  // Asked for once more, the same place as before, it is shown anew: each ask is a state of its own.
  const shownBy = useMemo(() => ({ section, asked: props.state }), [section, props.state]);
  useSettingsPartReveal(panelRef, part, shownBy, props.state.part ? undefined : revealed?.at);
  // A screen that asks for a row lit opens at it lit, as a found row is.
  const lit = props.state.lit;
  useEffect(() => {
    if (lit?.length) setFoundRow({ section: props.state.section, titles: lit, picked: Date.now() });
  }, [lit, props.state.section]);
  useFoundSettingsRow(panelRef, foundRow, section);
  // Another section opens with the row it was asked for lit, or with none.
  const openSection = (item: SettingsSection, rows?: string[]) => {
    setFoundRow(rows ? { section: item, titles: rows, picked: Date.now() } : null);
    props.onSelect(item, rows);
  };
  const readAgain = useSettingsReadAgain(panelRef, workspaceAccess, props.onWorkspaceRefresh, section);
  // A found row reads as its page does, with the values the page puts in
  // (2026-11-06: "서버 이름" showed "비우면 {{alias}}입니다").
  const searchValues = {
    alias: serverDisplayName({ name: "", alias: props.administratorSettings?.serverAlias ?? "" }),
    workspace: workspace?.name ?? "",
  };
  useSelectedInSight(navRef, section, settingsGroups(access).flatMap((group) => group.sections).join());
  useSettingsRowWrap(panelRef, section);
  const displayName = props.session.user.name || props.session.user.email.split("@")[0] || "?";
  // The account's section is named as the list names it, by the person.
  const searchNames = { ...labels, section: (item: SettingsSection) => item === "account" ? displayName : labels.section(item) };
  const searchResults = searchSettings(query, access, searchNames, (key) => t(key, searchValues));
  // The account's item shows its picture.
  const [avatar, setAvatar] = useState("");
  useEffect(() => {
    const controller = new AbortController();
    api.readAccountProfile(props.session, controller.signal)
      .then((profile) => setAvatar(profile.avatar))
      .catch(() => undefined);
    return () => controller.abort();
  }, [props.session]);

  // A deleted account's server sessions are already gone; this device
  // forgets it as signing out does.
  const accountDeleted = useCallback(async () => {
    forgetAccountOnDevice(props.session.user.id);
    if (!await clearSessionIfCurrent(props.session)) return;
    onSession(loadSession());
    replaceRoute("/");
  }, [onSession, props.session]);

  const accountContent = (item: AccountSettingsSection, emailOpen: boolean) => (
    <AccountSettingsContent
      section={item}
      session={props.session}
      workspaceId={workspace && !workspace.guest ? workspace.id : null} organizationId={workspace?.organizationId || null}
      onSession={onSession}
      onAccountDeleted={accountDeleted}
      localLockSettings={props.localLockSettings}
      emailManagementOpen={emailOpen}
      onEmailManagementChange={props.onEmail}
    />
  );
  let content: ReactNode = null;
  if (section === "account" || section === "preferences" || section === "notifications" || section === "servers") {
    content = accountContent(section, emailManagementOpen);
  } else if (section === "integrations" && (!workspace || workspace.guest)) {
    content = <OwnConnectionsSection session={props.session} />;
  } else if (section === "connections" && !workspace) {
    content = <WorkspaceAIConnections session={props.session} workspace={null} onNavigate={(path) => { props.onClose(); pushRouteClosingWindow(path); }} />;
  } else if (section === "import" && workspace) {
    content = <ImportSettingsSection session={props.session} workspaceId={workspace.id} workspaceName={workspace.name} destination={props.state.importPlace}
      asked={props.state} initialSource={props.state.importSource} arrival={props.state.importArrival} tool={props.state.importTool}
      byLink={props.state.importedByLink}
      onNewWorkspaceFromLeafen={(file) => { props.onLeave(); requestWorkspaceCreateFrom("leafen", file); }}
      onNavigate={(path) => { props.onClose(); pushRouteClosingWindow(path); }} />;
  } else if (workspace && workspaceAccess) {
    content = (
      <WorkspaceSettingsContent
        section={section}
        access={workspaceAccess}
        inviteAsked={props.state.invite === true && section === "people" ? props.state : null}
        requestsTab={touchList && props.state.section === "requests"}
        session={props.session}
        workspace={workspace}
        workspaces={props.workspaces}
        onWorkspaceChange={props.onWorkspaceChange}
        onWorkspaceDeleted={props.onWorkspaceDeleted}
        onWorkspaceLeft={props.onWorkspaceLeft}
        onWorkspaceRefresh={props.onWorkspaceRefresh}
        onSelectSection={openSection}
        serverAdministrator={props.administratorSettings !== null}
        part={part}
        appRow={props.state.section === section ? props.state.appRow : undefined}
        onOpenPage={(pageId) => {
          props.onClose();
          pushRoute(pageHref(pageId));
        }}
        onNavigate={(path) => { props.onClose(); pushRouteClosingWindow(path); }}
      />
    );
  }

  const subtitle = labels.subtitle(section, access) ? <p className={styles.subtitle} data-settings-subtitle>
    {labels.subtitle(section, access)}<SettingsOrganizationName section={section} access={access} /><SettingsSubtitleGuide section={section} />
    {/* "개발자 도구 열기 ↗" at the subtitle's end. */}
    {section === "developer" ? <a href={developerToolsHref("start")} className={styles.subtitleLink} data-developer-tools-open
      onClick={(event) => {
        // Opened in a tab of its own, the settings stay as they are.
        if (event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return;
        event.preventDefault(); props.onClose(); pushRouteClosingWindow(developerToolsHref("start"));
      }}>
      {t("developerTools.open")}<ArrowUpRightIcon size="small" aria-hidden="true" /></a> : null}
  </p> : null;

  const titleAction = <div className={styles.titleAction} data-settings-title-action />;
  useSettingsPhoneScreenFocus(panelRef, phone ? phoneRoot ? emailManagementOpen ? "email" : "list" : section : null);
  if (phone) {
    // The account's email page is a screen of its own here too, its "‹" back to the account's place.
    const emailShown = phoneRoot && emailManagementOpen;
    const listShown = phoneRoot && !emailShown;
    const back = () => {
      if (backSettingsStep()) return;
      if (emailShown) props.onEmail(false);
      else props.onLeave();
    };
    // 사람 opened on its own (the drawer's row) has "완료" in place of "‹": no screen is behind it.
    const peopleAlone = section === "people" && (props.state.step?.depth ?? 1) === 1;
    return (
      <>
        <SettingsPhoneHead titleId={titleId} onBack={peopleAlone ? undefined : back} onDone={peopleAlone ? props.onLeave : undefined}
          title={emailShown ? t("emailManagementTitle") : listShown ? labels.title : labels.section(section)} />
        <div ref={panelRef} className={styles.panel} role="region" aria-labelledby={titleId} data-settings-phone={listShown ? "list" : "screen"}>
          <div className={styles.content} data-settings-content={emailShown ? "account" : section}>
            {listShown ? <>
              {/* The sections share the account's security: the password and passkeys stand in the preferences here. */}
              <AccountSecurityShareProvider key={readAgain} session={props.session} onSession={onSession} phonePlaces>
                {PHONE_SETTINGS_SECTIONS.slice(0, phoneRestShown ? undefined : PHONE_SETTINGS_SECTIONS.indexOf(section as AccountSettingsSection) + 1).map((item) => (
                  <SettingsPhoneSection key={item} part={`section-${item}`} title={labels.section(item)}>
                    {contentDrawn ? <SettingsPageTitle.Provider value={labels.section(item)}><Fragment key={readAgain}>{accountContent(item, false)}</Fragment></SettingsPageTitle.Provider> : null}
                  </SettingsPhoneSection>
                ))}
              </AccountSecurityShareProvider>
              {phoneRestShown ? <SettingsPhoneDangerZone session={props.session} onDeleted={accountDeleted} workspace={workspace} owned={props} /> : null}
              {phoneRestShown ? <SettingsPhoneMore groups={phoneMoreGroups(access)}
                newVersion={props.administratorSettings?.updates.marked === true}
                onOpen={openSection} /> : null}
            </> : emailShown ? contentDrawn ? <Fragment key={readAgain}>{accountContent("account", true)}</Fragment> : null : <>
              {/* The head names the screen; a section's link at its title's end and the line under it stay (사람's not). */}
              <div className={styles.titleAction} data-settings-title-action />
              {section === "people" ? null : subtitle}
              {contentDrawn ? <SettingsPageTitle.Provider value={labels.section(section)}><Fragment key={readAgain}>{content}</Fragment></SettingsPageTitle.Provider> : null}
            </>}
          </div>
        </div>
      </>
    );
  }

  return (
    <>
      <nav ref={navRef} className={styles.nav} aria-label={t("ariaSettingsNavigation", { title: labels.title })}>
        <div className={styles.search}>
          <SettingsSearchMark wide={touchList} />
          <input
            ref={searchRef}
            type="text"
            value={query}
            placeholder={labels.searchPlaceholder}
            aria-label={labels.searchPlaceholder}
            onChange={(event) => setQuery(event.target.value)}
            onKeyDown={(event) => {
              // Escape clears a search before it closes the window.
              if (!fieldEscape(event) || !query) return;
              event.preventDefault();
              setQuery("");
            }}
          />
          <SearchClearButton value={query} onClear={() => setQuery("")} />
        </div>
        {query.trim() ? (
          <SettingsSearchResults
            results={searchResults}
            noResults={labels.noResults(query)}
            accountIcon={<PersonAvatar className={styles.navAvatar} avatar={avatar} name={displayName} size={20} />}
            onOpen={(section, rows) => { setQuery(""); openSection(section, rows); }}
          />
        ) : <div className={styles.navGroups} data-pending={listPending ? "true" : undefined} inert={listPending}>{settingsGroups(access).map((group) => (
          <div key={group.id} className={styles.navGroup} data-settings-group={group.id}>
            <div className={styles.navGroupLabel}>{labels.group(group.id)}</div>
            {group.sections.map((item) => (
              <button
                key={item}
                type="button"
                className={styles.navItem}
                data-settings-section={item}
                data-active={item === section ? "true" : undefined}
                aria-current={item === section ? "page" : undefined}
                onClick={() => openSection(item)}
              >
                {item === "account" ? (
                  <PersonAvatar className={styles.navAvatar} avatar={avatar} name={displayName} size={touchList ? 22 : 20} />
                ) : <SettingsSectionIcon section={item} size={touchList ? "wide" : "regular"} />}
                <span className={item === "account" ? `${styles.navLabel} ${styles.navPerson}` : styles.navLabel} data-settings-nav-label>
                  {item === "account" ? displayName : labels.section(item)}</span>
                {/* The server management page opens on its own: its line says so, and marks a newer version (updatesSeen.ts). */}
                {item === SERVER_ADMIN_LINE && props.administratorSettings?.updates.marked ? (
                  <span className={styles.updateMarker} data-update-available aria-label={labels.newVersion} />
                ) : null}
                {item === SERVER_ADMIN_LINE ? <ArrowUpRightIcon size="small" aria-hidden="true" data-settings-leaves /> : null}
              </button>
            ))}
          </div>
        ))}</div>}
      </nav>
      <div ref={panelRef} className={styles.panel} role="region" aria-labelledby={titleId}>
        <div className={`${styles.content} ${section === "account" && emailManagementOpen ? styles.emailContent : ""} `
          + `${touchList ? touchHead.head : ""}`}
          data-settings-content={section} data-settings-touch={touchList || undefined}>
          {section === "account" && emailManagementOpen ? <div id={titleId} className={styles.breadcrumb}>
            <button type="button" onClick={() => props.onEmail(false)}>{labels.section("account")}</button>
            <span aria-hidden="true">/</span><span>{t("emailManagementTitle")}</span>
          </div> : <>
            <h2 id={titleId} className={styles.title}>{labels.section(section)}</h2>
            {/* What a section shows at the end of the title's line (사람's directory link); a wider touch screen's after the line under it (SettingsTouchHead). */}
            {touchList && subtitle ? <div className={touchHead.subline}>{subtitle}{titleAction}</div> : <>{titleAction}{subtitle}</>}
          </>}
          {contentDrawn ? <SettingsPageTitle.Provider value={labels.section(section)}><Fragment key={readAgain}>{content}</Fragment></SettingsPageTitle.Provider> : null}
        </div>
      </div>
    </>
  );
}
