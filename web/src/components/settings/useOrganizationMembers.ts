import { useCallback } from "react";

import { readOrganizationSettingsMembers } from "@/organizationSettingsApi";
import {
  organizationBounds, organizationRoles, type OrganizationRole, type OrganizationSettingsMember, type OrganizationSettingsMutationResponse,
} from "@/organizationWire.generated";
import type { Session } from "@/types";
import { useReadWindows } from "./useReadWindows";
import { sortWorkspaceMembers, type WorkspaceMemberSort } from "./workspaceMemberTableModel";

/** An organization role's place when the table is sorted by role: the owner first, then as the roles are listed. */
const roleRank = Object.fromEntries(Object.values(organizationRoles).map((role, index) => [role, index])) as Record<OrganizationRole, number>;

const memberId = (member: OrganizationSettingsMember) => member.id;

/** Members as a change leaves them, by what the server answered it: those it changed as they are now, the one it removed gone. */
export function membersChanged(members: OrganizationSettingsMember[], answer: Pick<OrganizationSettingsMutationResponse, "members" | "deletedId">) {
  const changed = new Map(answer.members.map((member) => [member.id, member]));
  if (!answer.deletedId && !members.some((member) => changed.has(member.id))) return members;
  return members.flatMap((member) => member.id === answer.deletedId ? [] : [changed.get(member.id) ?? member]);
}

/**
 * The organization's members as its members table lists them. The settings
 * carry their first window, by name in the reader's language, which is all
 * of them in most organizations; the rest, another order and a search are
 * read a window at a time (useReadWindows).
 */
export function useOrganizationMembers({ session, organizationId, readAt, first, firstNext, sort, query, locale, label }: {
  session: Session;
  organizationId: string;
  /** Another value each time the settings were read again. */
  readAt: number;
  /** The settings' first window of members, by name. */
  first: OrganizationSettingsMember[];
  /** Where the members after the first window start; null when it holds them all. */
  firstNext: string | null;
  sort: WorkspaceMemberSort;
  query: string;
  locale: string;
  /** How the table names a member, which it orders by. */
  label: (member: OrganizationSettingsMember) => string;
}) {
  const wanted = query.trim().toLowerCase();
  const arrange = useCallback((members: OrganizationSettingsMember[]) => sortWorkspaceMembers(!wanted ? members : members.filter((member) => (
    member.displayName.toLocaleLowerCase().includes(wanted) || member.email.toLocaleLowerCase().includes(wanted)
  )), sort, label, locale, (member) => roleRank[member.role] ?? Number.MAX_SAFE_INTEGER), [label, locale, sort, wanted]);
  const { key: sortKey, descending } = sort;
  const read = useCallback((cursor: string, limit: number | undefined, signal: AbortSignal) => readOrganizationSettingsMembers(session, organizationId,
    { sort: sortKey, descending, query: wanted, locale, cursor, limit }, signal).then((page) => ({ items: page.members, next: page.nextCursor })),
  [descending, locale, organizationId, session, sortKey, wanted]);
  const { change, ...list } = useReadWindows({
    key: JSON.stringify([sortKey, descending, wanted, locale]), firstKey: JSON.stringify(["user", false, "", locale]), first, firstNext, readAt,
    typed: wanted !== "", most: organizationBounds.settingsMembersReadMost, idOf: memberId, arrange, read,
  });
  return {
    ...list,
    /** Shows a change the server answered at once, before the members are read again. */
    changed: useCallback((answer: OrganizationSettingsMutationResponse) => change((members) => membersChanged(members, answer)), [change]),
  };
}
