// Who may invite guests, add members and ask to join, as the security
// settings offer them (WorkspaceSharingSecurity) and the audit log says which
// was chosen (organizationAuditModel): each stored value with its words, in
// the order the list has them.

/** Who brings a guest to a page: any member, any member once an owner approves, or the owners. */
export const GUEST_INVITERS = { members: "restrictedAddsMembers", approval: "restrictedAddsApproval", owners: "memberAddsOwners" } as const;
export type GuestInviters = keyof typeof GUEST_INVITERS;

/** Two stored settings, one choice: whether a member's invite goes at once and, where it doesn't, whether they may ask for it. */
export function guestInvitersOf(guestInvites: unknown, guestInviteRequests: boolean): GuestInviters {
  return guestInvites === "members" ? "members" : guestInviteRequests ? "approval" : "owners";
}

export const MEMBER_ADDERS = { approval: "restrictedAddsApproval", owners: "memberAddsOwners" } as const;
export const RESTRICTED_TEAMSPACE_ADDERS = {
  members: "restrictedAddsMembers", teamspace_owners: "restrictedAddsTeamspaceOwners", owners: "memberAddsOwners",
} as const;
export const RESTRICTED_PAGE_ADDERS = { members: "restrictedAddsMembers", approval: "restrictedAddsApproval", owners: "memberAddsOwners" } as const;
export const MEMBERSHIP_ASKERS = {
  all: "membershipAskersAll", non_guests: "membershipAskersNonGuests", guests: "membershipAskersGuests", none: "membershipAskersNone",
} as const;
