package app

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// An Admin API token request refused over one of its fields names that
// field, as the native API's other refusals do (api_error_details.go): which
// one, whether it was missing or what it takes (2026-12-09: a revoke without
// requestId heard only "Check the Admin API token details.").

// notionAdminTokenFieldRefusal is a token request refused over one field.
type notionAdminTokenFieldRefusal struct {
	field, takes string
	missing      bool
	allowed      []string
}

func (refusal notionAdminTokenFieldRefusal) Error() string {
	return errorCodeNotionAdminTokenInvalid + ": " + refusal.field + ": " + refusal.takes
}

// Is makes it the invalid request it is.
func (refusal notionAdminTokenFieldRefusal) Is(target error) bool {
	return target == errNotionAdminTokenInvalid
}

func notionAdminTokenFieldRefused(field string, missing bool, takes string, allowed ...string) error {
	return notionAdminTokenFieldRefusal{field: field, takes: takes, missing: missing, allowed: allowed}
}

// notionAdminTokenRequestIDRefusal refuses a create's or a revoke's request
// ID that is missing or too long.
func notionAdminTokenRequestIDRefusal(requestID string) error {
	if requestID != "" && utf8.RuneCountInString(requestID) <= notionAdminTokenMaxRequestIDRunes {
		return nil
	}
	return notionAdminTokenFieldRefused("requestId", requestID == "",
		fmt.Sprintf("an ID of your own for this request, at most %d characters, which a retry sends again", notionAdminTokenMaxRequestIDRunes))
}

// notionAdminTokenCapabilitiesRefused refuses capabilities none of which,
// or one of which, a token takes, naming those it does.
func notionAdminTokenCapabilitiesRefused(missing bool) error {
	capabilities := make([]string, 0, len(notionAdminCapabilitySet))
	for capability := range notionAdminCapabilitySet {
		capabilities = append(capabilities, capability)
	}
	slices.Sort(capabilities)
	return notionAdminTokenFieldRefused("capabilities", missing, "one or more of "+strings.Join(capabilities, ", "), capabilities...)
}

// notionAdminTokenRefusalMessage is an invalid token request's message,
// naming the field it was refused over, when one was.
func notionAdminTokenRefusalMessage(event *core.RequestEvent, err error) string {
	var refusal notionAdminTokenFieldRefusal
	if !errors.As(err, &refusal) {
		return refusalMessage("Check the Admin API token details.", refusalReason(err))
	}
	// One missing is named with every other the request lacks, as the
	// operation's description tells them (api_error_details.go).
	if !refusal.missing {
		field := apiErrorField{Name: refusal.field, Problem: "it takes " + refusal.takes, Allowed: refusal.allowed}
		if len(refusal.allowed) > 0 {
			field.Problem = apiErrorFieldNotOneOf
		}
		apiErrorAboutOnly(event, nil, field)
	}
	return "Check " + refusal.field + ": " + refusal.takes + "."
}
