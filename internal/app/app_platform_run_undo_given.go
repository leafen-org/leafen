//go:build !leafen_noapps

package app

import (
	"encoding/json"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// What an app's undo is given of the run it takes back (docs/apps.md,
// "undo"): what the run ran with, what it answered, and the rows and pages it
// changed.

// What a run ran with and what it answered are each kept up to this long.
const appRunUndoInputBytes = 64 << 10

// appRunHasUndo is whether a run is of an action that declares an undo.
func appRunHasUndo(manifest appManifest, run appRun) bool {
	if run.Trigger != "action" && run.Trigger != "tool" && run.Trigger != appQueueAutomation {
		return false
	}
	action, found := appManifestActionByKey(manifest, run.Ref)
	return found && action.Undo != ""
}

// appRunUndoOutput keeps what a run answered for its undo, as JSON — a text
// answer as one string — or "" for one too long to keep.
func appRunUndoOutput(output []byte) string {
	if len(output) > 0 && !json.Valid(output) {
		output, _ = json.Marshal(string(output))
	}
	if len(output) > appRunUndoInputBytes {
		return ""
	}
	return string(output)
}

// appRunUndoInput keeps an action's input when the action declares an undo.
func appRunUndoInput(manifest appManifest, run appRun) string {
	if !appRunHasUndo(manifest, run) {
		return ""
	}
	call := struct {
		Input json.RawMessage `json:"input"`
	}{}
	if json.Unmarshal(run.Input, &call) != nil || len(call.Input) == 0 || len(call.Input) > appRunUndoInputBytes {
		return ""
	}
	return string(call.Input)
}

// input is the undo's call with what its run ran with, answered and changed.
// A run from before answers were kept has only what it ran with.
func (undoing *appRunUndoing) input(app core.App, call []byte) ([]byte, error) {
	whole := map[string]json.RawMessage{}
	given := map[string]json.RawMessage{}
	if err := json.Unmarshal(call, &whole); err != nil {
		return nil, err
	}
	if err := json.Unmarshal(whole["input"], &given); err != nil {
		return nil, err
	}
	for _, name := range []string{"output", "rows", "pages"} {
		delete(given, name)
	}
	if undoing.UndoInput != "" {
		given["input"] = json.RawMessage(undoing.UndoInput)
	}
	if undoing.Output != nil {
		if *undoing.Output != "" {
			given["output"] = json.RawMessage(*undoing.Output)
		}
		rows, pages, err := appRunChangedThings(app, undoing.storedAppRunHistory)
		if err != nil {
			return nil, err
		}
		given["rows"], given["pages"] = appJSON(rows), appJSON(pages)
	}
	whole["input"] = appJSON(given)
	return json.Marshal(whole)
}

func appJSON(value any) json.RawMessage {
	raw, _ := json.Marshal(value)
	return raw
}

// appRunChangedThings are what a run changed in Leafen, by ID, each in the
// order it first did: database rows, and the pages changed other than by
// their database's rows, one the run made among them.
func appRunChangedThings(app core.App, run storedAppRunHistory) (rows, pages []string, err error) {
	params := dbx.Params{}
	changes := []struct {
		PageID  string  `db:"page_id"`
		Source  string  `db:"source"`
		Kind    *string `db:"kind"`
		Payload []byte  `db:"payload"`
		Row     bool    `db:"is_row"`
	}{}
	if err := queryAll(app.DB().NewQuery(`SELECT [[version]].[[page_id]], [[version]].[[source]], [[event]].[[kind]], [[event]].[[payload]],
			EXISTS (SELECT 1 FROM {{leafen_database_rows}} AS [[row]] WHERE [[row]].[[id]] = [[version]].[[page_id]]) AS [[is_row]]
		FROM {{leafen_page_history_versions}} AS [[version]] LEFT JOIN {{leafen_page_history_events}} AS [[event]]
			ON [[event]].[[page_id]] = [[version]].[[page_id]] AND [[event]].[[version_cursor]] = [[version]].[[version_cursor]]
		WHERE `+appRunScopeOf(run, 0).where(params)+`
		ORDER BY [[version]].[[created_at]], [[version]].[[page_id]], [[version]].[[version_cursor]]`).Bind(params), &changes); err != nil {
		return nil, nil, err
	}
	rows, pages = []string{}, []string{}
	listed := map[string]bool{}
	add := func(list *[]string, id string) {
		if id != "" && !listed[id] {
			listed[id] = true
			*list = append(*list, id)
		}
	}
	for _, change := range changes {
		if change.Row {
			add(&rows, change.PageID)
			continue
		}
		if change.Kind == nil || *change.Kind != pageHistoryEventGraph {
			add(&pages, change.PageID)
			continue
		}
		envelope, err := pageHistoryEventPayload(change.Payload)
		if err != nil {
			return nil, nil, err
		}
		for _, row := range envelope.Rows {
			add(&rows, row.ID)
		}
		if len(envelope.Rows) == 0 || len(envelope.GraphDeltas) > 0 || len(envelope.TextDeltas) > 0 {
			add(&pages, change.PageID)
		}
	}
	return rows, pages, nil
}
