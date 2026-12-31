package app

import (
	"database/sql"
	"encoding/json"
	"errors"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A block copy or page duplication may take a database without its content:
// its properties, views and settings come along but its rows (with their
// page bodies and dependencies) do not. The choice rides in the job payload.

func durableJobOptionsPayload(withoutContent bool) string {
	if withoutContent {
		return `{"withoutContent":true}`
	}
	return "{}"
}

// durableJobWithoutContent reports whether the job copies databases without
// their rows.
func durableJobWithoutContent(app core.App, jobID string) (bool, error) {
	raw := ""
	err := app.DB().NewQuery(`SELECT [[payload_json]] FROM {{leafen_jobs}} WHERE [[id]]={:id}`).
		Bind(dbx.Params{"id": jobID}).Row(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	payload := struct {
		WithoutContent bool `json:"withoutContent"`
	}{}
	_ = json.Unmarshal([]byte(raw), &payload)
	return payload.WithoutContent, nil
}

// pageDuplicationPayload is a page duplication's job payload: whether it
// leaves database rows behind, the placeholder its copy's block replaces and
// whether that copy is named as a duplicate (pageDuplicationNumbered), the
// copies made beside it (page_duplication_beside.go), the database it goes
// into (page_duplication_into_database.go), and
// the connection its call came through, which its writes name
// (durable_job_connection.go).
func pageDuplicationPayload(input pageDuplicationInput, placeholderID string, numbered, quietMentions bool, connection pageHistoryConnection) string {
	payload := withJobConnection(connection, map[string]any{})
	if quietMentions {
		payload["quietMentions"] = true
	}
	if len(input.BesideCopyJobIDs) > 0 {
		payload["besideCopyJobIds"] = input.BesideCopyJobIDs
	}
	if input.ToPrivatePages {
		payload["toPrivatePages"] = true
	}
	if input.WithoutContent {
		payload["withoutContent"] = true
	}
	if placeholderID != "" {
		payload["copyPlaceholderId"] = placeholderID
		payload["copyNumbered"] = numbered
	}
	if input.DestinationTeamspaceID != "" {
		payload["destinationTeamspaceId"] = input.DestinationTeamspaceID
	}
	if input.DestinationDataSourceID != "" {
		payload["destinationDataSourceId"], payload["destinationPosition"] = input.DestinationDataSourceID, input.DestinationPosition
	}
	encoded, _ := json.Marshal(payload)
	return string(encoded)
}

// pageDuplicationQuietMentions says whether the copy's mentions tell nobody,
// as a connection's copy's don't; one made in the app does.
func pageDuplicationQuietMentions(app core.App, jobID string) (bool, error) {
	raw := ""
	if err := app.DB().NewQuery(`SELECT [[payload_json]] FROM {{leafen_jobs}} WHERE [[id]]={:id}`).
		Bind(dbx.Params{"id": jobID}).Row(&raw); err != nil {
		return false, err
	}
	payload := struct {
		Quiet bool `json:"quietMentions"`
	}{}
	_ = json.Unmarshal([]byte(raw), &payload)
	return payload.Quiet, nil
}

// pageDuplicationPlaceholder is the block a page duplication's copy takes
// the place of, if any.
func pageDuplicationPlaceholder(app core.App, jobID string) (string, error) {
	raw := ""
	err := app.DB().NewQuery(`SELECT [[payload_json]] FROM {{leafen_jobs}} WHERE [[id]]={:id}`).
		Bind(dbx.Params{"id": jobID}).Row(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	payload := struct {
		Placeholder string `json:"copyPlaceholderId"`
	}{}
	_ = json.Unmarshal([]byte(raw), &payload)
	return payload.Placeholder, nil
}

// pageDuplicationPlaceholderNumbered is the block a page duplication's copy
// takes the place of, if any, and whether its copy is named as a duplicate,
// nil for one admitted before its payload said.
func pageDuplicationPlaceholderNumbered(app core.App, jobID string) (string, *bool, error) {
	raw := ""
	if err := app.DB().NewQuery(`SELECT [[payload_json]] FROM {{leafen_jobs}} WHERE [[id]]={:id}`).
		Bind(dbx.Params{"id": jobID}).Row(&raw); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return "", nil, err
	}
	payload := struct {
		Placeholder string `json:"copyPlaceholderId"`
		Numbered    *bool  `json:"copyNumbered"`
	}{}
	_ = json.Unmarshal([]byte(raw), &payload)
	return payload.Placeholder, payload.Numbered, nil
}

// databaseCopyKindCopied reports whether a copy that leaves rows behind still
// takes entities of this kind.
func databaseCopyKindCopied(kind string, withoutContent bool) bool {
	return !withoutContent || kind != "row" && kind != "dependency_edge"
}
