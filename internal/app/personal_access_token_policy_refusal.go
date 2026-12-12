package app

import (
	"errors"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A personal access token whose workspace now leaves tokens to its owners
// ("PAT를 만들 수 있는 사람": 워크스페이스 소유자만, or its owners and some
// groups) stops for a member outside them — and its answer says that is
// why, as the organization's key policy does (notionTokenRefusalOf), not
// only that the token is invalid: the token itself is fine and works again
// once the policy lets its maker in, so its developer shouldn't go and make
// it again.

// personalAccessTokenPolicyHeld is a token its workspace's token policy
// holds out; groups marks a policy that lets some groups in beside the
// owners.
type personalAccessTokenPolicyHeld struct{ groups bool }

func (held personalAccessTokenPolicyHeld) Error() string { return errorCodePersonalAccessTokenOwners }

// reason is what the token's answer says after "API token is invalid".
func (held personalAccessTokenPolicyHeld) reason() string {
	if held.groups {
		return "this workspace lets only its owners and the groups they chose use personal access tokens, and the token's " +
			"maker isn't in one of them; the same token works again once they are, or once the workspace lets every member " +
			"make tokens"
	}
	return "this workspace lets only its owners use personal access tokens, so a member's token is held while that " +
		"lasts; the same token works again once the workspace lets members make tokens"
}

// personalAccessTokenPolicyHeldIn is the hold of the workspace's token
// policy as it stands.
func personalAccessTokenPolicyHeldIn(app core.App, workspaceID string) error {
	held := personalAccessTokenPolicyHeld{}
	// dropped read: words the refusal only; unread, it names the owners alone
	if policies, err := loadWorkspaceConnectionPolicies(app, workspaceID); err == nil {
		held.groups = len(personalAccessTokensLimit(policies).Groups) > 0
	}
	return held
}

// personalAccessTokenPolicyHeldOf is the hold err is, if it is one.
func personalAccessTokenPolicyHeldOf(err error) (personalAccessTokenPolicyHeld, bool) {
	var held personalAccessTokenPolicyHeld
	return held, errors.As(err, &held)
}
