package app

import (
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"leafen.org/leafen/internal/bringin"
)

// What the door took out of a file (pages_bring_in_gate.go), on its way to
// where it is kept: named as things are named here once every line is in, gone
// through by the organization's rules with the rest, and written in turns as
// the pages are.

// broughtHeldKind is the kind of the lines the door makes of what it took out.
// No file has a line of it: a kind a bundle doesn't hold refuses the bundle.
const broughtHeldKind = "heldThing"

// broughtHeldLine is a thing taken out, with the line it was in.
type broughtHeldLine struct {
	broughtHeld
	LineKind string `json:"lineKind"`
	LineID   string `json:"lineId"`
	PageKind string `json:"pageKind"`
}

// workspaceImportStagedHeld is a thing taken out, named as things are here.
type workspaceImportStagedHeld struct {
	ID      string            `json:"id"`
	What    bringin.HeldWhat  `json:"what"`
	State   bringin.HeldState `json:"state"`
	Value   json.RawMessage   `json:"value"`
	To      []string          `json:"to,omitempty"`
	Digest  string            `json:"digest"`
	Name    string            `json:"name,omitempty"`
	BlockID string            `json:"blockId,omitempty"`
	Field   string            `json:"field,omitempty"`
}

// lineBroughtHeld puts what the door took out after the file's own lines, once
// they are all in, and gives how many there are.
func lineBroughtHeld(tx *sql.Tx) (int, error) {
	if _, settled, err := loadBroughtGate(tx); err != nil || !settled {
		return 0, err
	}
	rows, err := tx.Query(`SELECT kind, source_id, page_kind, page_id, held_json FROM brought_held ORDER BY sequence, id`)
	if err != nil {
		return 0, workspaceImportStorageErrorAt(err, "archive-gate-lines")
	}
	defer rows.Close()
	type madeLine struct{ id, pageID, encoded string }
	lines := []madeLine{}
	for rows.Next() {
		line, pageID, encoded := broughtHeldLine{}, "", ""
		if err := rows.Scan(&line.LineKind, &line.LineID, &line.PageKind, &pageID, &encoded); err != nil {
			return 0, workspaceImportStorageErrorAt(err, "archive-gate-lines")
		}
		if json.Unmarshal([]byte(encoded), &line.broughtHeld) != nil {
			return 0, workspaceImportStateErrorAt("archive-gate-lines")
		}
		whole, err := json.Marshal(line)
		if err != nil {
			return 0, workspaceImportStateErrorAt("archive-gate-lines")
		}
		lines = append(lines, madeLine{line.ID, pageID, string(whole)})
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return 0, workspaceImportStorageErrorAt(err, "archive-gate-lines")
	}
	var next int64
	if err := tx.QueryRow(`SELECT COALESCE(MAX(sequence), -1) + 1 FROM entities`).Scan(&next); err != nil {
		return 0, workspaceImportStorageErrorAt(err, "archive-gate-lines")
	}
	for index, line := range lines {
		if _, err := tx.Exec(`INSERT INTO entities (sequence, kind, source_id, page_id, parent_id, position, value_json) VALUES (?, ?, ?, ?, '', '', ?)`,
			next+int64(index), broughtHeldKind, line.id, line.pageID, line.encoded); err != nil {
			return 0, workspaceImportStorageErrorAt(err, "archive-gate-lines")
		}
	}
	return len(lines), nil
}

// countBroughtLines counts a file's lines again as they came in: the door lets
// some by.
func countBroughtLines(tx *sql.Tx, counts map[string]int) error {
	if gate, settled, err := loadBroughtGate(tx); err != nil || !settled || !gate.Shut {
		return err
	}
	for kind := range counts {
		var came int
		if err := tx.QueryRow(`SELECT COUNT(*) FROM entities WHERE kind = ?`, kind).Scan(&came); err != nil {
			return workspaceImportStorageErrorAt(err, "archive-gate-count")
		}
		counts[kind] = came
	}
	return nil
}

// workspaceImportArchiveHeldItem names a thing taken out as things are named
// here: what its steps work on, the page it opens at and where it goes back.
func workspaceImportArchiveHeldItem(db *sql.DB, pageSourceID, encoded string) (workspaceImportStagedItem, error) {
	line := broughtHeldLine{}
	if json.Unmarshal([]byte(encoded), &line) != nil {
		return workspaceImportStagedItem{}, workspaceImportStateErrorAt("archive-held-line")
	}
	brought, err := withoutFilesUnbrought(line.Value)
	if err != nil {
		return workspaceImportStagedItem{}, workspaceImportStateErrorAt("archive-held-value")
	}
	value := any(nil)
	if json.Unmarshal(brought, &value) != nil {
		return workspaceImportStagedItem{}, workspaceImportStateErrorAt("archive-held-value")
	}
	rewritten, err := rewriteWorkspaceImportArchiveNode(db, "", value, false, true)
	if err != nil {
		return workspaceImportStagedItem{}, err
	}
	named, err := json.Marshal(rewritten)
	if err != nil {
		return workspaceImportStagedItem{}, workspaceImportStateErrorAt("archive-held-value")
	}
	held := &workspaceImportStagedHeld{
		ID: line.ID, What: line.What, State: bringin.HeldShut, Value: named, To: line.To, Name: line.Name,
	}
	if line.Blank {
		held.State = bringin.HeldBlank
	}
	pageID := ""
	if pageSourceID != "" {
		if line.PageKind == workspaceExportItemRow || line.PageKind == workspaceExportItemTemplate {
			pageID, err = workspaceImportArchiveRowPageReference(db, pageSourceID)
		} else {
			pageID, err = workspaceImportArchiveHostReference(db, pageSourceID)
		}
		if err != nil {
			return workspaceImportStagedItem{}, err
		}
	}
	if line.Block != "" {
		if held.BlockID, err = workspaceImportArchiveOptionalLiveOrTrashBlockReference(db, line.Block); err != nil {
			return workspaceImportStagedItem{}, err
		}
	}
	if err := line.field(db, held); err != nil {
		return workspaceImportStagedItem{}, err
	}
	held.Digest = heldDigest(line.What, named)
	if line.Record == heldFieldHTML {
		held.Digest = heldHTMLDigest(line.Path)
	}
	return workspaceImportStagedItem{PageID: pageID, Held: held}, nil
}

// field says where a thing goes back once it is opened, by what it is of, its
// name here, and the way within it (heldFieldPlaceOf).
func (line broughtHeldLine) field(db *sql.DB, held *workspaceImportStagedHeld) error {
	named := func(kinds ...string) (string, error) {
		for _, kind := range kinds {
			if id, err := workspaceImportArchiveReference(db, line.RecordID, kind); workspaceImportRefusal(err) == nil {
				return id, err
			}
		}
		// What it was in isn't in the file, or has no name of its own: it is kept
		// all the same, and goes back nowhere.
		return "", nil
	}
	var err error
	switch line.Record {
	case "":
	case heldFieldHTML:
		held.Field = heldFieldHTML
	case "page":
		held.Field = "page." + line.Path
	case "text", "block":
		held.BlockID, err = workspaceImportArchiveOptionalLiveOrTrashBlockReference(db, line.RecordID)
		held.Field = line.Record + "." + line.Path
	case "row":
		var property string
		property, err = named(workspaceExportItemProperty)
		held.Field = "row." + property
	case "step":
		// A button property's or an automation's: its steps name it.
		held.BlockID, err = named(workspaceExportItemProperty, workspaceExportItemDatabaseAutomation)
	case workspaceExportItemView:
		held.BlockID, err = named(line.Record)
		held.Field = "view." + strings.TrimPrefix(line.Path, "config.")
	case workspaceExportItemDataSource:
		held.BlockID, err = named(line.Record)
		held.Field = "source." + line.Path
	default:
		held.BlockID, err = named(line.Record)
		held.Field = line.Record + "." + line.Path
	}
	return err
}

// applyWorkspaceArchiveHeld keeps what the door took out where nothing reads it
// until it is opened. Kept twice, as a turn done over would, it is kept once.
func (r *durableJobRunner) applyWorkspaceArchiveHeld(
	job storedJob, payload workspaceImportJobPayload, chunk workspaceImportStagedChunk, nextOffset int64,
) error {
	return r.applyWorkspaceArchiveItems(job, payload, chunk, nextOffset, func(
		txApp core.App, current storedJob, authorization workspaceAuthorization, items []workspaceImportStagedItem,
	) error {
		for _, item := range items {
			if item.Held == nil || payload.BringIn == "" {
				return workspaceImportStateErrorAt("archive-held-item")
			}
			if _, err := keepHeldThing(txApp, heldThing{
				ID: item.Held.ID, BringIn: broughtHeldIn(payload), WorkspaceID: authorization.WorkspaceID, What: item.Held.What,
				Value: item.Held.Value, To: item.Held.To, Digest: item.Held.Digest, Name: item.Held.Name,
				PageID: item.PageID, BlockID: item.Held.BlockID, Field: item.Held.Field, State: item.Held.State,
			}); err != nil {
				return workspaceImportFailureAt(err, "archive-held-insert")
			}
		}
		return nil
	})
}

// dropBroughtHeld takes away what an import that came to nothing kept shut.
func dropBroughtHeld(app core.App, payload workspaceImportJobPayload, workspaceID string) error {
	if payload.BringIn == "" {
		return nil
	}
	_, err := app.DB().NewQuery(`DELETE FROM {{leafen_held_things}} WHERE [[bring_in]] = {:bringIn} AND [[workspace_id]] = {:workspace}`).
		Bind(dbx.Params{"bringIn": broughtHeldIn(payload), "workspace": workspaceID}).Execute()
	return err
}

// broughtHeldIn is the part an import's held things came with: the one of a
// file imported by itself is its first.
func broughtHeldIn(payload workspaceImportJobPayload) string {
	return heldBringIn(payload.BringIn, max(payload.Part, 1))
}

// normalizeBroughtAutomationRule checks an automation's trigger and steps as
// making one does, all but the steps kept shut: those are read once they are
// opened, and keep their places.
func normalizeBroughtAutomationRule(
	trigger databaseAutomationTrigger, actions json.RawMessage, now time.Time,
) (normalizedDatabaseAutomationDefinition, error) {
	document := map[string]json.RawMessage{}
	steps, shut, open := []json.RawMessage{}, map[int]json.RawMessage{}, []json.RawMessage{}
	if json.Unmarshal(actions, &document) != nil || json.Unmarshal(document["actions"], &steps) != nil {
		return normalizeDatabaseAutomationRule(trigger, actions, now)
	}
	for index, raw := range steps {
		step := struct {
			ID   string `json:"id"`
			Type string `json:"type"`
			Held string `json:"held"`
		}{}
		if json.Unmarshal(raw, &step) != nil || step.Held == "" {
			open = append(open, raw)
			continue
		}
		if !boundedAutomationString(step.ID, interactiveAutomationMaxIdentifierRunes) || !boundedAutomationString(step.Type, interactiveAutomationMaxIdentifierRunes) {
			return normalizedDatabaseAutomationDefinition{}, errInteractiveAutomationInvalid
		}
		shut[index] = broughtJSON(step)
	}
	if len(shut) == 0 {
		return normalizeDatabaseAutomationRule(trigger, actions, now)
	}
	if len(open) == 0 {
		// None but steps kept shut: the trigger is checked beside one that does nothing outside.
		open = append(open, json.RawMessage(`{"id":"-","type":"define_variables","variables":[{"name":"-","value":{"kind":"execution_time"}}]}`))
	}
	document["actions"] = broughtJSON(open)
	normalized, err := normalizeDatabaseAutomationRule(trigger, broughtJSON(document), now)
	if err != nil {
		return normalized, err
	}
	written := map[string]json.RawMessage{}
	read := []json.RawMessage{}
	if json.Unmarshal([]byte(normalized.ActionJSON), &written) != nil || json.Unmarshal(written["actions"], &read) != nil {
		return normalizedDatabaseAutomationDefinition{}, errInteractiveAutomationInvalid
	}
	placed := make([]json.RawMessage, 0, len(steps))
	for index := range steps {
		if kept, there := shut[index]; there {
			placed = append(placed, kept)
			continue
		}
		placed, read = append(placed, read[0]), read[1:]
	}
	written["actions"] = broughtJSON(placed)
	normalized.ActionJSON = string(broughtJSON(written))
	return normalized, nil
}
