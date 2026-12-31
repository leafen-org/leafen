import { useCallback, useEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";

import { organizationSettingsActions, type OrganizationAdminRole, type OrganizationSettingsMember } from "@/organizationWire.generated";
import type { OrganizationAdminRolesProps } from "@/lib/organizationModule";
import {
  organizationAdminRoleDescription,
  organizationAdminRoleLabel,
  organizationAdminRoleOrder,
  organizationMemberLabel,
} from "@/components/settings/organizationSettingsModel";
import rows from "@/components/settings/SettingsRows.module.css";
import { styles } from "@/components/settings/workspaceSettingsOverviewStyles";
import { WorkspaceGroupAddMembers } from "@/components/settings/WorkspaceGroupAddMembers";
import { SidebarActionMenu } from "@/components/sidebar/SidebarActionMenu";
import { GroupPeopleIcon } from "@/icons/leafen";
import { ownWords } from "@/lib/textDirection";
import local from "./OrganizationAdminRoles.module.css";

/** Whether a member can take an admin role they don't hold themselves. */
const takes = (role: OrganizationAdminRole) => (member: OrganizationSettingsMember) =>
  member.canManageAdminRoles && !given(role)(member);

/** Whether a member holds an admin role of their own, not by a company group alone. */
const given = (role: OrganizationAdminRole) => (member: OrganizationSettingsMember) =>
  member.adminRoles.includes(role) && !member.groupAdminRoles.includes(role);

/**
 * "관리자 역할 관리": each admin role with what it covers and who holds it;
 * the organization's owner adds members to a role and takes them off. A
 * member may hold several; a guest or the owner holds none. "멤버 추가"
 * opens the organization group window's picker (2026-11-13: a bare list of
 * names, with no search or email): the organization's people by name or
 * email, each with picture, name and email, several at once — found among
 * those in hand when they are all the members, else by the server, as the
 * settings carry only the members' first window and those holding a role.
 * A company group takes a role as a member does ("회사 그룹 추가", where the
 * organization has any): its people hold it while they are on the group, and
 * stand as the group, with how many they are.
 */
export function OrganizationAdminRoles({ members, membersWhole, holders: roleHolders, groups, companyGroups, findMembers, userId, disabled, mutate }: OrganizationAdminRolesProps) {
  const { t } = useTranslation("workspaceSettingsDialog");
  const [adding, setAdding] = useState<OrganizationAdminRole | null>(null);
  // The people picked go in one after another: each change is made against
  // the settings as the one before left them (sent at once, the second was
  // refused for its old revision).
  const [groupsFor, setGroupsFor] = useState<OrganizationAdminRole | null>(null);
  const groupButton = useRef<HTMLButtonElement | null>(null);
  const [queued, setQueued] = useState<{ role: OrganizationAdminRole; member: OrganizationSettingsMember }[]>([]);
  useEffect(() => {
    if (!queued.length || disabled) return;
    const [next, ...rest] = queued;
    setQueued(rest);
    void mutate({ action: organizationSettingsActions.adminRoleAdd, targetId: next.member.id, value: next.role }, { member: next.member });
  }, [disabled, mutate, queued]);
  const candidatesFor = (role: OrganizationAdminRole) => members.filter(takes(role));
  // Those the server found, by account, for the membership a pick adds.
  const found = useRef(new Map<string, OrganizationSettingsMember>());
  const findForAdding = useCallback(async (words: string, limit: number, exclude: readonly string[], signal: AbortSignal) => {
    const people = adding ? await findMembers(adding, words, limit, exclude, signal) : [];
    for (const person of people) found.current.set(person.userId, person);
    return people;
  }, [adding, findMembers]);
  return (
    <section className={`${styles.section} ${local.roles}`} role="region" aria-label={t("adminRolesTitle")} data-organization-admin-roles data-settings-part="admin-roles">
      <div className={styles.sectionTitle}>{t("adminRolesTitle")}</div>
      <p className={rows.lead}>{t("adminRolesSubtitle")}</p>
      <table className={`${rows.table} ${local.table}`}>
        <thead>
          <tr><th>{t("adminRoleColumn")}</th><th className={rows.holdersColumn}>{t("adminRoleHoldersColumn")}</th></tr>
        </thead>
        <tbody>
          {organizationAdminRoleOrder.map((role) => {
            const label = organizationAdminRoleLabel(role, t);
            const holders = roleHolders.filter(given(role));
            const held = groups.filter((group) => group.role === role);
            const offered = companyGroups.filter((group) => !held.some((one) => one.groupId === group.id));
            const candidates = candidatesFor(role);
            return (
              <tr key={role} data-admin-role={role}>
                <td>
                  <strong>{label}</strong>
                  <span className={rows.cellNote}>{organizationAdminRoleDescription(role, t)}</span>
                </td>
                <td>
                  <div className={rows.wrapCell}>
                  {holders.map((member) => {
                    const name = organizationMemberLabel(member, userId, t);
                    return (
                      <span key={member.id} className={rows.holder}>
                        {name}
                        {member.canManageAdminRoles ? (
                          <button type="button" aria-label={t("ariaAdminRoleRemove", { name, role: label })} disabled={disabled}
                            onClick={() => void mutate({ action: organizationSettingsActions.adminRoleRemove, targetId: member.id, value: role }, { member })}>
                            ×
                          </button>
                        ) : null}
                      </span>
                    );
                  })}
                  {held.map((group) => (
                    <span key={group.groupId} className={rows.holder} data-admin-group={group.groupId}>
                      <GroupPeopleIcon size="small" aria-hidden="true" />
                      <span><span {...ownWords()}>{group.name}</span> · {t("groupMemberCount", { count: group.memberCount })}</span>
                      <button type="button" aria-label={t("ariaAdminRoleRemove", { name: group.name, role: label })} disabled={disabled}
                        onClick={() => void mutate({ action: organizationSettingsActions.adminGroupRemove, targetId: group.groupId, value: role })}>
                        ×
                      </button>
                    </span>
                  ))}
                  {candidates.length > 0 || !membersWhole ? (
                    <button type="button" className={rows.addHolder} aria-label={t("ariaAdminRoleAdd", { role: label })}
                      aria-haspopup="dialog" disabled={disabled || queued.length > 0} onClick={() => setAdding(role)}>
                      {t("adminRoleAddMember")}
                    </button>
                  ) : holders.length + held.length === 0 && !offered.length ? <span className={rows.none}>{t("adminRoleNoHolders")}</span> : null}
                  {offered.length ? (
                    <button type="button" className={rows.addHolder} aria-label={t("ariaAdminRoleAddGroup", { role: label })}
                      aria-haspopup="menu" aria-expanded={groupsFor === role} disabled={disabled}
                      onClick={(event) => { groupButton.current = event.currentTarget; setGroupsFor(role); }}>
                      {t("adminRoleAddGroup")}
                    </button>
                  ) : null}
                  </div>
                </td>
              </tr>
            );
          })}
        </tbody>
      </table>
      {groupsFor ? (
        <SidebarActionMenu button={groupButton} width={248} label={t("ariaAdminRoleAddGroup", { role: organizationAdminRoleLabel(groupsFor, t) })}
          close={() => setGroupsFor(null)}
          rows={companyGroups.filter((group) => !groups.some((held) => held.role === groupsFor && held.groupId === group.id)).map((group) => ({
            key: group.id, label: group.name, icon: <GroupPeopleIcon size="regular" aria-hidden="true" />,
            run: () => {
              setGroupsFor(null);
              void mutate({ action: organizationSettingsActions.adminGroupAdd, targetId: group.id, value: groupsFor });
            },
          }))} />
      ) : null}
      {adding ? (
        <WorkspaceGroupAddMembers groupName={organizationAdminRoleLabel(adding, t)} candidates={candidatesFor(adding)} busy={disabled}
          lead={t("adminRoleAddLead")} onClose={() => setAdding(null)}
          find={membersWhole ? undefined : findForAdding}
          onAdd={(userIds) => {
            const candidates = candidatesFor(adding);
            setQueued(userIds.flatMap((picked) => {
              const member = candidates.find((candidate) => candidate.userId === picked) ?? found.current.get(picked);
              return member ? [{ role: adding, member }] : [];
            }));
            setAdding(null);
          }} />
      ) : null}
    </section>
  );
}
