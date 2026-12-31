package app

import (
	"errors"
	"net/http"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

var (
	errSignupRestricted        = errors.New(errorCodeSignupRestricted)
	errSignupPolicyUnavailable = errors.New(errorCodeSignupPolicyUnavailable)
)

// authorizeSelfServiceAccountCreation says whether someone may make their
// own account: anyone where sign-up is open, and where it is closed only
// someone an invitation admits (signup_invitations.go).
func authorizeSelfServiceAccountCreation(app core.App, admission signupAdmission) (storedAdministratorSettings, error) {
	settings, err := loadAdministratorSettings(app)
	if err != nil || settings.FormatVersion != 3 {
		return storedAdministratorSettings{}, failedBecause(errSignupPolicyUnavailable, err)
	}
	switch settings.SignupPolicy {
	case administratorSignupPolicyPublic:
		return settings, nil
	case administratorSignupPolicyClosed:
		if admission.Invited {
			return settings, nil
		}
		if admission.Away != nil {
			return storedAdministratorSettings{}, admission.Away
		}
		return storedAdministratorSettings{}, errSignupRestricted
	default:
		return storedAdministratorSettings{}, errSignupPolicyUnavailable
	}
}

// signupPolicyRefused is whether a failure is one the sign-up policy or an
// invitation refuses with, which signupPolicyFailure says.
func signupPolicyRefused(err error) bool {
	return errors.Is(err, errSignupRestricted) || errors.Is(err, errSignupPolicyUnavailable) ||
		errors.Is(err, errSignupInvitationInvalid) || errors.Is(err, errInvitationServiceAway)
}

// signupPolicyRefusal is such a failure, and any other as the policy unread.
func signupPolicyRefusal(err error) error {
	if signupPolicyRefused(err) {
		return err
	}
	return failedBecause(errSignupPolicyUnavailable, err)
}

func signupPolicyAPIError(event *core.RequestEvent, err error) error {
	failure := signupPolicyFailure(event, err)
	return apiErrorWithCause(
		event, failure.Status, failure.Code, failure.Message, diagnosticOperation(event),
		failure.Stage, failure.CauseCode, err,
	)
}

// signupPolicyFailure is how a route that made or let in an account refuses
// for the sign-up policy. An invitation that can't be used also says why
// beside it (invitation_ended.go), on whichever of those routes met it.
func signupPolicyFailure(event *core.RequestEvent, err error) apiFailureSpec {
	if cause := invitationEndedCause(err); invitationEndedSaid[cause] != "" {
		apiErrorBecause(event, "", cause)
		if out := (guestLinkTakenOut{}); errors.As(err, &out) {
			apiErrorAbout(event, &apiErrorTarget{Kind: pageGuestLinkPageKind, ID: out.pageID})
		}
		return apiFailureSpec{
			Status: http.StatusForbidden, Code: errorCodeSignupInvitationInvalid, Message: invitationEndedSaid[cause],
			Stage: "signup_policy", CauseCode: errorCodeSignupInvitationInvalid,
		}
	}
	if errors.Is(err, errSignupInvitationInvalid) {
		return apiFailureSpec{
			Status: http.StatusForbidden, Code: errorCodeSignupInvitationInvalid,
			Message: "This invitation can't make an account: it is for another address, already used, withdrawn or older than 7 days.",
			Stage:   "signup_policy", CauseCode: errorCodeSignupInvitationInvalid,
		}
	}
	if errors.Is(err, errSignupRestricted) {
		return apiFailureSpec{
			Status: http.StatusForbidden, Code: errorCodeSignupRestricted,
			Message: "Sign-up on this server is closed by its administrator's policy. Ask an administrator, or whoever told you about this server, for an invitation.",
			Stage:   "signup_policy", CauseCode: errorCodeSignupRestricted,
		}
	}
	// A service that doesn't say whether its invitation still waits is past
	// the server: the server's own 502, by which the screens know the server
	// itself is there.
	if errors.Is(err, errInvitationServiceAway) {
		apiErrorBecause(event, "", invitationServiceAway)
		return apiFailureSpec{
			Status: http.StatusBadGateway, Code: errorCodeSignupPolicyUnavailable,
			Message: "The service this invitation is to isn't answering now, so the invitation was left unused: open its link again in a while.",
			Stage:   "signup_policy", CauseCode: errorCodeSignupPolicyUnavailable,
		}
	}
	// The policy unread because the database stayed busy is the server's
	// failure, which the error writer tells busy (api_error_busy.go).
	status := http.StatusServiceUnavailable
	if isSQLiteBusyError(err) {
		status = http.StatusInternalServerError
	}
	return apiFailureSpec{
		Status: status, Code: errorCodeSignupPolicyUnavailable,
		Message: "Couldn't check the sign-up policy.",
		Stage:   "signup_policy", CauseCode: errorCodeSignupPolicyUnavailable,
	}
}
