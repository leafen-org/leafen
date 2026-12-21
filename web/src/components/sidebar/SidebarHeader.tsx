import {
  AddAccountIcon as AddAccount,
  ChevronDown as CaretDown,
  EnvelopeLetterIcon,
  Settings as Gear,
  SharePeopleIcon as Invite,
} from "@/icons/leafen";
import { useLayoutEffect, useRef, useState, type CSSProperties, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import type { PendingSignOutPrompt } from "@/lib/productSignOut";
import type { Session, Workspace } from "@/types";
import { AddServerAccountDialog } from "./AddServerAccountDialog";
import { beginAddingAccount } from "@/lib/serverAccounts";
import { signOutHere } from "@/lib/remoteSignOut";
import { SidebarPendingSignOut } from "./SidebarPendingSignOut";
import { SidebarProfileGroups } from "./SidebarProfileGroups";
import { useWorkspaceUnread } from "./useWorkspaceUnread";
import { useUsableApps } from "@/components/apps/useUsableApps";
import { styles } from "./sidebarStyles";
import type { SwitcherProfile } from "./useServerProfiles";
import { NativeActionMenu, NativeActionMenuItem, NativeMenuSeparator } from "@/lib/nativeActionMenu";
import { useOpenedFromKeyboard } from "@/lib/nativeMenu";
import { Backdrop, useOverlayLayer } from "@/lib/overlayLayer";
import { usePopoverAppear } from "@/lib/popoverAppear";
import { useSidebarLayout } from "@/components/shell/AppShell";
import { PhoneSheet } from "@/components/shell/PhoneSheet";
import { useGitHubLineShown, WorkspaceMenuGitHubLine } from "./WorkspaceMenuGitHubLine";
import { WorkspaceIconGlyph, workspaceIconKind } from "@/components/page/PageIcon";
import { useEnteredFromSwitcher } from "./switcherEntry";
import { useWorkspaceMenuConnect } from "./WorkspaceMenuConnectRows";
import { WorkspaceMenuStartRow } from "./WorkspaceMenuStartRow";
import { SidebarOfflineMark } from "./SidebarOfflineMark";
import { ownWords } from "@/lib/textDirection";
import { nameInitial } from "@/lib/nameInitial";
import { useEdgeFadeAsSized } from "@/lib/edgeFade";
import { accountNamed } from "@/lib/productSignOut";

/** The menu's account groups, one list that rolls where they are many: the rows above and under it stay. */
function AccountsList({ children }: { children: ReactNode }) {
  const list = useRef<HTMLDivElement>(null);
  useEdgeFadeAsSized(list);
  return <div ref={list} className={styles.workspaceMenuAccounts} data-edge-fade="" data-workspace-menu-accounts>{children}</div>;
}

/**
 * The workspace switcher and its menu, at the foot of the sidebar; the menu opens above it and
 * groups the workspaces by account, here by server profile.
 * Its head counts the workspace's members; under it is the GitHub line,
 * and "설정" opens the settings
 * window that holds the account, the workspace and the server.
 */
export function SidebarHeader({
  session,
  workspace,
  workspaces,
  workspacesShown,
  workspacesRead = true,
  profiles,
  guest,
  canInviteMembers,
  onCreateWorkspace,
  onOpenSettings,
  onInviteMembers,
  onOpenPeople,
  onSelectWorkspace,
  onSignOut,
  pendingSignOut,
}: {
  session: Session;
  workspace: Workspace | null;
  workspaces: Workspace[];
  workspacesShown: boolean;
  /** Read from the server: an empty list kept here alone, or none read with the server away, is no "none". */
  workspacesRead?: boolean;
  profiles: {
    active: SwitcherProfile;
    /** How many of `others` come before the active one. */
    activeAt: number;
    others: SwitcherProfile[];
    /** The packaged app, which keeps sign-ins on other servers. */
    packaged: boolean;
    open: (profileId: string, workspaceId?: string, at?: string, create?: boolean) => void;
    signOut: (profileId: string) => void;
    signOutOthers: () => Promise<void>;
    /** A page a server serves: the other accounts' servers in turn, then here. */
    signOutEverywhere: () => void;
  };
  /** A guest has no members to count in the menu's head. */
  guest: boolean;
  /** Those who add members to the workspace invite them from the menu. */
  canInviteMembers: boolean;
  onCreateWorkspace: () => void;
  onOpenSettings: () => void;
  onInviteMembers: () => void;
  /** Opens Settings › People. */
  onOpenPeople: () => void;
  onSelectWorkspace: (workspace: Workspace) => void;
  onSignOut: (after?: () => void) => void;
  pendingSignOut: PendingSignOutPrompt | null;
}) {
  const { t } = useTranslation("sidebar");
  // Its first row starts highlighted only when opened from the keyboard.
  const fromKeyboard = useOpenedFromKeyboard();
  const [workspaceMenuOpen, setWorkspaceMenuOpen] = useState(false);
  const [addAccountOpen, setAddAccountOpen] = useState(false);
  const workspaceButtonRef = useRef<HTMLButtonElement>(null);
  const workspaceMenuRef = useRef<HTMLDivElement>(null);

  const restoreMenuFocus = useRef(true);
  // Another account on this server, or, from this device's own server, which has no sign-in, on another.
  function addAccount() {
    if (profiles.active.local) setAddAccountOpen(true);
    else beginAddingAccount();
  }
  function closeWorkspaceMenu(restoreFocus: boolean) {
    restoreMenuFocus.current = restoreFocus;
    setWorkspaceMenuOpen(false);
  }
  // A touch screen's switcher is the "계정과 워크스페이스" sheet, which
  // keeps its own layer: a phone's a whole screen, a wider one's (an iPad's)
  // a half sheet in its middle.
  const { phone, touch } = useSidebarLayout(true);
  const sheet = phone || touch;
  usePopoverAppear(workspaceMenuOpen && !sheet, workspaceMenuRef);
  const { zIndex } = useOverlayLayer(workspaceMenuOpen && !sheet, { kind: "menu", floats: false, ref: workspaceMenuRef,
    onEscape: () => closeWorkspaceMenu(true), onOutsidePress: () => closeWorkspaceMenu(true),
    shouldRestoreFocus: () => restoreMenuFocus.current });
  // The menu is wider than the sidebar, so it lays out where
  // the switcher puts it and then stays there fixed, over the page beside
  // the sidebar that would clip it.
  const [menuPlace, setMenuPlace] = useState<CSSProperties | null>(null);
  useLayoutEffect(() => {
    if (!workspaceMenuOpen) { setMenuPlace(null); return; }
    const place = () => {
      const menu = workspaceMenuRef.current;
      if (!menu) return;
      menu.style.position = ""; menu.style.top = ""; menu.style.left = ""; menu.style.right = ""; menu.style.bottom = "";
      const rect = menu.getBoundingClientRect();
      // Opened upward from the switcher at the sidebar's foot, it keeps its foot as it grows.
      const above = (workspaceButtonRef.current?.getBoundingClientRect().top ?? 0) >= rect.bottom - 1;
      setMenuPlace(above
        ? { position: "fixed", top: "auto", bottom: window.innerHeight - rect.bottom, left: rect.left, right: "auto" }
        : { position: "fixed", top: rect.top, bottom: "auto", left: rect.left, right: "auto" });
    };
    place();
    window.addEventListener("resize", place);
    return () => window.removeEventListener("resize", place);
  }, [workspaceMenuOpen]);

  // A first sign-in's list is still on its way: saying "none" then is false.
  // So is one the server didn't answer: it says the list wasn't
  // read, as Home does (2026-12-09: online only with the server away, it said
  // "워크스페이스 없음").
  const workspaceName = workspace?.name ?? (workspacesShown ? t(workspacesRead ? "noWorkspace" : "workspaceUnread") : "");
  // While that list is on its way the workspace isn't known: its mark keeps
  // its place empty, as its name does, rather than drawing "?" for a name
  // that is coming.
  const workspaceKnown = workspace !== null || workspacesShown;
  // The workspace's icon at the switcher and its menu's head: an emoji, a built-in icon or a picture, or without
  // one its name's letter on a tint.
  const iconKind = workspaceIconKind(workspace?.icon);
  const workspaceMark = (size: number) => iconKind !== "letter" ? <WorkspaceIconGlyph icon={workspace?.icon} size={size} fallback="" />
    : workspaceKnown ? nameInitial(workspaceName, { asWritten: true }) : null;
  const otherUnread = useWorkspaceUnread(session, workspaces.map(({ id }) => id), workspace?.id ?? null);
  // The menu lists the apps with a page to open; one that only opens files
  // has nothing to show from here.
  const apps = useUsableApps(session, workspaceMenuOpen).filter((app) => app.fullPage);
  const githubLine = useGitHubLineShown();
  // A restricted member is not told how many members there are, and opens the people they work with instead of
  // inviting.
  const restricted = workspace?.restricted === true;
  const memberCount = workspace && !guest && !restricted ? workspace.memberCount : undefined;
  // "멤버 초대" shows a letter while its member is alone in the workspace —
  // the invitation brings the first one in — and its people once there are
  // others, as "사람" does.
  const InviteGlyph = memberCount === 1 ? EnvelopeLetterIcon : Invite;
  const enteredFromSwitcher = useEnteredFromSwitcher(workspace?.id);
  // "새 기기 로그인" and "AI 에이전트 연결" one press from the menu (WorkspaceMenuConnectRows);
  // a guest's agent works on the pages shared with them, as they do.
  const connect = useWorkspaceMenuConnect({ session, workspace });
  // Signing out asks first where something is unsent or the account has no
  // way back without this window — asked in the sign-out itself, as every
  // other way an account here ends is (useProductSignOut.ts).
  const signOutOfThisAccount = () => onSignOut();
  // With other accounts signed in, a phone names the account under the
  // workspace.
  const accountLine = profiles.others.some((profile) => !profile.local && profile.email) ? profiles.active.email : "";

  // With more than one account signed in, the foot logs out of
  // them all: the app comes back to this device (its own profile has no
  // sign-in to end), a page a server serves visits each other server and
  // then signs out here.
  const signOutRows = (
    <>
      {profiles.others.some((profile) => !profile.local && profile.email) ? (
        <>
          <NativeMenuSeparator className={styles.workspaceMenuDivider} />
          <NativeActionMenuItem
            type="button"
            className={styles.workspaceMenuItem}
            data-workspace-menu-item
            data-workspace-menu-sign-out
            role="menuitem"
            onClick={() => {
              closeWorkspaceMenu(false);
              if (!profiles.packaged) {
                profiles.signOutEverywhere();
                return;
              }
              void profiles.signOutOthers().then(() => {
                if (!profiles.active.local) signOutHere();
              });
            }}
          >
            <span>{t("logOutAll")}</span>
          </NativeActionMenuItem>
        </>
      ) : profiles.active.local ? null : (
        <>
          <NativeMenuSeparator className={styles.workspaceMenuDivider} />
          <NativeActionMenuItem
            type="button"
            className={styles.workspaceMenuItem}
            data-workspace-menu-item
            data-workspace-menu-sign-out
            role="menuitem"
            onClick={() => {
              closeWorkspaceMenu(false);
              signOutOfThisAccount();
            }}
          >
            <span>{t("logOut")}</span>
          </NativeActionMenuItem>
        </>
      )}
    </>
  );

  return (
    <div className={styles.workspaceSwitcher} data-sidebar-workspace-switcher>
      <button
        ref={workspaceButtonRef}
        type="button"
        className={styles.workspaceBtn}
        data-sidebar-workspace-button
        data-account-line={accountLine ? "true" : undefined}
        onClick={() => { restoreMenuFocus.current = true; setWorkspaceMenuOpen((current) => !current); }}
        aria-label={t("openWorkspaceMenu")}
        aria-haspopup="menu"
        aria-expanded={workspaceMenuOpen}
      >
        <span className={styles.wsIcon} aria-hidden="true" data-unread={otherUnread.size > 0 ? "true" : undefined}
          data-workspace-icon={iconKind}>
          {workspaceMark(21)}
          {otherUnread.size > 0 ? <span className={styles.workspaceUnreadDot} /> : null}
        </span>
        <span className={styles.wsNameStack}>
          <span className={styles.wsName} {...ownWords()}>{workspaceName}</span>
          {accountLine ? <span className={styles.wsAccount} data-sidebar-account-line>{accountLine}</span> : null}
        </span>
        <SidebarOfflineMark />
        {/* A guest's switcher says so after the name once chosen from its menu, until the page loads again (switcherEntry.ts). */}
        {guest && !phone && enteredFromSwitcher ? <span className={`${styles.profileGuestBadge} ${styles.wsGuestBadge}`} data-sidebar-guest-badge>
          {t("profiles.guest")}</span> : null}
        <CaretDown
          className={styles.wsChevron}
          data-sidebar-workspace-chevron
          size="small"
          aria-hidden="true"
        />
      </button>
      {workspaceMenuOpen && sheet ? (
        // The phone sheet:
        // each account's workspaces, then "다른 계정 추가" and the log-out; its
        // settings and people are the sidebar's own rows on a phone. Its title
        // runs past its third rather than being cut, so the whole title
        // shows at 390px. A
        // wider touch screen's sidebar is a desktop's, which has no settings
        // row, so its sheet starts its foot with the menu's "설정" and invite.
        <PhoneSheet size={phone ? "screen" : "half"} title={t("accountsAndWorkspaces")} titleFit="spills" onClose={() => closeWorkspaceMenu(false)}
          action={{ label: t("common:actions.done"), onPress: () => closeWorkspaceMenu(false) }} data={{ "data-workspace-phone-sheet": "" }}>
          <NativeActionMenu aria-label={t("workspaceMenu")} className={styles.workspacePhoneMenu}>
            {githubLine ? <WorkspaceMenuGitHubLine session={session} phone onOpen={() => closeWorkspaceMenu(false)} /> : null}
            <SidebarProfileGroups
              userId={session.user.id}
              active={profiles.active}
              activeAt={profiles.activeAt}
              others={profiles.others}
              workspace={workspace}
              workspaces={workspaces}
              apps={apps}
              unread={otherUnread}
              onCloseMenu={() => closeWorkspaceMenu(false)}
              onCreateWorkspace={onCreateWorkspace}
              onOpenProfile={profiles.open}
              onSelectWorkspace={onSelectWorkspace}
              onSignOut={signOutOfThisAccount}
              onSignOutProfile={profiles.signOut}
            />
            <NativeMenuSeparator className={styles.workspaceMenuDivider} />
            {phone ? null : <>
              <NativeActionMenuItem type="button" className={styles.workspaceMenuItem} data-workspace-menu-item data-workspace-menu-settings
                role="menuitem" data-workspace-phone-foot onClick={() => { closeWorkspaceMenu(false); onOpenSettings(); }}>
                <Gear size="regular" aria-hidden="true" />
                <span>{t("settings")}</span>
              </NativeActionMenuItem>
              {workspace && canInviteMembers && !workspace.appInstallId ? (
                <NativeActionMenuItem type="button" className={styles.workspaceMenuItem} data-workspace-menu-item data-workspace-menu-invite
                  role="menuitem" onClick={() => { closeWorkspaceMenu(false); if (restricted) onOpenPeople(); else onInviteMembers(); }}>
                  <InviteGlyph size="regular" aria-hidden="true" />
                  <span>{t(restricted ? "people" : "inviteMembers")}</span>
                </NativeActionMenuItem>
              ) : null}
            </>}
            <NativeActionMenuItem type="button" className={styles.workspaceMenuItem} data-workspace-menu-item role="menuitem"
              data-workspace-phone-foot={phone ? "" : undefined} onClick={() => { closeWorkspaceMenu(false); addAccount(); }}>
              <AddAccount size="regular" aria-hidden="true" />
              <span>{t("phoneAddAccount")}</span>
            </NativeActionMenuItem>
            {connect.rows(() => closeWorkspaceMenu(false))}
            <WorkspaceMenuStartRow onClose={() => closeWorkspaceMenu(false)} />
            {signOutRows}
          </NativeActionMenu>
        </PhoneSheet>
      ) : null}
      {workspaceMenuOpen && !sheet && (
        <>
          <Backdrop under="menu"
            className={styles.workspaceMenuBackdrop}
            style={{ zIndex: zIndex === undefined ? undefined : zIndex - 1 }}
            onClick={() => closeWorkspaceMenu(true)}
          />
          <div
            ref={workspaceMenuRef}
            className={styles.workspaceMenu}
            style={{ zIndex, ...menuPlace }}
            aria-label={t("workspaceMenu")}
          >
            <div className={styles.workspaceMenuAccount}>
              <span className={styles.workspaceMenuIcon} aria-hidden="true" data-workspace-icon={iconKind}>
                {workspaceMark(36)}
              </span>
              <span>
                <strong {...ownWords()}>{workspaceName}</strong>
                {/* A guest's head says "게스트" under the name. */}
                <span data-workspace-member-count={memberCount}>
                  {memberCount ? t("memberCount", { count: memberCount }) : t(guest ? "profiles.guest" : "workspaces")}
                </span>
              </span>
            </div>
            <NativeActionMenu aria-label={t("workspaceMenu")} className={styles.workspaceMenuRows} sectionsIn={AccountsList} autoFocus={fromKeyboard ? "first" : true}>
            <NativeMenuSeparator className={styles.workspaceMenuDivider} />
            {/* The GitHub line under the head. */}
            {githubLine ? <WorkspaceMenuGitHubLine session={session} onOpen={() => closeWorkspaceMenu(false)} /> : null}
            <NativeActionMenuItem
              type="button"
              className={styles.workspaceMenuItem}
              data-workspace-menu-item
              data-workspace-menu-settings
              role="menuitem"
              onClick={() => {
                closeWorkspaceMenu(false);
                onOpenSettings();
              }}
            >
              <Gear size="regular" aria-hidden="true" />
              <span>{t("settings")}</span>
            </NativeActionMenuItem>
            {/* An app's workspace takes its people from who may use the app. */}
            {workspace && canInviteMembers && !workspace.appInstallId && (
              <NativeActionMenuItem
                type="button"
                className={styles.workspaceMenuItem}
                data-workspace-menu-item
                data-workspace-menu-invite
                role="menuitem"
                onClick={() => {
                  closeWorkspaceMenu(false);
                  if (restricted) onOpenPeople();
                  else onInviteMembers();
                }}
              >
                <InviteGlyph size="regular" aria-hidden="true" />
                <span>{t(restricted ? "people" : "inviteMembers")}</span>
              </NativeActionMenuItem>
            )}
            <NativeActionMenuItem
              type="button"
              className={styles.workspaceMenuItem}
              data-workspace-menu-item
              role="menuitem"
              onClick={() => {
                // Its window opens over the menu, which is there again if it is left.
                if (profiles.active.local) closeWorkspaceMenu(false);
                addAccount();
              }}
            >
              <AddAccount size="regular" aria-hidden="true" />
              <span>{t("profiles.addAccount")}</span>
            </NativeActionMenuItem>
            {connect.rows(() => closeWorkspaceMenu(true))}
            <WorkspaceMenuStartRow onClose={() => closeWorkspaceMenu(false)} />
            <NativeMenuSeparator className={styles.workspaceMenuDivider} />
            <SidebarProfileGroups
                userId={session.user.id}
                active={profiles.active}
                activeAt={profiles.activeAt}
                others={profiles.others}
                workspace={workspace}
                workspaces={workspaces}
                apps={apps}
                unread={otherUnread}
                onCloseMenu={() => closeWorkspaceMenu(false)}
                onCreateWorkspace={onCreateWorkspace}
                onOpenProfile={profiles.open}
                onSelectWorkspace={onSelectWorkspace}
                onSignOut={signOutOfThisAccount}
                onSignOutProfile={profiles.signOut}
              />
            {signOutRows}
            </NativeActionMenu>
          </div>
        </>
      )}
      {pendingSignOut && (
        <SidebarPendingSignOut pending={pendingSignOut} account={accountNamed(session.user)} returnFocusRef={workspaceButtonRef} />
      )}
      {connect.windows}
      {addAccountOpen && (
        <AddServerAccountDialog returnFocusRef={workspaceButtonRef} onClose={() => setAddAccountOpen(false)} />
      )}
    </div>
  );
}
