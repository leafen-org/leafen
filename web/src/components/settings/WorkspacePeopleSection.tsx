import { useCallback, useEffect, useId, useMemo, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { useTranslation } from "react-i18next";
import { api } from "@/api";
import { ImportedPeopleMapping } from "@/components/ImportedPeopleMapping";
import { keptByPlatformApp } from "@/components/apps/workspaceApp";
import { OpenInNew } from "@/icons/leafen";
import { useSettingsStepTab } from "./settingsSteps";
import { NativeTab, useNativeTabs } from "@/lib/nativeTabs";
import { canMakeNativeWorkspaceGroups } from "@/lib/nativeWorkspaceRolePolicy";
import { organizationModule } from "@/lib/organizationModule";
import { PEOPLE_DIRECTORY_HREF, usePeopleProfileSettings } from "@/lib/peopleProfiles";
import { useAccessRevision } from "@/lib/workspaceChangeCheck";
import { useProductToast } from "@/lib/productToast";
import type { Session, Workspace } from "@/types";
import { workspaceMembershipBounds, type WorkspaceGuestDirectoryItem } from "@/workspaceMembershipWire.generated";
import { styles } from "./workspaceSettingsOverviewStyles";
import { EmptyLineReadFailed } from "./SettingsRowNotice";
import { useWorkspacePeople } from "./useWorkspacePeople";
import { useWorkspaceLeaving } from "./useWorkspaceLeaving";
import { useWholeWorkspaceMembers } from "./useWholeWorkspaceMembers";
import { useWorkspaceInvitationWindows, useWholeWorkspaceInvitations } from "./useWorkspaceInvitations";
import { useWorkspaceMemberWindows } from "./useWorkspaceMemberWindows";
import { workspaceMemberLabel, type WorkspaceMemberSort } from "./workspaceMemberTableModel";
import type { WorkspaceMemberDirectoryItem } from "@/workspaceMembershipWire.generated";
import { GuestInviteSecurityNote } from "./GuestInviteSecurityNote";
import { WorkspaceGuestLinks } from "./WorkspaceGuestLinks";
import { WorkspaceGuestList } from "./WorkspaceGuestList";
import { WorkspaceInviteLinkControls } from "./WorkspaceInviteLinkControls";
import { WorkspaceMemberTable } from "./WorkspaceMemberTable";
import { WorkspaceAddMembersDialog, type WorkspaceAddMembersResult } from "./WorkspaceAddMembersDialog";
import { addWorkspaceMembers } from "./workspaceMemberAdds";
import { invitationsMailFollow, useInvitationToast } from "./useInvitationToast";
import addMembersStyles from "./WorkspaceAddMembersDialog.module.css";
import { workspaceMemberRoleName } from "./WorkspaceMemberRoleMenu";
import { WorkspaceGroupsTab } from "./WorkspaceGroupsTab";
import { WaitingRequestsLine } from "./WaitingRequestsLine";
import { WorkspaceRequestsSection } from "./WorkspaceRequestsSection";
import { readEveryWindow } from "@/lib/listWindows";
import { WorkspacePeopleCsvIconButton } from "./WorkspacePeopleCsvExport";
import { SettingsSearchToggle } from "./SettingsSearchToggle";
import { useSidebarLayout } from "@/components/shell/AppShell";
import analyticsStyles from "./WorkspaceAnalytics.module.css";
import groupStyles from "./WorkspaceGroups.module.css";
import phoneCss from "./WorkspacePeoplePhone.module.css";

type PeopleTab = "members" | "guests" | "groups" | "requests";

// 사람's tabs: 멤버 n · 게스트 n · 그룹 n, the members first and
// open, right under the link row. Leafen has no plans and works as a workspace
// with no plan limit, and connects to no outside contacts, so it has no
// contacts tab.
const PEOPLE_TABS: readonly PeopleTab[] = ["members", "guests", "groups"];
// A wider touch screen's: 멤버 n · 그룹 n · 게스트 n · 요청 n, a 0
// shown too, the tabs at the page's top and the invite link under them in
// 멤버's own; its 요청 is this tab, not an item of the settings' list.
const TOUCH_PEOPLE_TABS: readonly PeopleTab[] = ["members", "groups", "guests", "requests"];
// The roles a search by a role's name finds the people of.
const MEMBER_ROLES = ["owner", "member", "restricted"] as const;

export function WorkspacePeopleSection({
  addAsked = null,
  initialTab,
  onNavigate,
  onOpenApps,
  onOpenApp,
  onOpenSecurity,
  onOpenAdminRoles,
  onWorkspaceLeft,
  onWorkspaceRefresh,
  session,
  workspace,
}: {
  /** The ask it opens its add window by, as "멤버 초대" does: another ask opens the window again, closed meanwhile. */
  addAsked?: object | null;
  /** The tab it opens at: a wider touch screen's "요청" asked for by its address. */
  initialTab?: "requests";
  /** Opens the security settings at who invites whom, from the guests' note and the touch "요청" tab's. */
  onOpenSecurity?: () => void;
  /** Opens 조직's admin roles, for the organization's owner, who gives them. */
  onOpenAdminRoles?: () => void;
  /** Closes the settings window on another of the app's addresses. */
  onNavigate?(path: string): void;
  /** Opens 서버 → 앱, for a server administrator. */
  onOpenApps?: () => void;
  /** Opens the row in 연결 of an app installed as its own account, where an owner changes or disconnects it. */
  onOpenApp?: (userId: string) => void;
  /** The person left the workspace from their own row. */
  onWorkspaceLeft: () => Promise<void>;
  onWorkspaceRefresh: () => Promise<void>;
  session: Session;
  workspace: Workspace;
}) {
  const { t, i18n } = useTranslation("workspaceSettingsDialog");
  const { phone, touch } = useSidebarLayout(true);
  const touchTabs = touch && !phone;
  const people = useWorkspacePeople({ onWorkspaceRefresh, session, workspace });
  const leaving = useWorkspaceLeaving({ session, workspace, onWorkspaceLeft });
  const busyActions = leaving.busy ? new Set([...people.busyActions, `remove:${session.user.id}`]) : people.busyActions;
  const [memberQuery, setMemberQuery] = useState("");
  const [memberAddError, setMemberAddError] = useState("");
  const [memberAddOpen, setMemberAddOpen] = useState(addAsked !== null);
  useEffect(() => { if (addAsked) setMemberAddOpen(true); }, [addAsked]);
  // The addresses the add window opens with: guests being made members.
  const [addInitial, setAddInitial] = useState<string[]>([]);
  const [guestReload, setGuestReload] = useState(0);
  // The members' first window, by name; all of them where the workspace has no more.
  const members = people.snapshot?.members ?? [];
  const membersWhole = !people.snapshot?.membersNext;
  const [chosenTab, setTab] = useSettingsStepTab<PeopleTab | null>("people", touchTabs ? initialTab ?? null : null);
  const tab = chosenTab ?? "members";
  // Every member, read whole only where they are all needed: the groups tab, the add window, the imported people's choices.
  const [mappingWanted, setMappingWanted] = useState(false);
  const everyone = useWholeWorkspaceMembers({ session, workspaceId: workspace.id, snapshot: people.snapshot,
    wanted: tab === "groups" || memberAddOpen || mappingWanted });
  const allMembers = everyone ?? members;
  // How many invitations wait, and all of them, read whole past their first window where an address is looked for.
  const invitationCount = people.snapshot?.invitationCount ?? 0;
  const { invitations } = useWholeWorkspaceInvitations({ session, workspaceId: workspace.id, snapshot: people.snapshot, wanted: memberAddOpen });
  // What the last add said, in the toast an add leaves wherever it is made (useInvitationToast): the table stays
  // where it is, and an invitation no mail carries has its link there to copy.
  const invitationToast = useInvitationToast();
  const { dismissMessage } = useProductToast();
  const [memberAddSaid, setMemberAddSaid] = useState("");
  // Imported people map to the owner and the members, not to apps.
  const mappingMembers = useMemo(() => allMembers
    .filter((member) => !member.app && (member.role === "owner" || member.role === "member"))
    .map((member) => ({ userId: member.userId, displayName: member.displayName, email: member.email, role: member.role })), [allMembers]);
  const memberAddPolicy = people.snapshot?.memberAddPolicy ?? "enabled";
  const normalizedMemberQuery = memberQuery.trim().toLowerCase();
  // The table's order and words: made here when every member is in hand,
  // else asked of the server a window at a time (useWorkspaceMemberWindows).
  const [memberSort, setMemberSort] = useState<WorkspaceMemberSort>({ key: "user", descending: false });
  const memberLabel = useCallback((member: WorkspaceMemberDirectoryItem) => member.app
    ? t("appAccountName", { name: workspaceMemberLabel(member) }) : workspaceMemberLabel(member), [t]);
  const memberMatches = useCallback((member: WorkspaceMemberDirectoryItem, words: string) => [
    member.displayName,
    member.email,
    member.userId,
    workspaceMemberRoleName(t, member.role === "owner" ? "owner" : member.restricted ? "restricted" : "member"),
  ].join(" ").toLowerCase().includes(words), [t]);
  const rolesNamed = useCallback((words: string) => MEMBER_ROLES
    .filter((role) => workspaceMemberRoleName(t, role).toLowerCase().includes(words)), [t]);
  const listedMembers = useWorkspaceMemberWindows({ session, workspaceId: workspace.id, snapshot: people.snapshot,
    sort: memberSort, query: memberQuery, locale: i18n.language, label: memberLabel, matches: memberMatches, rolesNamed });
  const filteredMembers = listedMembers.shown;
  const listedInvitations = useWorkspaceInvitationWindows({ session, workspaceId: workspace.id, snapshot: people.snapshot, query: memberQuery });
  const filteredInvitations = listedInvitations.shown;
  // The list's reads: the members' first, then the invitations' after them.
  const listRead = listedMembers.failure || !listedMembers.ended ? listedMembers : listedInvitations;
  // A search that finds no one keeps the table's head and says so in it;
  // a phone's list has no head and keeps its own empty line.
  const noOneListed = !listedMembers.pending && !listedMembers.failure && !listedInvitations.pending && !listedInvitations.failure
    && filteredMembers.length === 0 && filteredInvitations.length === 0;
  const searchMissedInTable = !phone && normalizedMemberQuery !== "" && !people.loading && people.snapshot !== null && noOneListed;
  const canManage = people.snapshot?.currentMember.role === "owner";
  // A restricted member sees no counts and
  // nothing about adding members: only the people they share a place with
  // are listed to them.
  const restricted = people.snapshot?.currentMember.restricted === true;
  const canMakeGroups = canManage || Boolean(people.snapshot) && !restricted && canMakeNativeWorkspaceGroups(workspace);
  // "사람 디렉토리 보기 ↗" over the link row while the workspace keeps its people list.
  const profiles = usePeopleProfileSettings();
  const directoryShown = Boolean(onNavigate) && Boolean(people.snapshot) && !restricted && profiles?.workspaceId === workspace.id && profiles.settings.directory;
  const memberAddsDisabled = memberAddPolicy === "disabled" || (!canManage && people.snapshot?.memberRequests !== true);
  const memberAddsEnabled = !memberAddsDisabled;
  const memberAddsReason = t(canManage ? "memberAddDisabledNotice" : "memberRequestNotAllowed");
  const memberAddsReasonId = useId();
  // An app's own workspace belongs to the app's account, which signs in
  // nowhere: its members are the people allowed to use the app, chosen at
  // 설정 → 서버 → 앱, so nobody adds or asks to add anyone here.
  const appManaged = Boolean(workspace.appInstallId);
  const reasonShown = !restricted && (appManaged || Boolean(people.snapshot && memberAddsDisabled));
  const currentError = memberAddError || leaving.error || people.error;
  const [guestCount, setGuestCount] = useState<number | null>(null);
  const [groupCount, setGroupCount] = useState<number | null>(null);
  const [requestCount, setRequestCount] = useState<number | null>(null);
  const [groupCreateOpen, setGroupCreateOpen] = useState(false);
  const tabListRef = useRef<HTMLDivElement>(null);
  // The guests' and the groups' counts show on their tabs before they open, and follow who joins and what is
  // made while one is open.
  const accessRevision = useAccessRevision();
  useEffect(() => {
    const controller = new AbortController();
    api.listWorkspaceGuests(session, workspace.id, "", controller.signal)
      .then((directory) => setGuestCount(directory.total), () => undefined);
    api.listWorkspaceGroups(session, workspace.id, controller.signal)
      .then((list) => setGroupCount(list.groups.length), () => undefined);
    if (touchTabs) void readEveryWindow(async (cursor) => {
      const page = await api.listAccessRequests(session, workspace.id, controller.signal, cursor);
      return { items: page.requests, nextCursor: page.nextCursor };
    }, controller.signal).then((list) => setRequestCount(list.length), () => undefined);
    return () => controller.abort();
  }, [accessRevision, session, touchTabs, workspace.id]);
  // A tab's count: none at 0, and none at all to a restricted
  // member. It counts people: an app's account is listed
  // among the members, marked as the app it is, and counted with no one.
  const memberCount = useMemo(() => membersWhole ? members.filter((member) => !member.app).length : people.snapshot?.peopleCount ?? 0,
    [members, membersWhole, people.snapshot]);
  const ownerCount = useMemo(() => membersWhole ? members.filter((member) => member.role === "owner" && !member.app).length
    : people.snapshot?.ownerCount ?? 0, [members, membersWhole, people.snapshot]);
  const tabCount = (item: PeopleTab) => restricted ? 0
    : item === "members" ? memberCount : (item === "guests" ? guestCount : item === "groups" ? groupCount : requestCount) ?? 0;
  const countShown = (item: PeopleTab) => !restricted && (touchTabs || tabCount(item) > 0);
  const tabName = (item: PeopleTab) => t(item === "members" ? "peopleTabMembers" : item === "guests" ? "peopleTabGuests"
    : item === "groups" ? "peopleTabGroups" : "navRequests");
  const tabLabel = (item: PeopleTab) => countShown(item) ? `${tabName(item)} ${tabCount(item)}` : tabName(item);
  // A member has no 요청.
  const peopleTabs = touchTabs ? TOUCH_PEOPLE_TABS.filter((item) => item !== "requests" || canManage) : PEOPLE_TABS;
  const tabList = useNativeTabs<PeopleTab>({
    tabs: peopleTabs.map((item) => ({ key: item, text: tabLabel(item) })),
    selected: tab, onSelect: setTab, label: t("navWorkspaceMembers"), listRef: tabListRef,
  });

  // Making guests members is Leafen's own member add, with no plan to
  // upgrade to: accounts join at once; a guest with no account opens the add
  // window with their addresses.
  async function upgradeGuests(guests: WorkspaceGuestDirectoryItem[]) {
    setMemberAddError("");
    if (guests.some((guest) => !guest.userId)) {
      setAddInitial(guests.map((guest) => guest.email));
      setMemberAddOpen(true);
      return;
    }
    const { failed } = await people.addMembers(guests.map(({ userId }) => ({ userId })));
    if (failed) setMemberAddError(failed);
    setGuestReload((value) => value + 1);
  }

  async function addMembers(emails: string[], message: string, picked: readonly { userId: string }[] = [], restricted = false): Promise<WorkspaceAddMembersResult> {
    setMemberAddError("");
    const result = await addWorkspaceMembers(people.addMembers, t, emails, message, picked, restricted);
    setMemberAddSaid(result.notice);
    invitationToast(result.notice, result.signupToken, undefined,
      invitationsMailFollow(session, workspace.id, result.follow?.mailed ?? [], result.follow?.mailFailedText ?? ""));
    return { added: result.added, error: result.error };
  }

  // The settings window's place at the end of the title's line.
  const sectionRef = useRef<HTMLElement>(null);
  const [titleAction, setTitleAction] = useState<HTMLElement | null>(null);
  useEffect(() => {
    setTitleAction(sectionRef.current?.closest("[data-settings-content]")?.querySelector<HTMLElement>("[data-settings-title-action]") ?? null);
  }, []);

  // What it says and whether it adds or asks are the member read's: none
  // until that read is in (2026-11-20: an owner saw "멤버 추가 요청" after it failed).
  const addButton = !people.snapshot || restricted || appManaged ? null : <button
    type="button"
    className={addMembersStyles.trigger}
    aria-haspopup="dialog"
    aria-expanded={memberAddsEnabled && memberAddOpen}
    disabled={!memberAddsEnabled}
    // An add that can't be used says why at the button too.
    title={memberAddsDisabled ? memberAddsReason : undefined}
    aria-describedby={reasonShown ? memberAddsReasonId : undefined}
    data-add-members-open
    // A phone's leads the screen across its width.
    data-phone-wide={phone ? "true" : undefined}
    onClick={() => { setAddInitial([]); setMemberAddOpen(true); }}
  >
    {/* An owner's on a computer reads as the window it opens, "멤버 추가하기"; a touch screen's, phone or wider,
        is the short "멤버 추가"; a member's opens their request. */}
    {t(phone ? "memberPhoneAdd" : !canManage ? "memberRequestOpen" : touch ? "memberPhoneAdd" : "addMembers")}
  </button>;

  const directoryLink = (
    <a className={styles.peopleDirectoryLink} href={PEOPLE_DIRECTORY_HREF} data-people-directory-link
      onClick={(event) => {
        if (event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return;
        event.preventDefault();
        onNavigate?.(PEOPLE_DIRECTORY_HREF);
      }}>
      {t("peopleDirectoryOpen")}
      <OpenInNew size="small" aria-hidden="true" />
    </a>
  );

  const tabActions = tab === "groups" ? (canMakeGroups ? (
    <button type="button" className={addMembersStyles.trigger} data-group-create onClick={() => setGroupCreateOpen(true)}>
      {t("groupCreate")}
    </button>
  ) : null) : <>
    <SettingsSearchToggle query={memberQuery} onQueryChange={setMemberQuery} placeholder={t("searchPeoplePlaceholder")}
      data={{ "data-people-search": "" }} />
    {canManage ? <WorkspacePeopleCsvIconButton session={session} workspace={workspace} className={groupStyles.iconButton} /> : null}
    {phone ? null : addButton}
  </>;

  return (
    <section
      ref={sectionRef}
      id="people"
      className={styles.section}
      aria-label={t("navWorkspaceMembers")}
      aria-busy={people.loading || busyActions.size > 0}
    >

      {currentError ? <div className={styles.notice} role="alert">{currentError}</div> : null}

      {reasonShown ? (
        <div id={memberAddsReasonId} className={styles.notice} data-tone="neutral" data-app-workspace-members={appManaged ? "" : undefined}>
          {appManaged ? t(keptByPlatformApp(workspace) ? (onOpenApps ? "platformWorkspaceMembersAdmin" : "platformWorkspaceMembers")
            : onOpenApps ? "appWorkspaceMembersAdmin" : "appWorkspaceMembers") : memberAddsReason}
          {appManaged && onOpenApps ? <>
            {" "}
            <button type="button" className={styles.noticeLink} data-app-workspace-members-open onClick={onOpenApps}>
              {t(keptByPlatformApp(workspace) ? "platformWorkspaceMembersOpen" : "appWorkspaceMembersOpen")}
            </button>
          </> : null}
        </div>
      ) : null}

      {/* In the settings window the link sits at the end of the title's line; elsewhere on a line of its own.
          A touch screen's has none, phone or wider: the directory opens from the library and the search there. */}
      {directoryShown && !touch ? (titleAction ? createPortal(directoryLink, titleAction)
        : <div className={styles.peopleDirectoryRow}>{directoryLink}</div>) : null}

      {phone && addButton ? <div className={phoneCss.addBlock}>{addButton}</div> : null}

      {canManage && !touchTabs ? <WorkspaceInviteLinkControls session={session} workspace={workspace} phone={phone} /> : null}
      {phone && canManage ? <div className={phoneCss.parting} aria-hidden="true" /> : null}

      <div className={groupStyles.tabRow}>
        <div {...tabList.tabListProps} ref={tabListRef} className={analyticsStyles.tabs}>
          {peopleTabs.map((item) => (
            <NativeTab key={item} state={tabList.state} tabKey={item} data-people-tab={item} className={analyticsStyles.tab}>
              {tabName(item)}
              {countShown(item) ? <span className={analyticsStyles.tabCount}>{tabCount(item)}</span> : null}
            </NativeTab>
          ))}
        </div>
        {touchTabs ? null : <div className={groupStyles.tabActions}>{tabActions}</div>}
      </div>

      {touchTabs && tab === "members" && canManage ? <WorkspaceInviteLinkControls session={session} workspace={workspace} phone={phone} /> : null}
      {/* A wider touch screen's search and add stand in their own line over the list, an owner's list named over them,
          apart from the link's row. */}
      {touchTabs && tab === "members" && canManage ? <div className={`${styles.inviteLinkText} ${phoneCss.touchManage}`} data-members-manage-head>
        <strong>{t("membersManageTitle")}</strong>
        <span>{t("membersManageDescription")}</span>
      </div> : null}
      {touchTabs && tab !== "requests" ? <div className={phoneCss.touchActions}>{tabActions}</div> : null}
      {tab === "requests" ? (
        <WorkspaceRequestsSection session={session} workspace={workspace} touchTab onOpenSecurity={onOpenSecurity} />
      ) : tab === "groups" ? (
        <WorkspaceGroupsTab session={session} workspace={workspace} members={allMembers} membersReading={!membersWhole && !everyone} canNameOwners={canManage}
          createOpen={groupCreateOpen} onCreateOpenChange={setGroupCreateOpen} onCount={setGroupCount} />
      ) : <>
      {tab === "guests" ? <>
        {people.snapshot && !canManage && !restricted ? <WaitingRequestsLine kind="guest" session={session} workspaceId={workspace.id} again="" /> : null}
        {onOpenSecurity && !touch ? <GuestInviteSecurityNote onOpenSecurity={onOpenSecurity} /> : null}
        <WorkspaceGuestLinks session={session} workspace={workspace} />
        <WorkspaceGuestList key={guestReload} session={session} workspace={workspace} query={memberQuery}
          canManage={canManage && !appManaged} onCount={setGuestCount} onOpenApp={canManage ? onOpenApp : undefined}
          onUpgrade={canManage && memberAddsEnabled && !appManaged ? (guests) => void upgradeGuests(guests) : undefined} />
      </> : <>

      {/* A workspace keeps only so many invitations waiting at a time;
          nearing that, the list says so and how to make room. */}
      {canManage && invitationCount >= workspaceMembershipBounds.memberInvitations - 10 ? (
        <p className={styles.organizationMeta} data-member-invitations-capacity={
          invitationCount >= workspaceMembershipBounds.memberInvitations ? "full" : "near"}>
          {t(invitationCount >= workspaceMembershipBounds.memberInvitations ? "invitationsFull" : "invitationsNear",
            { count: Math.min(invitationCount, workspaceMembershipBounds.memberInvitations), limit: workspaceMembershipBounds.memberInvitations })}
        </p>
      ) : null}
      {/* A failed read is said where the people show, with a way to read again — never as no members. */}
      {people.readFailed ? <EmptyLineReadFailed onRetry={people.readAgain} data-people-read-failed>{people.readFailed}</EmptyLineReadFailed> : null}
      {filteredMembers.length > 0 || filteredInvitations.length > 0 || searchMissedInTable ? (
        <WorkspaceMemberTable members={filteredMembers} invitations={filteredInvitations} session={session} workspace={workspace}
          emptyText={t("noSearchResults")} sort={memberSort} onSort={setMemberSort} ownerCount={ownerCount}
          pending={listedMembers.pending} ended={listedMembers.ended} readMore={listRead.readMore} failure={listRead.failure} onRetry={listRead.retry}
          canManage={canManage} restrictable={organizationModule()?.restrictMember !== undefined} busyActions={busyActions}
          onOwner={(userId, owner) => void people.setOwner(userId, owner)}
          onRestrict={(userId, restricted) => void people.restrictMember(userId, restricted)}
          onRemove={(userId) => void (userId === session.user.id ? leaving.leave() : people.removeMember(userId))} onOpenApp={canManage ? onOpenApp : undefined}
          onOpenAdminRoles={onOpenAdminRoles}
          onCancelInvitation={(invitationId) => {
            dismissMessage(memberAddSaid);
            void people.cancelInvitation(invitationId);
          }} />
      ) : null}
      {people.snapshot && !canManage && !restricted ? <WaitingRequestsLine kind="member" session={session} workspaceId={workspace.id}
        again={memberAddSaid} /> : null}
      {people.loading && members.length === 0 && !people.readFailed ? (
        <div className={styles.emptyState}>{t("loadingMembers")}</div>
      ) : null}

      {!people.loading && people.snapshot && noOneListed && !searchMissedInTable ? (
        <div className={styles.emptyState}>
          {normalizedMemberQuery ? t("noSearchResults") : t("noMembers")}
        </div>
      ) : null}
      </>}

      {/* A member maps the imported people of the pages they may change; the owner, the workspace's.
          One moved to another server maps them there: here the list was refused, and said the owner had no permission. */}
      {!workspace.moveState && (canManage || (people.snapshot?.currentMember.role === "member" && !restricted)) && tab === "members" ? <ImportedPeopleMapping
        bounds={people.importedPeopleBounds}
        members={mappingMembers}
        ownPagesOnly={!canManage}
        onMembersWanted={() => setMappingWanted(true)}
        service={people.importedPeopleService}
        workspaceId={workspace.id}
      /> : null}
      </>}

      {/* Over whichever tab it was opened from: a phone's "멤버 추가" leads every tab's screen. */}
      {people.snapshot && memberAddsEnabled && memberAddOpen && !appManaged ? (
        <WorkspaceAddMembersDialog session={session} workspace={workspace} request={!canManage}
          members={allMembers.filter((member) => !member.app)} invitations={invitations}
          busy={people.busyActions.has("addMember")} onAdd={addMembers} initialEmails={addInitial}
          onClose={() => { setMemberAddOpen(false); setAddInitial([]); setGuestReload((value) => value + 1); }} />
      ) : null}
    </section>
  );
}
