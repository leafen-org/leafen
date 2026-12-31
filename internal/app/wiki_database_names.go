package app

import (
	"database/sql"
	"encoding/json"
	"errors"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A new wiki's database takes the names its maker's request sends, in the
// web's language, or else the names the server gives it in its maker's
// language. A conversion keeps the names in its job until it makes the
// database; a job without them names the database in English.

// wikiDatabaseJobPayload is what a wiki change keeps until it completes: a
// conversion the names of the database it makes, or the database it takes
// back (wiki_database_back.go); an undo the restore it was started for
// (page_history_restore_wiki.go), or that it is no one's act
// (wiki_database_lost.go).
type wikiDatabaseJobPayload struct {
	jobConnection
	Names   *wikiDatabaseNames    `json:"names,omitempty"`
	Back    *wikiDatabaseBack     `json:"back,omitempty"`
	Restore *pageHistoryAfterWiki `json:"restore,omitempty"`
	// LeafenOwn marks a change Leafen makes on its own.
	LeafenOwn bool `json:"leafenOwn,omitzero"`
}

// completeWikiDatabaseNames trims the names a request sends and takes the
// default for any it leaves empty; a name longer than a property's or view's
// name may be is refused.
func completeWikiDatabaseNames(names *wikiDatabaseNames, defaults wikiDatabaseNames) (wikiDatabaseNames, error) {
	complete := defaults
	if names == nil {
		return complete, nil
	}
	for _, field := range []struct {
		name, value string
		complete    *string
	}{
		{"page", names.Page, &complete.Page}, {"owner", names.Owner, &complete.Owner}, {"tags", names.Tags, &complete.Tags},
		{"verification", names.Verification, &complete.Verification}, {"lastEditedTime", names.LastEditedTime, &complete.LastEditedTime},
		{"allPages", names.AllPages, &complete.AllPages}, {"pagesIOwn", names.PagesIOwn, &complete.PagesIOwn},
		{"parentItem", names.ParentItem, &complete.ParentItem}, {"subItems", names.SubItems, &complete.SubItems},
	} {
		value := strings.TrimSpace(field.value)
		if count := len([]rune(value)); count > maxGraphIdentifierLength {
			return wikiDatabaseNames{}, wikiRefused("names.%s is %d characters, over %d", field.name, count, maxGraphIdentifierLength)
		}
		if value != "" {
			*field.complete = value
		}
	}
	return complete, nil
}

// loadWikiDatabaseJobPayload reads what a wiki change keeps, nothing for one
// that keeps none.
func loadWikiDatabaseJobPayload(app core.App, jobID string) (wikiDatabaseJobPayload, error) {
	payload, stored := wikiDatabaseJobPayload{}, ""
	err := app.DB().NewQuery(`
		SELECT [[payload_json]] FROM {{leafen_jobs}} WHERE [[id]] = {:jobId} AND [[kind]] = {:kind}
	`).Bind(dbx.Params{"jobId": jobID, "kind": wikiMutationJobKind}).Row(&stored)
	if errors.Is(err, sql.ErrNoRows) {
		return payload, nil
	}
	if err != nil {
		return payload, err
	}
	if json.Unmarshal([]byte(stored), &payload) != nil {
		return wikiDatabaseJobPayload{}, nil
	}
	return payload, nil
}

// saveWikiDatabaseJobPayload keeps what a wiki change still to be done goes
// on with.
func saveWikiDatabaseJobPayload(app core.App, jobID string, payload wikiDatabaseJobPayload) error {
	encoded, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	_, err = app.DB().NewQuery(`
		UPDATE {{leafen_jobs}} SET [[payload_json]] = {:payload} WHERE [[id]] = {:jobId} AND [[status]] = 'queued'
	`).Bind(dbx.Params{"payload": string(encoded), "jobId": jobID}).Execute()
	return err
}

// loadWikiDatabaseNames reads the names a conversion job keeps for its
// database.
func loadWikiDatabaseNames(app core.App, jobID string) (wikiDatabaseNames, error) {
	payload, err := loadWikiDatabaseJobPayload(app, jobID)
	if err != nil {
		return wikiDatabaseNames{}, err
	}
	return completeWikiDatabaseNames(payload.Names, generatedNamesIn(accountLanguageEn).Wiki)
}
