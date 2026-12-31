package app

import (
	"net/http"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// signedInPerson is the person signed in for something done signed in
// alone, never with a key; ok false when it answered the refusal instead,
// err then that answer's write (scripts/check-written-answers).
func signedInPerson(event *core.RequestEvent) (*core.Record, bool, error) {
	user, ok := authenticatedUser(event)
	if !ok {
		return nil, false, apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	if _, keyed := userKeyOf(event); keyed {
		return nil, false, apiError(event, http.StatusForbidden, errorCodeUserKeyClosed, "A key can't do this; it's done logged in.")
	}
	return user, true, nil
}

// A deleted account keeps no name and this address, which is no reader's to
// see: each reader says of it what it says of a person no longer here. Whoever a
// record names is named by these alone (scripts/check-account-names.mjs).
const deletedAccountEmailPrefix, deletedAccountEmailSuffix = "deleted+", "@invalid.leafen"

// deletedAccountOrganizationName names the empty organization a deleted
// account leaves behind, which no reader is shown.
const deletedAccountOrganizationName = "Deleted organization"

func deletedAccountEmail(userID string) string {
	return deletedAccountEmailPrefix + strings.ToLower(userID) + deletedAccountEmailSuffix
}

func visibleAccountEmail(email string) string {
	if strings.HasPrefix(email, deletedAccountEmailPrefix) && strings.HasSuffix(email, deletedAccountEmailSuffix) {
		return ""
	}
	return email
}

// accountEmailSQL is the account's address for a reader shown it.
func accountEmailSQL(alias string) string {
	return `CASE WHEN [[` + alias + `]].[[email]] LIKE '` + deletedAccountEmailPrefix + `%` + deletedAccountEmailSuffix +
		`' THEN '' ELSE [[` + alias + `]].[[email]] END`
}

// accountNameSQL is the account's own name, "" without one: what anyone who
// sees the person is told. A guest and a restricted member are shown no
// address but their own (peopleEmailShown), and an account without a name was
// named to them by its address (2026-12-31); one without is named by the
// address its reader is shown, or as one the app doesn't know.
func accountNameSQL(alias string) string {
	return `trim([[` + alias + `]].[[name]])`
}

// accountNameOrEmailSQL is the account's name, or its address without one,
// for a reader shown everyone's: a server's or an organization's
// administrator, an audit, who manages a page's sharing.
func accountNameOrEmailSQL(alias string) string {
	return `COALESCE(NULLIF(` + accountNameSQL(alias) + `, ''), ` + accountEmailSQL(alias) + `)`
}

// accountNameShownSQL is accountNameOrEmailSQL where shown holds, whether
// the reader is shown the account's address, and accountNameSQL elsewhere.
func accountNameShownSQL(alias, shown string) string {
	return `CASE WHEN ` + shown + ` THEN ` + accountNameOrEmailSQL(alias) + ` ELSE ` + accountNameSQL(alias) + ` END`
}

// accountNameFor is the name of an account read as a record, or without one
// its address to a reader shown it (readerEmails).
func accountNameFor(account *core.Record, emailShown bool) string {
	name := strings.TrimSpace(account.GetString("name"))
	if name == "" && emailShown {
		name = visibleAccountEmail(account.GetString("email"))
	}
	return name
}

// userDisplayName is accountNameFor of the account an ID names, "" for none.
func userDisplayName(app core.App, userID string, emailShown bool) string {
	// dropped read: a name only; unread, the account is named by its id
	if record, err := app.FindRecordById("users", userID); err == nil {
		return accountNameFor(record, emailShown)
	}
	return ""
}

func firstNonEmptyString(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}
