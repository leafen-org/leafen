package app

import (
	"net/http"
	"slices"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A database row's actions — its copy, trash, restore, deletion for good and
// move — share one request record (databaseRowPageActionInput), each reading
// some of its fields. A field sent that the action doesn't read is refused,
// named with the fields it reads, as a field no operation reads is
// (api_agent_unknown_fields.go): read by one action, a field passes that
// check for all of them, and a trash, restore or copy sent a move's
// omitMissingProperties, or a move out as a page sent it, took it without a
// word and did the rest (2026-12-10).

// databaseRowActionReads names the fields of the shared record each action
// reads beyond requestId and expectedAuthorityRevision (a restore reads what
// a trash does).
var databaseRowActionReads = map[string][]string{
	"duplicate":          {"asHeld", "position"},
	"trash":              {"asHeld", "madeMsAgo", "after"},
	"delete-permanently": {},
	"move-into-database": {"asHeld", "madeMsAgo", "after", "targetDataSourceId", "position", "undoes", "preview", "acceptDroppedPropertyIds", "acceptDroppedComingBack", "omitMissingProperties"},
	"move-out-as-a-page": {"asHeld", "madeMsAgo", "after", "targetPageId", "targetTopLevel", "targetTeamspaceId", "preview", "leaveDatabase", "fromTrash"},
}

// databaseRowActionSent are the record's fields a request sent, by name.
func databaseRowActionSent(input databaseRowPageActionInput) []string {
	sent := []string{}
	add := func(name string, given bool) {
		if given {
			sent = append(sent, name)
		}
	}
	add("asHeld", input.AsHeld)
	add("madeMsAgo", input.MadeMsAgo != nil)
	add("after", len(input.After) > 0)
	add("targetDataSourceId", input.TargetDataSourceID != "")
	add("targetPageId", input.TargetPageID != "")
	add("targetTopLevel", input.TargetTopLevel)
	add("targetTeamspaceId", input.TargetTeamspaceID != nil)
	add("preview", input.Preview)
	add("acceptDroppedPropertyIds", len(input.AcceptDroppedPropertyIDs) > 0)
	add("acceptDroppedComingBack", input.AcceptDroppedComingBack)
	add("position", input.Position != "")
	add("leaveDatabase", input.LeaveDatabase)
	add("undoes", input.Undoes != "")
	add("fromTrash", input.FromTrash)
	add("omitMissingProperties", input.OmitMissingProperties)
	return sent
}

// refuseDatabaseRowActionUnread refuses the request when it sent a field the
// action doesn't read, naming each; it answers nothing (false) otherwise.
func refuseDatabaseRowActionUnread(event *core.RequestEvent, action string, input databaseRowPageActionInput) (bool, error) {
	reads := slices.Sorted(slices.Values(append([]string{"requestId", "expectedAuthorityRevision"}, databaseRowActionReads[action]...)))
	unread := []apiErrorField{}
	for _, name := range databaseRowActionSent(input) {
		if !slices.Contains(reads, name) {
			unread = append(unread, apiErrorField{Name: name, Problem: apiErrorFieldUnknown, Allowed: reads})
		}
	}
	if len(unread) == 0 {
		return false, nil
	}
	apiErrorAbout(event, nil, unread...)
	return true, apiError(event, http.StatusBadRequest, errorCodeDatabaseRowPageInvalid, apiErrorWrongSentence(unread))
}

// A page's path that a database row's page takes as its row's route does
// (page_row_path_requests.go) reads some of its record's fields for such a
// page alone: the row's revision its copy beside it, its deletion for good and
// its move into another database check, and that move's preview and the
// values it may leave behind. Sent where the request goes the page's own way
// — for any other page, or for a row's page copied out of its database — such
// a field is read by nothing there, so it is refused, named, the same to a
// key as to a session (2026-12-10: a key was refused a row's own revision on
// the page's path as a field nothing reads, while a session's went through,
// and on another page a session's was taken without a word).

// rowPageOnlyField is one such field, and whether the request sent it.
type rowPageOnlyField struct {
	name string
	sent bool
}

// rowPageOnlyFields names, with why, the fields sent that only a database
// row's page reads on the page's path; where names that page: what the
// path does for a row's page that this request isn't.
func rowPageOnlyFields(where string, fields ...rowPageOnlyField) []apiErrorField {
	unread := []apiErrorField{}
	for _, field := range fields {
		if field.sent {
			unread = append(unread, apiErrorField{Name: field.name, Problem: "read only for " + where})
		}
	}
	return unread
}
