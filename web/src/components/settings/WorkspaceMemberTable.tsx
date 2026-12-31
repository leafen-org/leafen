import { personDistinction } from "@/lib/peopleDirectory";
import { type Dispatch, type SetStateAction, useRef, useState } from "react";
import { useNearScrollEnd } from "@/lib/useNearScrollEnd";
import { useWindowedRows, windowGapStyle } from "@/lib/useWindowedRows";
import { useTranslation } from "react-i18next";
import { confirmAction } from "@/components/ConfirmActionDialog";
import { PersonAvatar } from "@/components/people/PersonAvatar";
import { SidebarActionMenu, type SidebarMenuRow } from "@/components/sidebar/SidebarActionMenu";
import { GroupPeopleIcon, LinkIcon, X } from "@/icons/leafen";
import { IconTipButton } from "@/components/IconTipButton";
import { LinePieces } from "@/components/LinePieces";
import { TeamspaceDialog } from "@/components/TeamspaceDialog";
import { inviteMailTime } from "@/lib/inviteMail";
import { serverUrl } from "@/lib/serverOrigin";
import type { Session, Workspace } from "@/types";
import type { WorkspaceMemberDirectoryItem, WorkspaceMemberInvitation } from "@/workspaceMembershipWire.generated";
import { workspaceMemberLabel, type WorkspaceMemberSort, type WorkspaceMemberSortKey } from "./workspaceMemberTableModel";
import { WorkspaceMemberSortHead } from "./WorkspaceMemberSortHead";
import { WorkspaceMemberRoleMenu, workspaceMemberRoleName, type WorkspaceMemberRole } from "./WorkspaceMemberRoleMenu";
import { memberCountWords, WorkspaceMemberTableRoom } from "./WorkspaceMemberTableRoom";
import { WorkspaceAppRoleButton } from "./WorkspaceAppRoleButton";
import { WorkspaceMemberPhoneList } from "./WorkspaceMemberPhoneList";
import { WorkspaceMemberRemoveSheet } from "./WorkspaceMemberRemoveSheet";
import type { WindowsReadFailure } from "./useReadWindows";
import { WindowsReadNotice } from "./WindowsReadNotice";
import tableStyles from "./WorkspaceMemberTable.module.css";
import { styles } from "./workspaceSettingsOverviewStyles";
import { useCopyNotice } from "@/lib/copyNotice";
import { KeptIconGlyph } from "@/components/teamspace/KeptIconGlyph";
import { useSidebarLayout } from "@/components/shell/AppShell";
import { SettingsChevron } from "./SettingsChevron";
import { nameInitial } from "@/lib/nameInitial";
import { memberRemovalWords } from "./memberRemovalWords";
import { useWorkspaceMemberMemberships } from "./useWorkspaceMemberMemberships";
import { ownWords } from "@/lib/textDirection";

/** Rows drawn whole up to this many; past it, those near what the window shows. */
const WINDOW_THRESHOLD = 60;
/** A row's height before it is drawn (.row min-height). */
const ROW_HEIGHT = 42;
const NO_PINNED: readonly number[] = [];

type OpenMemberships = { userId: string; kind: "teamspaces" | "groups" };

/** A person's list of more teamspaces than this gets a filter over it. */
const FILTER_FROM = 6;

/**
 * 설정 → 사람's members:
 * 사용자 (sortable), 팀스페이스 and 그룹 — how many, opening their names —
 * and 역할 (sortable), the owner changing each member's from its menu. A
 * teamspace in a person's list opens that teamspace's members.
 */
export function WorkspaceMemberTable({
  members, invitations, emptyText, session, workspace, canManage, restrictable, busyActions,
  sort, onSort, ownerCount, pending = false, ended = true, readMore, failure, onRetry,
  onOwner, onRestrict, onRemove, onOpenApp, onOpenAdminRoles, onCancelInvitation,
}: {
  /** The members to list, in the table's order (useWorkspaceMemberWindows). */
  members: readonly WorkspaceMemberDirectoryItem[];
  /** Listed after the members, once those are read to their end: the windows of them read so far. */
  invitations: readonly WorkspaceMemberInvitation[];
  sort: WorkspaceMemberSort;
  onSort: Dispatch<SetStateAction<WorkspaceMemberSort>>;
  /** How many owners the workspace has, people not apps: the last one stays. */
  ownerCount: number;
  /** The rows shown are still another order's or other words' until the server answers. */
  pending?: boolean;
  /** The list has been read to its end. */
  ended?: boolean;
  /** Reads the next window, of the members or then of the invitations, as the list's end comes into view, while there is one. */
  readMore?: () => void;
  /** A read of the list that failed, said over the rows or after the last one, with a way to read it again (useReadWindows). */
  failure: WindowsReadFailure | null;
  onRetry(): void;
  /** What the row under the head says when no one is listed (a search that finds no one). */
  emptyText?: string;
  session: Session;
  workspace: Workspace;
  canManage: boolean;
  /** The organization module offers the restricted member role. */
  restrictable: boolean;
  busyActions: ReadonlySet<string>;
  /** Makes a member an owner of the workspace, or an owner a member. */
  onOwner(userId: string, owner: boolean): void;
  onRestrict(userId: string, restricted: boolean): void;
  onRemove(userId: string): void;
  /** Opens an app's row in 연결, for one who may change it there. */
  onOpenApp?(userId: string): void;
  /** Opens 조직's admin roles, for who gives them. */
  onOpenAdminRoles?: () => void;
  onCancelInvitation(invitationId: string): void;
}) {
  const { t, i18n } = useTranslation("workspaceSettingsDialog");
  const { phone } = useSidebarLayout(true);
  // The row's button keeps its words while a toast says the link was copied.
  const notice = useCopyNotice();
  function copyInvitationLink(token: string) {
    return notice(serverUrl(`/#invitation=${encodeURIComponent(token)}`), t("inviteLinkCopied"));
  }
  const [open, setOpen] = useState<OpenMemberships | null>(null);
  const [filter, setFilter] = useState("");
  const [teamspace, setTeamspace] = useState<string | null>(null);
  const trigger = useRef<HTMLButtonElement>(null);
  const openMember = open ? members.find((member) => member.userId === open.userId) : undefined;
  // The open list in whole, where the directory gave only its first few.
  const whole = useWorkspaceMemberMemberships(session, workspace.id, openMember, open?.kind);
  // An app's account is named as the app it is, and managed with the
  // workspace's apps, not as a person.
  const label = (member: WorkspaceMemberDirectoryItem) => member.app
    ? t("appAccountName", { name: workspaceMemberLabel(member) }) : workspaceMemberLabel(member);
  const sorted = members;
  // Only the rows near what the window shows are drawn, and the next window
  // is read as the list's end comes into view: a workspace of 10,000 read
  // and drew every row before the tab showed.
  const listRef = useRef<HTMLDivElement>(null);
  const openIndex = open ? sorted.findIndex((member) => member.userId === open.userId) : -1;
  const windowed = useWindowedRows({
    listRef, count: sorted.length, threshold: WINDOW_THRESHOLD, estimateSize: () => ROW_HEIGHT,
    getItemKey: (index) => sorted[index]?.id ?? index, pinned: openIndex >= 0 ? [openIndex] : [],
  });
  const listEnd = useRef<HTMLDivElement>(null);
  useNearScrollEnd(listEnd, readMore, 400, sorted.length + invitations.length);
  const shownInvitations = ended ? invitations : [];
  const invitationsRef = useRef<HTMLDivElement>(null);
  const windowedInvitations = useWindowedRows({
    listRef: invitationsRef, count: shownInvitations.length, threshold: WINDOW_THRESHOLD, estimateSize: () => ROW_HEIGHT,
    getItemKey: (index) => shownInvitations[index]?.id ?? index, pinned: NO_PINNED,
  });

  const head = (key: WorkspaceMemberSortKey, text: string) => (
    <WorkspaceMemberSortHead sortKey={key} text={text} sort={sort} onSort={onSort} />
  );

  const memberships = (member: WorkspaceMemberDirectoryItem, kind: OpenMemberships["kind"]) => {
    const count = kind === "teamspaces" ? member.teamspaceCount ?? 0 : member.groupCount ?? 0;
    if (count === 0) return <span className={tableStyles.none}>{memberCountWords(t, kind, count)}</span>;
    const expanded = open?.userId === member.userId && open.kind === kind;
    return (
      <button type="button" className={tableStyles.countButton} aria-haspopup="menu" aria-expanded={expanded}
        onClick={(event) => { trigger.current = event.currentTarget; setFilter(""); setOpen(expanded ? null : { userId: member.userId, kind }); }}>
        {memberCountWords(t, kind, count)}
        {/* A count that opens its list, its ⌄ as wide as its glyph. */}
        <SettingsChevron phone={false} />
      </button>
    );
  };

  const busy = (userId: string) => ["owner", "remove", "role"].some((action) => busyActions.has(`${action}:${userId}`));
  // A workspace has as many owners as its owners make: choosing
  // "워크스페이스 소유자" on a member's line makes them one at once, with no question, and the one who chose it stays
  // an owner; another owner's line lowers them the same way. The workspace keeps one owner at least: the last
  // one's own line says so instead of stepping down or leaving.
  const owners = ownerCount;
  async function ownerStays() {
    await confirmAction({ message: t("memberOwnerStays"), detail: t("memberOwnerStaysDetail"),
      confirmLabel: t("memberOwnerStaysOk"), cancelLabel: null });
  }
  // One change makes any role any other: an owner made a restricted member is an owner no longer by the
  // same one (an owner's own second change was refused, as the first had taken their right to make it),
  // and one made an owner is restricted no longer.
  function changeRole(member: WorkspaceMemberDirectoryItem, next: WorkspaceMemberRole) {
    if (next === "owner") onOwner(member.userId, true);
    else if (next === "member" && member.role === "owner") onOwner(member.userId, false);
    else onRestrict(member.userId, next === "restricted");
  }
  // An owner lowering their own role is asked first, as they lose the workspace's settings with it and
  // only another owner can give them back; someone else's role changes at once.
  async function lowerOwnRole(member: WorkspaceMemberDirectoryItem, next: WorkspaceMemberRole) {
    if (next !== "owner" && !(await confirmAction({ message: t("memberLowerOwnRoleConfirm"),
      confirmLabel: t("memberLowerOwnRoleAction"), danger: true }))) return;
    changeRole(member, next);
  }
  // Removing someone asks first; a phone's asks in a whole sheet (WorkspaceMemberRemoveSheet).
  // An owner leaving from their own row is asked in the words a member leaving from 일반 › 위험 구역 is (WorkspaceMemberGeneral).
  const [removing, setRemoving] = useState<{ userId: string; name: string; detail: string } | null>(null);
  async function confirmRemove(userId: string, name: string) {
    const own = userId === session.user.id;
    const detail = own ? t("memberLeaveDetail") : await memberRemovalWords(session, workspace.id, userId, t);
    if (phone) { setRemoving({ userId, name, detail }); return; }
    if (await confirmAction({ message: own ? t("memberLeaveConfirm", { workspace: workspace.name }) : t("memberRemoveConfirm", { name }), detail,
      confirmLabel: t(own ? "memberLeaveAction" : "memberRemoveFromWorkspace"), danger: true })) onRemove(userId);
  }

  const roleOf = (member: WorkspaceMemberDirectoryItem): WorkspaceMemberRole => member.role === "owner" ? "owner" : member.restricted ? "restricted" : "member";
  // A person's role: its menu where it can be changed, else its name — a member's own too, which
  // reads "멤버" there and leaves from 일반 › 위험 구역 (WorkspaceMemberGeneral).
  function roleControl(member: WorkspaceMemberDirectoryItem) {
    const name = label(member), role = roleOf(member);
    const isOwner = member.role === "owner", isCurrent = member.userId === session.user.id;
    const menu = { value: role, label: t("memberRoleMenu", { name }), restrictable };
    if (canManage && !isCurrent && !member.app) {
      return <WorkspaceMemberRoleMenu {...menu} disabled={busy(member.userId)} onOpenAdminRoles={onOpenAdminRoles} onRemove={() => void confirmRemove(member.userId, name)}
        onChange={(next) => changeRole(member, next)} />;
    }
    if (canManage && isOwner && isCurrent) {
      return <WorkspaceMemberRoleMenu {...menu} own disabled={busy(member.userId)}
        onRemove={() => void (owners < 2 ? ownerStays() : confirmRemove(member.userId, name))}
        onChange={(next) => { if (owners < 2) void ownerStays(); else void lowerOwnRole(member, next); }} />;
    }
    if (member.app && onOpenApp) return <WorkspaceAppRoleButton name={workspaceMemberLabel(member)} onOpen={() => onOpenApp(member.userId)} />;
    return <span className={tableStyles.role}>{workspaceMemberRoleName(t, role)}</span>;
  }

  if (phone) {
    return <>
      <WindowsReadNotice failure={failure} onRetry={onRetry} />
      <WorkspaceMemberPhoneList members={sorted} invitations={shownInvitations} label={label} roleOf={roleOf} roleControl={roleControl}
        currentUserId={session.user.id} busyActions={busyActions}
        onCopyInvitation={(token) => void copyInvitationLink(token)} onCancelInvitation={onCancelInvitation} />
      <WindowsReadNotice failure={failure} onRetry={onRetry} after />
      <div ref={listEnd} aria-hidden="true" />
      {removing ? <WorkspaceMemberRemoveSheet userId={removing.userId} name={removing.name} own={removing.userId === session.user.id} workspaceName={workspace.name} detail={removing.detail}
        avatar={members.find((member) => member.userId === removing.userId)?.avatar}
        onConfirm={() => onRemove(removing.userId)} onClose={() => setRemoving(null)} /> : null}
    </>;
  }

  const menuRows: SidebarMenuRow[] = [];
  const filtering = open?.kind === "teamspaces" && (openMember?.teamspaceCount ?? 0) >= FILTER_FROM;
  if (open && openMember) {
    const wanted = filter.trim().toLocaleLowerCase(i18n.language);
    const teamspaces = whole?.teamspaces ?? openMember.teamspaces ?? [], groups = whole?.groups ?? openMember.groups ?? [];
    // Each row: its mark, its name and "— N명의 멤버" ("멤버 N명" for a group).
    const listed = open.kind === "teamspaces"
      ? teamspaces
        .filter((entry) => !filtering || entry.name.toLocaleLowerCase(i18n.language).includes(wanted))
        .map((entry) => ({
          key: entry.id, label: entry.name,
          icon: <span className={tableStyles.teamspaceIcon} aria-hidden="true"><KeptIconGlyph icon={entry.icon} fallback={nameInitial(entry.name)} /></span>,
          note: entry.memberCount === undefined ? undefined : t("memberTeamspaceMembers", { count: entry.memberCount }),
          run: () => { setOpen(null); setTeamspace(entry.id); },
        }))
      : groups.map((group) => ({
        key: group.id, label: group.name,
        icon: <span className={tableStyles.teamspaceIcon} aria-hidden="true"><KeptIconGlyph icon={group.icon} fallback={<GroupPeopleIcon size="tiny" />} /></span>,
        note: group.memberCount === undefined ? undefined : t("memberGroupMembers", { count: group.memberCount }),
        run: () => setOpen(null),
      }));
    menuRows.push(...listed);
    // Until the whole list comes, or past the most it holds, how many more there are.
    const total = open.kind === "teamspaces" ? (whole ?? openMember).teamspaceCount ?? 0 : (whole ?? openMember).groupCount ?? 0;
    const shown = open.kind === "teamspaces" ? teamspaces.length : groups.length;
    if (total > shown) {
      menuRows.push({ key: "more", label: t("memberMembershipsMore", { count: total - shown }), disabled: true });
    }
  }

  return (
    <>
    <WindowsReadNotice failure={failure} onRetry={onRetry} />
    <div className={tableStyles.scroller} aria-busy={pending || undefined}>
      <div role="table" className={`${tableStyles.table} ${tableStyles.members}`} aria-label={t("peopleTabMembers")}>
        <WorkspaceMemberTableRoom t={t} members={sorted} invitations={invitations} roleOf={roleOf} />
        <div role="row" className={`${tableStyles.row} ${tableStyles.headRow}`}>
          {head("user", t("memberColumnUser"))}
          <div role="columnheader" className={tableStyles.headCell}><span className={tableStyles.headLabel}>{t("memberColumnTeamspaces")}</span></div>
          <div role="columnheader" className={tableStyles.headCell}><span className={tableStyles.headLabel}>{t("memberColumnGroups")}</span></div>
          {head("role", t("memberColumnRole"))}
        </div>
        {!sorted.length && !shownInvitations.length && emptyText && !pending && !failure ? <div role="row" className={tableStyles.emptyRow}><span role="cell">{emptyText}</span></div> : null}
        <div ref={listRef} role="rowgroup" className={tableStyles.rows} data-pending={pending ? "true" : undefined}>
        {windowed.entries.map((entry) => {
          if (entry.kind === "gap") return <div key={entry.key} aria-hidden="true" style={windowGapStyle(entry.size)} />;
          const member = sorted[entry.index];
          const name = label(member);
          const isCurrent = member.userId === session.user.id;
          return (
            <div key={member.id} ref={windowed.measure} data-index={entry.index} role="row" className={tableStyles.row} data-workspace-member={member.userId}
              data-muted={member.suspended ? "true" : undefined}>
              <div role="cell" className={tableStyles.userCell}>
                <PersonAvatar className={tableStyles.avatar} userId={member.userId} name={name} size={28} suspended={member.suspended} />
                <span className={styles.memberText}>
                  <strong {...ownWords()}>{name}</strong>
                  <span className={tableStyles.userSub}><LinePieces pieces={[member.suspended ? t("managedUsersSuspended") : "", member.app ? t("appAccountMember") : member.email || personDistinction(member.userId), isCurrent ? t("me") : ""]} /></span>
                </span>
              </div>
              <div role="cell" className={`${tableStyles.cell} ${tableStyles.countCell}`}>{member.app ? null : memberships(member, "teamspaces")}</div>
              <div role="cell" className={`${tableStyles.cell} ${tableStyles.countCell}`}>{member.app ? null : memberships(member, "groups")}</div>
              <div role="cell" className={`${tableStyles.cell} ${tableStyles.roleCell}`}>{roleControl(member)}</div>
            </div>
          );
        })}
        {windowed.after > 0 ? <div aria-hidden="true" style={windowGapStyle(windowed.after)} /> : null}
        </div>
        {shownInvitations.length ? <div ref={invitationsRef} role="rowgroup" className={tableStyles.rows}>
        {windowedInvitations.entries.map((entry) => {
          if (entry.kind === "gap") return <div key={entry.key} aria-hidden="true" style={windowGapStyle(entry.size)} />;
          const invitation = shownInvitations[entry.index];
          return (
          // Where the server sends no mail, or not yet, the owner copies the
          // invitation's sign-up link to hand on.
          <div key={invitation.id} ref={windowedInvitations.measure} data-index={entry.index} role="row" className={tableStyles.row} data-invitation="true">
            {/* It has no teamspaces or groups yet: what it waits on is said across their columns. */}
            <div role="cell" aria-colspan={3} className={`${tableStyles.userCell} ${tableStyles.invitationCell}`}>
              <PersonAvatar className={tableStyles.avatar} name={invitation.email} size={28} />
              <span className={styles.memberText}>
                <strong {...ownWords("ltr")}>{invitation.email}</strong>
                {invitation.mailFailed ? <span className={tableStyles.mailFailed} data-invitation-mail-failed>{t("invitationMailFailed")}</span>
                  : <span className={tableStyles.userSub}>{invitation.mailWaitsUntil
                    ? t("invitationMailLater", { ...inviteMailTime(invitation.mailWaitsUntil) }) : t("invitationPending")}</span>}
              </span>
            </div>
            <div role="cell" className={`${tableStyles.cell} ${tableStyles.roleCell}`}>
              {/* The role the invitation brings (WorkspaceAddMembersRole), then its two actions as icons
                  named in their tips, so the row stays one line as the members' in every language and width. */}
              <span className={tableStyles.role}>{workspaceMemberRoleName(t, invitation.restricted ? "restricted" : "member")}</span>
              {invitation.signupToken ? (
                <IconTipButton label={t("inviteLinkCopy")} className={tableStyles.invitationAction} data-invitation-copy
                  onClick={() => void copyInvitationLink(invitation.signupToken ?? "")}>
                  <LinkIcon size="regular" aria-hidden="true" />
                </IconTipButton>
              ) : null}
              <IconTipButton label={t("cancelInvitation")} className={tableStyles.invitationAction} data-invitation-cancel
                disabled={busyActions.has(`cancel:${invitation.id}`)} onClick={() => onCancelInvitation(invitation.id)}>
                <X size="regular" aria-hidden="true" />
              </IconTipButton>
            </div>
          </div>
          );
        })}
        {windowedInvitations.after > 0 ? <div aria-hidden="true" style={windowGapStyle(windowedInvitations.after)} /> : null}
        </div> : null}
      </div>
      {open && openMember ? (
        <SidebarActionMenu button={trigger} rows={menuRows}
          label={t(open.kind === "teamspaces" ? "ariaMemberTeamspaces" : "ariaMemberGroups", { name: label(openMember) })}
          close={() => setOpen(null)}
          search={filtering ? { label: t("memberTeamspaceFilter"), query: filter, onQuery: setFilter } : undefined}
          fit={350} />
      ) : null}
      {teamspace ? (
        <TeamspaceDialog session={session} workspace={workspace} initialView="manage" initialTeamspaceId={teamspace}
          initialTab="members" onClose={() => setTeamspace(null)} />
      ) : null}
    </div>
    <WindowsReadNotice failure={failure} onRetry={onRetry} after />
    {/* Outside the table's sideways scroller, which would clip it from the watch. */}
    <div ref={listEnd} aria-hidden="true" />
    </>
  );
}
