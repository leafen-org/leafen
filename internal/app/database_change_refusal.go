package app

import (
	"net/http"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A change to a database — its settings and templates, its sprints, data
// sources, properties, views, page layout and automations — that its person
// may not make is answered in one way by each of its routes: someone who
// reads the page it is on is told they may only view it, what the change
// takes and how to get it (403), as a page's own changes tell them
// (answerPageChangeRefused); someone who can't open that page hears the
// route's own "not found", which doesn't say whether it is there. Each of
// them said "not found" to both (2026-12-22: "Database settings not found."
// to a reader's agent making a template), and the agent took the database
// for gone where its person had only to ask for access.

// databaseViewOnlyMessage is why a change to a database someone may only
// view or comment on is refused. The request it names is taken from anyone
// who can open the page (access_request_routes.go).
const databaseViewOnlyMessage = "You can view this database but not change it: that takes edit access to the page it is on. " +
	"Ask someone who edits that page for it, or request it: POST /pages/{pageId}/access-requests with role edit."

// answerDatabaseChangeRefused answers a refused change to a database on the
// page the route's address names; missing is the route's own answer to one
// that isn't there, which a refused read, and anyone else, hears.
func answerDatabaseChangeRefused(event *core.RequestEvent, missing func() error) error {
	user, ok := authenticatedUser(event)
	if !ok || event.Request.Method == http.MethodGet {
		return missing()
	}
	viewOnly, err := pageViewOnlyFor(event.App, user.Id, strings.TrimSpace(event.Request.PathValue("pageId")))
	// dropped read: chooses the refusal's words only; unread, the route's own is told
	if err != nil || !viewOnly {
		return missing()
	}
	return apiError(event, http.StatusForbidden, errorCodePermissionDenied, databaseViewOnlyMessage)
}

// databasePropertyAccessRefused is the refusal of a property's access rule,
// which takes full access to its database, to someone without it: with the
// access they have where they open the page it is on, as its sharing's is
// (public_mutation_full_access_refusal.go), else the property not found.
func databasePropertyAccessRefused(app core.App, actorID, pageID string) error {
	reader, err := authorizePageAccessRole(app, actorID, pageID, pageAccessRoleView)
	reader = reader.apartFromHold()
	// dropped read: chooses the refusal's words only; unread, the property is told not found
	if err != nil || reader.AccessRole >= pageAccessRoleFullAccess {
		return errDatabasePropertyAccessNotFound
	}
	return refusedFor(http.StatusForbidden, errorCodePermissionDenied, "Who sees or changes a property is set with full access to its database, "+
		"and you have "+pageAccessRoleName(reader.AccessRole)+" access. Ask someone with full access to set it, or to give you full access.")
}
