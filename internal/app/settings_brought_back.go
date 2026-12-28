package app

import (
	"bytes"
	"encoding/json"
	"errors"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A view or a button deleted and brought back — an undo — is written as who
// brings it back read it, without what is closed to them (settings_as_shown.go).
// That is put back as the page's versions kept it, so nobody's settings are
// lost by someone who doesn't see them taking them away for a moment.

// settingsBroughtBackEvents is how many of the page's latest versions are
// looked through for one deleted: an undo follows its deletion.
const settingsBroughtBackEvents = 50

// settingsBroughtBack are the settings of a view of a data source, or with
// none ("") a block's content, the page held last and doesn't hold now; nil
// for one its latest versions don't know.
func settingsBroughtBack(app core.App, pageID, dataSourceID, id string) (map[string]any, error) {
	events := []struct {
		VersionCursor int    `db:"version_cursor"`
		Payload       []byte `db:"payload"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT [[version_cursor]], [[payload]] FROM {{leafen_page_history_events}}
		WHERE [[page_id]] = {:pageId} AND [[kind]] IN ({:graph}, {:collaboration}, {:restore}, {:rewrite})
		ORDER BY [[version_cursor]] DESC LIMIT {:limit}
	`).Bind(dbx.Params{"pageId": pageID, "limit": settingsBroughtBackEvents, "graph": pageHistoryEventGraph,
		"collaboration": pageHistoryEventCollaboration, "restore": pageHistoryEventRestore, "rewrite": pageHistoryEventRewrite,
	}).All(&events); err != nil {
		return nil, err
	}
	named, gone := id, 0
	if dataSourceID != "" {
		named = dataSourceID
	}
	for _, event := range events {
		payload, err := unpackPageHistory(event.Payload)
		if err != nil {
			return nil, err
		}
		if !bytes.Contains(payload, []byte(named)) {
			continue
		}
		envelope, err := pageHistoryEventPayload(event.Payload)
		if err != nil {
			return nil, err
		}
		if dataSourceID != "" {
			state, changed := envelope.Databases[dataSourceID]
			if settings, held, err := viewSettingsIn(state, id); err != nil || held {
				return settings, err
			} else if changed {
				gone = event.VersionCursor
			}
			continue
		}
		for _, delta := range envelope.GraphDeltas {
			if delta.BlockID != id {
				continue
			}
			if !delta.Deleted {
				return settingsOf(delta.Content)
			}
			gone = event.VersionCursor
		}
	}
	if gone == 0 {
		return nil, nil
	}
	// It stood unchanged since before those versions.
	before, err := materializePageHistoryParts(app, pageID, gone-1, pageHistoryReplayStructure)
	if err != nil {
		if storageFailure(err) {
			return nil, err
		}
		return nil, nil
	}
	if dataSourceID != "" {
		state := before.Databases[dataSourceID]
		settings, _, err := viewSettingsIn(&state, id)
		return settings, err
	}
	metadata, err := structuralMetadata(before.Structural)
	return metadata[id].Content, err
}

func viewSettingsIn(state *pageHistoryDatabaseState, viewID string) (map[string]any, bool, error) {
	if state == nil {
		return nil, false, nil
	}
	for _, view := range state.Views {
		if view.ID == viewID {
			settings, err := settingsOf(view.Config)
			return settings, true, err
		}
	}
	return nil, false, nil
}

func settingsOf(raw json.RawMessage) (map[string]any, error) {
	settings := map[string]any{}
	if json.Unmarshal(raw, &settings) != nil {
		return nil, errors.New(errorCodePageHistoryFailed)
	}
	return settings, nil
}
