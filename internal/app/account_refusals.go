package app

import (
	"fmt"
	"maps"
	"slices"
	"strings"
)

// What a refused sign-up, sign-in or account change says to fix
// (request_refusal.go): the field as the request names it and what it takes.
// A password, a code, a ticket or a link's token is never repeated, and
// whether an address is an account here is never said.

// accountEmailProblem is why an address isn't one an account can have.
const accountEmailProblem = "email is one address, such as kim@example.com"

// newPasswordProblem is the one rule every new password meets
// (authPasswordAcceptable), by the two fields a request types it in.
func newPasswordProblem(field, again string) string {
	return fmt.Sprintf("%s is %d characters or more, or %d or more with both a letter and a digit, and %s the same",
		field, authPasswordLongEnough, minimumAuthPasswordLength, again)
}

// accountNameProblem is why a person's name isn't one, or "".
func accountNameProblem(field, name string) string {
	if name == "" || len(name) > maxAuthNameLength {
		return fmt.Sprintf("%s is 1 to %d characters", field, maxAuthNameLength)
	}
	return ""
}

// registrationProblem is why an account can't be made as asked.
func registrationProblem(input registrationInput, emailOK bool) string {
	if !emailOK {
		return accountEmailProblem
	}
	return firstNonempty(accountNameProblem("name", input.Name),
		fmt.Sprintf("password is %d characters or more, or %d or more with both a letter and a digit", authPasswordLongEnough, minimumAuthPasswordLength))
}

// administratorSetupProblem is why the first administrator can't be made as
// asked: one given a name alone needs no address and no password.
func administratorSetupProblem(input administratorSetupInput) string {
	if strings.TrimSpace(input.Email) != "" {
		if _, valid := normalizeEmailIdentity(input.Email); !valid {
			return accountEmailProblem + ", or left out"
		}
	}
	return firstNonempty(accountNameProblem("name", input.Name), newPasswordProblem("password", "passwordConfirm")+", or both left out")
}

// accountProfileProblem is why a name and photo can't change as asked.
func accountProfileProblem(input accountProfileMutationInput, sent accountProfileSentFields) string {
	if problem := firstNonempty(newIDProblem("requestId", input.RequestID, maxAccountProfileRequestIDRunes),
		expectedRevisionProblem("baseRevision", input.BaseRevision, 0, "the profile's revision as it was read")); problem != "" {
		return problem
	}
	if sent.DisplayName != nil {
		if problem := accountNameProblem("displayName", input.DisplayName); problem != "" {
			return problem
		}
	}
	return fmt.Sprintf("avatar is an uploaded photo's address or a built-in icon's, up to %d characters, or \"\" for none", maxAccountProfileAvatarRunes)
}

// accountDisplayPreferencesProblem is why a display setting can't be kept.
func accountDisplayPreferencesProblem(input accountDisplayPreferencesInput) string {
	choices := func(values map[string]struct{}) string { return strings.Join(slices.Sorted(maps.Keys(values)), ", ") }
	switch {
	case input.TimeZone != nil && !validAccountTimeZone(*input.TimeZone):
		return fmt.Sprintf("timeZone is an IANA time zone such as Asia/Seoul, or \"\" for none, not %.80q", *input.TimeZone)
	case input.DateMentionFormat != nil && !validDateMentionFormat(*input.DateMentionFormat):
		return fmt.Sprintf("dateMentionFormat is one of %s, not %.80q", choices(dateMentionFormats), *input.DateMentionFormat)
	case input.NumberFormat != nil && !validAccountNumberFormat(*input.NumberFormat):
		return fmt.Sprintf("numberFormat is one of %s, not %.80q", choices(accountNumberFormats), *input.NumberFormat)
	case input.UpdateSeenVersion != nil:
		return fmt.Sprintf("updateSeenVersion is a release's version such as 1.2.3, not %.80q", *input.UpdateSeenVersion)
	}
	return ""
}

// accountDeletionProblem is why an account can't be deleted as asked.
func accountDeletionProblem(input accountDeletionInput) string {
	return firstNonempty(newIDProblem("requestId", input.RequestID, maxAccountDeletionRequestIDRunes),
		"email is the account's own address or name, typed to confirm it")
}
