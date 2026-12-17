package app

import (
	"errors"
	"fmt"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// What refused server settings say to fix (request_refusal.go): the field as
// the request names it and what it takes, after "Check the administrator
// settings.". A password or a secret is named, never repeated.

// administratorSettingsProblem is settings refused for a reason. It reads as
// the bare code, which the settings' refusals are told apart by
// (administratorSettingsFieldError).
type administratorSettingsProblem struct{ reason string }

func (problem *administratorSettingsProblem) Error() string {
	return errorCodeAdministratorSettingsInvalid
}

// administratorSettingsInvalid refuses settings for the reason given.
func administratorSettingsInvalid(format string, args ...any) error {
	return &administratorSettingsProblem{reason: fmt.Sprintf(format, args...)}
}

// administratorSettingsReason is what refused settings say to fix, or "".
func administratorSettingsReason(err error) string {
	var problem *administratorSettingsProblem
	if errors.As(err, &problem) {
		return problem.reason
	}
	return ""
}

// administratorSettingsRefused answers settings refused for the reason given.
func administratorSettingsRefused(event *core.RequestEvent, reason string) error {
	return apiError(event, 400, errorCodeAdministratorSettingsInvalid, refusalMessage("Check the administrator settings.", reason))
}

// administratorSettingsInputProblem is why the settings every change sends
// whole can't be kept.
func administratorSettingsInputProblem(input administratorSettingsInput) string {
	switch {
	case input.Version != 3:
		return fmt.Sprintf("version is 3, not %d", input.Version)
	case input.Revision < 1:
		return "revision is the settings' as GET /admin/settings reads it"
	case !validAdministratorSignupPolicy(input.SignupPolicy):
		return fmt.Sprintf("signupPolicy is %s or %s, not %.80q", administratorSignupPolicyPublic, administratorSignupPolicyClosed, input.SignupPolicy)
	case !validAdministratorMemberAddPolicy(input.MemberAddPolicy):
		return fmt.Sprintf("memberAddPolicy is %s or %s, not %.80q", administratorMemberAddPolicyEnabled, administratorMemberAddPolicyDisabled, input.MemberAddPolicy)
	}
	return fmt.Sprintf("each text is at most %d bytes, and a password or a secret sent 1 to %d", maxAdministratorSettingsTextLength, maxAdministratorSecretLength)
}
