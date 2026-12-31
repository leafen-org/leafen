package app

import (
	"database/sql"
	"encoding/json"
	"fmt"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"leafen.org/leafen/internal/bringin"
)

// What is kept of an import that came in by a shut door: which pages came from
// outside, which an agent that reads one is told, and, for a Leafen file
// another server made that was imported by itself, the thing brought in that
// the window after it reads what is shut by (bring_in_routes.go) — the
// import's own ID names it. A part of what someone shared has one already.

// countBroughtShut is how much of a file came in shut, nil where its door was
// open.
func countBroughtShut(db *sql.DB) (map[bringin.HeldWhat]int, error) {
	tx, err := db.Begin()
	if err != nil {
		return nil, workspaceImportStorageErrorAt(err, "archive-gate-shut")
	}
	defer tx.Rollback()
	gate, settled, err := loadBroughtGate(tx)
	if err != nil || !settled || !gate.Shut {
		return nil, err
	}
	rows, err := tx.Query(`SELECT kind, json_group_array(json_extract(held_json, '$.what')) FROM brought_held GROUP BY sequence, kind`)
	if err != nil {
		return nil, workspaceImportStorageErrorAt(err, "archive-gate-shut")
	}
	defer rows.Close()
	// One that holds nothing of the kind is told from an open door by its zero.
	shut := map[bringin.HeldWhat]int{bringin.HeldFrame: 0}
	for rows.Next() {
		var kind, encoded string
		held := []bringin.HeldWhat{}
		if err := rows.Scan(&kind, &encoded); err != nil {
			return nil, workspaceImportStorageErrorAt(err, "archive-gate-shut")
		}
		if json.Unmarshal([]byte(encoded), &held) != nil {
			return nil, workspaceImportStateErrorAt("archive-gate-shut")
		}
		countShut(shut, kind, held)
	}
	return shut, rows.Err()
}

func broughtShutCount(payload workspaceImportJobPayload) int {
	count := 0
	for _, held := range payload.Shut {
		count += held
	}
	return count
}

// broughtShutWarning tells whoever asked through the API what a screen shows in
// a window of its own.
func broughtShutWarning(jobID string, shut int) string {
	if shut == 0 {
		return ""
	}
	return fmt.Sprintf("Another server made this file, so %d of the things in it that would send something outside, run by themselves or "+
		"open another site's screen are turned off: GET /bring-ins/%s/held lists them, and what they do once turned on.", shut, jobID)
}

func recordBroughtImport(app core.App, job storedJob, payload workspaceImportJobPayload, now int64) error {
	if payload.Shut == nil {
		return nil
	}
	if err := keepBroughtPages(app, job, payload); err != nil || payload.Part > 0 {
		return err
	}
	kind := bringin.KindWorkspace
	if payload.ArchivePlace != nil {
		kind = bringin.KindPage
	}
	part := bringin.Part{N: 1, Kind: kind, Version: 1, Title: payload.Title, Holds: bringin.Contents{Shut: payload.Shut}}
	about, err := json.Marshal(bringin.About{Title: payload.Title, Parts: []bringin.Part{part}})
	if err != nil {
		return err
	}
	brought, err := json.Marshal(bringin.Brought{
		N: 1, Kind: kind, Opens: workspacePath(app, job.WorkspaceID, "/"),
		Ref: broughtJSON(broughtPagesRef{Workspace: job.WorkspaceID, Pages: payload.RootPageIDs}),
	})
	if err != nil {
		return err
	}
	if _, err := app.DB().NewQuery(`INSERT INTO {{leafen_bring_ins}} ([[id]], [[owner]], [[job_id]], [[about_json]], [[state]], [[created]], [[updated]], [[ended]])
		VALUES ({:id}, {:owner}, {:job}, {:about}, 'done', {:created}, {:now}, {:now})`).Bind(dbx.Params{
		"id": payload.BringIn, "owner": job.Owner, "job": job.ID, "about": string(about), "created": job.Created, "now": now,
	}).Execute(); err != nil {
		return err
	}
	_, err = app.DB().NewQuery(`INSERT INTO {{leafen_bring_in_parts}} ([[bring_in]], [[n]], [[kind]], [[version]], [[state]], [[brought_json]])
		VALUES ({:id}, 1, {:kind}, 1, 'in', {:brought})`).Bind(dbx.Params{"id": payload.BringIn, "kind": kind, "brought": string(brought)}).Execute()
	return err
}

// keepBroughtPages keeps which pages an import brought from outside, its
// databases' pages with them.
func keepBroughtPages(app core.App, job storedJob, payload workspaceImportJobPayload) error {
	for after := ""; ; {
		window, err := workspaceArchiveBroughtPages(app, job, payload, after, workspaceImportStagedRecordsPerChunk)
		if err != nil || len(window) == 0 {
			return err
		}
		encoded, err := json.Marshal(window)
		if err != nil {
			return err
		}
		if _, err := app.DB().NewQuery(`INSERT OR REPLACE INTO {{leafen_brought_pages}} ([[page_id]], [[bring_in]])
			SELECT [[value]], {:bringIn} FROM json_each({:pages})`).Bind(dbx.Params{"bringIn": payload.BringIn, "pages": string(encoded)}).Execute(); err != nil {
			return err
		}
		after = window[len(window)-1]
	}
}
