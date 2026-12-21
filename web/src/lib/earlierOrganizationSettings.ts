import type { OrganizationSettingsGroup, OrganizationSettingsSnapshot } from "@/organizationWire.generated";

// The organization's settings as a server of an earlier release gives them
// (lib/earlierServer.ts): its pages go on through every member and every
// group's members, a group coming again with more of its own, and say
// neither where a list's next window starts nor who holds admin roles. Read
// to their end they are the whole of both, which is what the screens ask of
// a first window that holds its whole list.

/** Whether a page of the settings is an earlier release's: it doesn't say where the members after it start. */
export function earlierSettingsPage(page: OrganizationSettingsSnapshot): boolean {
  return page.membersNextCursor === undefined;
}

/** Adds an earlier server's page of groups to those read: a group that came before goes on with more of its members. */
export function appendEarlierGroups(target: OrganizationSettingsGroup[], incoming: OrganizationSettingsGroup[]) {
  for (const group of incoming) {
    const held = target.find((candidate) => candidate.id === group.id && candidate.managedBy === group.managedBy);
    if (!held) {
      target.push({ ...group, members: [...group.members], membersNextCursor: null });
      continue;
    }
    const memberIds = new Set(held.members.map((member) => member.id));
    if (group.members.some((member) => memberIds.has(member.id))) throw new Error("Organization group member identity repeated.");
    held.members.push(...group.members);
    held.memberCount = group.memberCount;
    held.membersHasMore = group.membersHasMore;
  }
}

/** The settings read from an earlier server, in this release's shape: every list whole. */
export function earlierSettingsWhole(snapshot: OrganizationSettingsSnapshot): OrganizationSettingsSnapshot {
  return {
    ...snapshot,
    memberCount: snapshot.members.length,
    membersNextCursor: null,
    adminRoleMembers: snapshot.members.filter((member) => member.adminRoles.length > 0),
    adminGroups: [],
  };
}
