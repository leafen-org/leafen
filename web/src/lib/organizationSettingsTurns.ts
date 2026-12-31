import type { OrganizationSettingsMember, OrganizationSettingsSnapshot } from "@/organizationWire.generated";
import { organizationSettingsActions as actions } from "@/organizationWire.generated";
import type { OrganizationSettingsMutation } from "./workspaceOrganizationSettings";

// Every change of the organization's settings goes by one revision of them all, which a company directory's changes move
// too: made on an old one it is refused, whatever it changes. What a change is about is told apart here, so two about
// different things — another group's name, someone else's role — are both made (useWorkspaceOrganizationSettings).

const memberActions = new Set<string>([actions.memberDeactivate, actions.memberReactivate, actions.memberRemove, actions.memberRole,
  actions.ownerTransfer, actions.adminRoleAdd, actions.adminRoleRemove]);

/** Whether the change is of one of the organization's members, whose row it goes by. */
export function changesMember({ action }: OrganizationSettingsMutation) {
  return memberActions.has(action);
}

/** The member as the settings in hand have them: the members' first window, and those holding admin roles. */
export function memberInHand(snapshot: OrganizationSettingsSnapshot, memberId: string) {
  return [...snapshot.members, ...snapshot.adminRoleMembers].find((member) => member.id === memberId) ?? null;
}

/**
 * What the change is about, as the settings hold it: the same before and after another's change, this one still stands as
 * it was asked. A new group is about nothing there yet; a member is their role, status and admin roles; adding someone to a
 * group, or taking them out, is about the group being there, whoever else went in meanwhile.
 */
export function changeSubject(snapshot: OrganizationSettingsSnapshot, mutation: OrganizationSettingsMutation, member: OrganizationSettingsMember | null): string {
  const { organization } = snapshot;
  const group = snapshot.groups.find(({ id }) => id === mutation.targetId);
  const about = (): unknown => {
    if (changesMember(mutation)) return member && [member.role, member.status, [...member.adminRoles].sort()];
    switch (mutation.action) {
      case actions.groupCreate: return "new";
      case actions.groupUpdate: return group && group.name;
      case actions.groupDelete: return group && [group.name, group.memberCount];
      case actions.groupMemberAdd:
      case actions.groupMemberRemove: return group && group.id;
      case actions.adminGroupAdd:
      case actions.adminGroupRemove: return snapshot.adminGroups.some(({ groupId, role }) => groupId === mutation.targetId && role === mutation.value);
      case actions.rename: return organization.name;
      case actions.feedRetention: return organization.feedRetentionDays;
      case actions.analyticsRetention: return organization.analyticsRetentionDays;
      case actions.workspaceCreationPolicy: return organization.workspaceCreationPolicy;
      default: return null;
    }
  };
  return JSON.stringify(about() ?? null);
}

/** Whether a change goes again by itself over another's: not one that lets more people make workspaces. */
export function goesAgain(mutation: OrganizationSettingsMutation) {
  return !(mutation.action === actions.workspaceCreationPolicy && mutation.value === "members");
}
