import { personDistinction } from "@/lib/peopleDirectory";
import { useCallback, useRef, useState } from "react";
import { useTranslation } from "react-i18next";

import { AppSelect } from "@/components/AppSelect";
import { confirmAction } from "@/components/ConfirmActionDialog";
import { LinePieces } from "@/components/LinePieces";
import { PersonAvatar } from "@/components/people/PersonAvatar";
import { SidebarActionMenu, type SidebarMenuRow } from "@/components/sidebar/SidebarActionMenu";
import { DotsHorizontal } from "@/icons/leafen";
import { requestAccountHistory } from "@/lib/accountHistory";
import { joinSentences } from "@/lib/sentenceGap";
import { useServiceAnswers } from "@/lib/serverServices";
import { useNearScrollEnd } from "@/lib/useNearScrollEnd";
import { useWindowedRows, windowGapStyle } from "@/lib/useWindowedRows";
import type { OrganizationSettingsMutate } from "@/lib/organizationModule";
import {
  organizationSettingsActions,
  type OrganizationRole,
  type OrganizationSettingsMember,
} from "@/organizationWire.generated";
import type { Session } from "@/types";
import {
  editableOrganizationRoles,
  organizationAdminRoleLabel,
  organizationMemberLabel,
  organizationRoleLabel,
} from "./organizationSettingsModel";
import { SettingsSearchToggle } from "./SettingsSearchToggle";
import groupStyles from "./WorkspaceGroups.module.css";
import { organizationMemberRemovalWords } from "./memberRemovalWords";
import { useOrganizationMembers } from "./useOrganizationMembers";
import { WindowsReadNotice } from "./WindowsReadNotice";
import { type WorkspaceMemberSort } from "./workspaceMemberTableModel";
import { WorkspaceMemberSortHead } from "./WorkspaceMemberSortHead";
import tableStyles from "./WorkspaceMemberTable.module.css";
import local from "./WorkspaceOrganizationMembers.module.css";
import { styles } from "./workspaceSettingsOverviewStyles";
import { ownWords } from "@/lib/textDirection";

/** Rows drawn whole up to this many; past it, those near what the window shows. */
const WINDOW_THRESHOLD = 60;
/** A row's height before it is drawn (.row min-height). */
const ROW_HEIGHT = 42;

/**
 * The organization's people, as 사람's member table: who, their role, and
 * what else can be done with them under "⋯", as a member's row has it.
 * Its order is that table's too — by name, A to Z at first, under
 * "사용자 ↑", or by role (2026-11-15: rows came as the server listed them,
 * the owner between the others). Only the rows near what the window shows
 * are drawn, and the members come a window at a time
 * (useOrganizationMembers): an organization of 10,000 drew every row and
 * read every member before its settings let go (2026-12-12).
 */
export function WorkspaceOrganizationMembers({
  session,
  organizationId,
  members,
  membersNext,
  readAt,
  userId,
  serverAdministrator,
  disabled,
  mutate,
}: {
  session: Session;
  organizationId: string;
  /** The settings' first window of members, by name. */
  members: OrganizationSettingsMember[];
  /** Where the members after the first window start; null when it holds them all. */
  membersNext: string | null;
  /** Another value each time the settings were read again. */
  readAt: number;
  userId: string;
  /** The person administers the server, whose users they deactivate there. */
  serverAdministrator: boolean;
  disabled: boolean;
  mutate: OrganizationSettingsMutate;
}) {
  const { t, i18n } = useTranslation(["workspaceSettingsDialog", "common"]);
  // Deactivated here, someone is out of the organization's workspaces and
  // pages alone: they log in as before, to their own workspaces, other
  // organizations and the services beside the pages, which keep their own
  // members. The server's users are where an account is stopped whole
  // (2026-12-28: it said they couldn't log in, and they could).
  const messenger = useServiceAnswers("messenger"), drive = useServiceAnswers("drive");
  const deactivateDescription = joinSentences([
    t("deactivateDescription"),
    t(messenger || drive ? "deactivateKeepsLoginAndServices" : "deactivateKeepsLogin"),
    t(serverAdministrator ? "deactivateWholeHere" : "deactivateWholeAsk"),
  ]);
  const [query, setQuery] = useState("");
  const [sort, setSort] = useState<WorkspaceMemberSort>({ key: "user", descending: false });
  const [openId, setOpenId] = useState("");
  const trigger = useRef<HTMLButtonElement>(null);
  const label = useCallback((member: OrganizationSettingsMember) => organizationMemberLabel(member, userId, t), [t, userId]);
  const { shown: filtered, pending, rereading, readMore, failure, retry, changed } = useOrganizationMembers({
    session, organizationId, readAt, first: members, firstNext: membersNext, sort, query, locale: i18n.language, label,
  });
  // What the server answered shows in its row at once; the list is read again after it.
  const change = async (member: OrganizationSettingsMember, mutation: Omit<Parameters<OrganizationSettingsMutate>[0], "targetId">) => {
    const answer = await mutate({ ...mutation, targetId: member.id }, { member });
    if (answer) changed(answer);
  };
  const listRef = useRef<HTMLDivElement>(null);
  const openIndex = openId ? filtered.findIndex((member) => member.id === openId) : -1;
  const windowed = useWindowedRows({
    listRef, count: filtered.length, threshold: WINDOW_THRESHOLD, estimateSize: () => ROW_HEIGHT,
    getItemKey: (index) => filtered[index]?.id ?? index, pinned: openIndex >= 0 ? [openIndex] : [],
  });
  const listEnd = useRef<HTMLDivElement>(null);
  // Read on as the table's end comes up from below; the groups, roles and log under it stay where a jump to them lands.
  useNearScrollEnd(listEnd, readMore, 400, filtered.length, { lowerHalf: true });

  // Removing someone asks first, and says what they leave behind.
  const remove = async (member: OrganizationSettingsMember, name: string) => {
    if (await confirmAction({
      message: t("removeOrgMemberConfirm", { name }), detail: await organizationMemberRemovalWords(session, organizationId, member.id, t),
      confirmLabel: t("remove"), danger: true,
    })) await change(member, { action: organizationSettingsActions.memberRemove });
  };
  // A row's action starts with the menu closed: a window it opens takes the keys.
  const closing = (action: () => void) => () => { setOpenId(""); action(); };
  const rowsFor = (member: OrganizationSettingsMember): SidebarMenuRow[] => {
    const label = organizationMemberLabel(member, userId, t);
    const deactivated = member.status === "deactivated";
    const rows: SidebarMenuRow[] = [];
    if (organizationId) {
      rows.push({
        key: "history", label: t("accountHistory.title"), data: { "data-member-history": member.userId },
        run: closing(() => requestAccountHistory({ organizationId, userId: member.userId, name: label })),
      });
    }
    if (member.canTransferOwnership) {
      rows.push({
        key: "owner", label: t("makeOwner"), disabled,
        run: closing(() => void confirmAction({
          // Passing ownership makes the owner a member; only the new owner can pass it back.
          message: t("makeOwnerConfirm", { name: label }), detail: t("makeOwnerConfirmDetail"),
          confirmLabel: t("makeOwner"), danger: true,
        }).then((confirmed) => {
          if (confirmed) void change(member, { action: organizationSettingsActions.ownerTransfer });
        })),
      });
    }
    if (member.canManageLifecycle) {
      rows.push({
        key: "lifecycle", label: deactivated ? t("reactivate") : t("deactivate"), disabled,
        description: deactivated ? undefined : deactivateDescription,
        run: closing(() => void change(member, {
          action: deactivated ? organizationSettingsActions.memberReactivate : organizationSettingsActions.memberDeactivate,
        })),
      });
      rows.push({
        // Someone who owns a workspace stays until it has passed to someone
        // else, which that workspace's settings do.
        key: "remove", label: t("remove"), separatorBefore: true, disabled: disabled || member.requiresContentReassignment,
        description: member.requiresContentReassignment ? t("removeOwnsWorkspace") : undefined,
        run: closing(() => void remove(member, label)),
      });
    }
    return rows;
  };
  const openMember = openIndex >= 0 ? filtered[openIndex] : undefined;

  return (
    <section className={styles.section} role="region" aria-label={t("organizationMembersTitle")} data-organization-members>
      <div className={styles.sectionTitle}>{t("organizationMembersTitle")}</div>
      <div className={groupStyles.tools}>
        <span />
        <span className={groupStyles.toolButtons}>
          <SettingsSearchToggle query={query} onQueryChange={setQuery} placeholder={t("searchPeoplePlaceholder")} />
        </span>
      </div>
      <WindowsReadNotice failure={failure} onRetry={retry} />
      <div className={tableStyles.scroller} aria-busy={disabled || pending || rereading}>
        <div role="table" className={local.table} aria-label={t("organizationMembersTitle")}>
          <div role="row" className={`${local.headRow} ${tableStyles.headRow}`}>
            <WorkspaceMemberSortHead sortKey="user" text={t("memberColumnUser")} sort={sort} onSort={setSort} />
            <WorkspaceMemberSortHead sortKey="role" text={t("memberColumnRole")} sort={sort} onSort={setSort} />
            <div role="columnheader" className={tableStyles.headCell} aria-label={t("domainActionsColumn")} />
          </div>
          <div ref={listRef} role="rowgroup" className={local.rows} data-pending={pending ? "true" : undefined}>
          {windowed.entries.map((entry) => {
            if (entry.kind === "gap") return <div key={entry.key} aria-hidden="true" style={windowGapStyle(entry.size)} />;
            const member = filtered[entry.index];
            const label = organizationMemberLabel(member, userId, t);
            const deactivated = member.status === "deactivated";
            // Who has turned 2-step verification on, which the organization's sign-in rule may ask of its members.
            const note = [
              // Stopped on the whole server, by a company's directory or an administrator, their membership as it was:
              // before the address, which is cut at the line's end.
              member.suspended ? t("managedUsersSuspended") : "",
              member.email || (member.userId ? personDistinction(member.userId) : ""),
              deactivated ? t("statusDeactivated") : "",
              ...member.adminRoles.map((role) => organizationAdminRoleLabel(role, t)),
              member.twoStep ? t("mfaOn") : "",
            ];
            const hasMenu = rowsFor(member).length > 0;
            return (
              <div key={member.id} ref={windowed.measure} data-index={entry.index} role="row" className={local.row}
                data-organization-member={member.userId} data-muted={deactivated || member.suspended ? "true" : undefined}>
                <div role="cell" className={tableStyles.userCell}>
                  <PersonAvatar className={tableStyles.avatar} userId={member.userId} name={label} size={28} suspended={member.suspended} />
                  <span className={styles.memberText}>
                    <strong {...ownWords()}>{label}</strong>
                    <span><LinePieces pieces={note} /></span>
                  </span>
                </div>
                <div role="cell" className={tableStyles.cell}>
                  {member.canManageRole ? (
                    <AppSelect value={member.role} look="value" className={local.roleSelect} aria-label={t("ariaOrgRoleFor", { label })} disabled={disabled}
                      onChange={(event) => void change(member, {
                        action: organizationSettingsActions.memberRole,
                        value: event.target.value as OrganizationRole,
                      })}>
                      {editableOrganizationRoles.map((role) => (
                        <option key={role} value={role}>{organizationRoleLabel(role, t)}</option>
                      ))}
                    </AppSelect>
                  ) : <span className={tableStyles.role}>{organizationRoleLabel(member.role, t)}</span>}
                </div>
                <div role="cell" className={local.menuCell}>
                  {hasMenu ? (
                    <button type="button" className={groupStyles.iconButton} aria-haspopup="menu" aria-expanded={openId === member.id}
                      aria-label={t("organizationMemberMenu", { name: label })} data-organization-member-menu={member.userId}
                      onClick={(event) => { trigger.current = event.currentTarget; setOpenId(openId === member.id ? "" : member.id); }}>
                      <DotsHorizontal size="regular" aria-hidden="true" />
                    </button>
                  ) : null}
                </div>
              </div>
            );
          })}
          {windowed.after > 0 ? <div aria-hidden="true" style={windowGapStyle(windowed.after)} /> : null}
          </div>
        </div>
      </div>
      <WindowsReadNotice failure={failure} onRetry={retry} after />
      {/* Outside the table's sideways scroller, which would clip it from the watch. */}
      <div ref={listEnd} aria-hidden="true" />
      {!filtered.length && !pending && !failure ? (
        <div className={styles.emptyState}>{query.trim() ? t("noSearchResults") : t("noOrgMembers")}</div>
      ) : null}
      {openMember ? (
        <SidebarActionMenu button={trigger} rows={rowsFor(openMember)} width={260}
          label={t("organizationMemberMenu", { name: organizationMemberLabel(openMember, userId, t) })}
          close={() => setOpenId("")} />
      ) : null}
    </section>
  );
}
