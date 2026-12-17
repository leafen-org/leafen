package app

import (
	"fmt"
	"strings"
)

// What a refused policy of an organization says to fix (request_refusal.go):
// the field as the request names it and what it takes.

// organizationSharingSecurityProblem is why an organization's sharing policy
// can't change as asked.
func organizationSharingSecurityProblem(input organizationSharingSecurityPolicyUpdateInput) string {
	if problem := firstNonempty(newIDProblem("requestId", input.RequestID, organizationSharingSecurityRequestIDRunes),
		expectedRevisionProblem("expectedPolicyVersion", input.ExpectedPolicyVersion, 0, "the policy's version as it was read")); problem != "" {
		return problem
	}
	for _, needed := range []struct {
		field string
		given bool
	}{
		{"publicWebSharing", input.PublicWebSharing != nil}, {"externalEmailSharing", input.ExternalEmailSharing != nil},
		{"guestAccess", input.GuestAccess != nil}, {"exports", input.Exports != nil},
	} {
		if !needed.given {
			return needed.field + " is left out: send it as it is to be, as it was read if it stays"
		}
	}
	for _, choice := range []struct {
		field  string
		given  *string
		values []string
	}{
		{"guestInvites", input.GuestInvites, []string{sharingSecurityGuestInvitesMembers, sharingSecurityGuestInvitesOwners}},
		{"membershipRequests", input.MembershipRequests, []string{"none", "all", "guests", "non_guests"}},
		{"memberAdds", input.MemberAdds, []string{sharingSecurityMemberAddsOwners, sharingSecurityMemberAddsApproval}},
		{"restrictedTeamspaceAdds", input.RestrictedTeamspaceAdds, []string{restrictedAddsOwners, restrictedAddsTeamspaceOwners, restrictedAddsMembers}},
		{"restrictedPageAdds", input.RestrictedPageAdds, []string{restrictedAddsOwners, restrictedAddsApproval, restrictedAddsMembers}},
	} {
		if choice.given != nil && !oneOf(*choice.given, choice.values...) {
			return queryChoiceProblem(choice.field, strings.Join(choice.values, ", "), *choice.given)
		}
	}
	if input.ViewLinkMaxSeconds != nil && (*input.ViewLinkMaxSeconds < 60 || *input.ViewLinkMaxSeconds > viewLinkMaxSeconds) {
		return fmt.Sprintf("viewLinkMaxSeconds is 60 to %d, not %d", viewLinkMaxSeconds, *input.ViewLinkMaxSeconds)
	}
	return queryPathProblem
}

// organizationStorageLimitProblem is why an organization's storage limit
// can't change as asked.
func organizationStorageLimitProblem(input organizationStorageLimitUpdateInput) string {
	if input.StorageLimitBytes != nil && *input.StorageLimitBytes < 0 {
		return fmt.Sprintf("storageLimitBytes is 0 or more, or null for no limit, not %d", *input.StorageLimitBytes)
	}
	return firstNonempty(newIDProblem("requestId", input.RequestID, organizationStoragePolicyRequestIDRunes),
		expectedRevisionProblem("expectedPolicyVersion", input.ExpectedPolicyVersion, 0, "the policy's version as it was read"), queryPathProblem)
}
