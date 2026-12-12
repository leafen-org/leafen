package app

import (
	"encoding/json"
	"strings"
)

// A Leafen workspace read as a migration's source — a tool's bundle, or a
// Leafen file moved into a workspace that has pages (notion_bundle_sources.go)
// — gives a Notion person it keeps by name by the ID it keeps them by,
// notion-user:<their Notion ID> (notion_imported_people.go). They are that
// Notion person: the migration knows people by their Notion ID, keeps one
// matched to no member as notion-user:<their Notion ID> and pairs them as
// the workspace paired them before, so pages moved from Notion and then
// through a Leafen file bring the same people again (2026-12-09: each came
// as a new nameless person, notion-user:notion-user:<ID>). The source is
// still asked about them by the ID it gave them (askedID). A person a
// workspace move from another Leafen server didn't pair is one it keeps by
// name too, by their stand-in, leafen-user:<their ID>
// (workspace_import_archive_people.go): someone else than the person moving
// the bundle, kept by name here as the source kept them, and asked about by
// that ID (2026-12-11: through a Leafen file into a workspace with pages,
// such a person came with no name, taken for the bundle's own people).

// UnmarshalJSON reads a user as the source gives them, a Notion person a
// Leafen source keeps by name by their Notion ID.
func (user *notionProviderUser) UnmarshalJSON(data []byte) error {
	type given notionProviderUser
	read := given{}
	if err := json.Unmarshal(data, &read); err != nil {
		return err
	}
	*user = notionProviderUser(read)
	if id := notionProviderPersonID(strings.TrimSpace(user.ID)); id != strings.TrimSpace(user.ID) {
		user.asked, user.ID = strings.TrimSpace(user.ID), id
	}
	return nil
}

// askedID is the ID the source is asked about the user by: the one it gave.
func (user notionProviderUser) askedID() string {
	if user.asked != "" {
		return user.asked
	}
	return strings.TrimSpace(user.ID)
}

// notionProviderPersonID is the Notion ID of the person a source gave this
// ID: a Notion person a Leafen source keeps by name by theirs; any other ID
// as it is.
func notionProviderPersonID(given string) string {
	id, kept := strings.CutPrefix(given, importedPeopleSourcePrefix)
	if canonical := canonicalNotionID(id); kept {
		if _, isUUID := normalizeNotionUUIDRequest(canonical); isUUID {
			return canonical
		}
	}
	return given
}

// notionProviderKeptPerson reports whether a source gave this ID to a person
// it keeps by name: a Notion person by theirs, or a move's stand-in.
func notionProviderKeptPerson(given string) bool {
	return notionProviderPersonID(given) != given || notionMigrationStandIn(given)
}

// A migration keeps a person it matches to no member by one ID wherever it
// names them — their values and mentions, who made and last changed what,
// their name, a view's filter and a mapping made since: a Notion person by
// notion-user:<their Notion ID> (notion_imported_people.go), and a stand-in
// a Leafen source keeps by their own, leafen-user:<their ID>, with the name
// and email it keeps for them (workspace_move_history_people.go). So a
// Leafen file brought into a workspace with pages names the stand-in its
// workspace kept, one person wherever the workspace keeps them already, and
// pairs once with their account (2026-12-11: they came as
// notion-user:leafen-user:<ID>, a second person beside the stand-in, with
// no email to suggest their account by).

// notionMigrationStandIn reports whether a source's person is a stand-in.
func notionMigrationStandIn(personID string) bool {
	personID = strings.TrimSpace(personID)
	return strings.HasPrefix(personID, workspaceImportPersonPrefix) && validImportedPeopleSourceID(personID)
}

// notionMigrationKeptID is the ID a migration keeps a person by.
func notionMigrationKeptID(personID string) string {
	if notionMigrationStandIn(personID) {
		return strings.TrimSpace(personID)
	}
	return importedPeopleSourcePrefix + canonicalNotionID(personID)
}

// notionMigrationKeptPersonID is the person a migration keeps by keptID, as
// its plan names them; false for an ID it keeps no one by.
func notionMigrationKeptPersonID(keptID string) (string, bool) {
	if notionMigrationStandIn(keptID) {
		return strings.TrimSpace(keptID), true
	}
	id, kept := strings.CutPrefix(keptID, importedPeopleSourcePrefix)
	return canonicalNotionID(id), kept
}
