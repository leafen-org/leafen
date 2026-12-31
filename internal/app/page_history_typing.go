package app

import (
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/reearth/ygo/crdt"
)

// pageHistoryExtendWindow is how far back, in versions, a person's typing
// looks for their own version of the minute to go on in.
const pageHistoryExtendWindow = 32

// extendPageHistoryCollaborationVersion puts a person's typing into their own
// version of the clock minute rather than a version of its own, when it can:
// the history shows each minute by its last version (pageHistoryGroups.ts),
// and a version for every keystroke the realtime editor sent filled the
// history with versions, checkpoints and copies (2026-10-15: 100 people
// typing, 30,000 versions in four minutes, and changes older than a minute
// out of reverting's reach). Typing's updates of the page's text document
// merge and replay in any order, so the version takes the new one with its
// own. It goes on only in a version made the same minute through the same
// connection, with nothing but typing after it and no checkpoint, bookmark or
// restore's or revert's receipt at or after it (a checkpoint's replay would
// miss what it takes; a bookmark keeps its version exact; undoing a revert
// would undo the typing with the revert's own text), and never with a block
// change's own text.
func extendPageHistoryCollaborationVersion(
	app core.App, pageID, actorID string, update []byte, deltas []pageHistoryTextDelta,
) (storedPageHistoryVersion, bool, error) {
	now := time.Now().UTC().UnixMilli()
	connection := pageHistoryConnectionOf(app)
	version := storedPageHistoryVersion{}
	err := app.DB().NewQuery(`
		SELECT [[id]],[[page_id]],[[version_cursor]],[[actor_id]],[[source]],[[created_at]],[[connection_name]],[[connection_id]]
		FROM (
			SELECT * FROM {{leafen_page_history_versions}} INDEXED BY [[idx_leafen_page_history_versions_page_frontier]]
			WHERE [[page_id]]={:pageId} ORDER BY [[version_cursor]] DESC LIMIT {:window}
		)
		WHERE [[actor_id]]={:actorId}
		ORDER BY [[version_cursor]] DESC LIMIT 1
	`).Bind(dbx.Params{"pageId": pageID, "actorId": actorID, "window": pageHistoryExtendWindow}).One(&version)
	if errors.Is(err, sql.ErrNoRows) {
		return storedPageHistoryVersion{}, false, nil
	}
	if err != nil {
		return storedPageHistoryVersion{}, false, err
	}
	if version.Source != pageHistoryEventCollaboration || version.CreatedAt/60000 != now/60000 || pageHistoryBlockChangeText(app) ||
		version.ConnectionName != connection.Name || version.ConnectionID != connection.ID || !pageHistorySameAppRun(app, version.ID, connection) {
		return storedPageHistoryVersion{}, false, nil
	}
	var held int
	if err := app.DB().NewQuery(`
		SELECT EXISTS(SELECT 1 FROM {{leafen_page_history_versions}}
			WHERE [[page_id]]={:pageId} AND [[version_cursor]]>{:cursor} AND [[source]]!={:collaboration})
		OR EXISTS(SELECT 1 FROM {{leafen_page_history_checkpoints}}
			WHERE [[page_id]]={:pageId} AND [[version_cursor]]>={:cursor})
		OR EXISTS(SELECT 1 FROM {{leafen_page_history_bookmarks}} [[bookmark]]
			JOIN {{leafen_page_history_versions}} [[marked]] ON [[marked]].[[id]]=[[bookmark]].[[version_id]]
			WHERE [[bookmark]].[[page_id]]={:pageId} AND [[marked]].[[version_cursor]]>={:cursor})
		OR EXISTS(SELECT 1 FROM {{leafen_page_history_restore_receipts}}
			WHERE [[page_id]]={:pageId} AND [[revision]]>={:cursor})
	`).Bind(dbx.Params{
		"pageId": pageID, "cursor": version.VersionCursor, "collaboration": pageHistoryEventCollaboration,
	}).Row(&held); err != nil || held != 0 {
		return storedPageHistoryVersion{}, false, err
	}
	var stored []byte
	if err := app.DB().NewQuery(`
		SELECT [[payload]] FROM {{leafen_page_history_events}} WHERE [[page_id]]={:pageId} AND [[version_cursor]]={:cursor}
	`).Bind(dbx.Params{"pageId": pageID, "cursor": version.VersionCursor}).Row(&stored); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return storedPageHistoryVersion{}, false, nil
		}
		return storedPageHistoryVersion{}, false, err
	}
	envelope, err := pageHistoryEventPayload(stored)
	if err != nil {
		return storedPageHistoryVersion{}, false, err
	}
	merged, err := crdt.MergeUpdatesV1(envelope.Update, update)
	if err != nil {
		return storedPageHistoryVersion{}, false, nil
	}
	envelope.Format, envelope.Update = 1, merged
	for _, delta := range deltas {
		if !slices.ContainsFunc(envelope.TextDeltas, func(known pageHistoryTextDelta) bool { return known.BlockID == delta.BlockID }) {
			envelope.TextDeltas = append(envelope.TextDeltas, pageHistoryTextDelta{BlockID: delta.BlockID})
		}
	}
	payload, err := json.Marshal(envelope)
	if err != nil {
		return storedPageHistoryVersion{}, false, err
	}
	if _, err := app.DB().NewQuery(`
		UPDATE {{leafen_page_history_events}} SET [[payload]]={:payload},[[created_at]]={:now}
		WHERE [[page_id]]={:pageId} AND [[version_cursor]]={:cursor}
	`).Bind(dbx.Params{"payload": packPageHistory(payload), "now": now, "pageId": pageID, "cursor": version.VersionCursor}).Execute(); err != nil {
		return storedPageHistoryVersion{}, false, err
	}
	if _, err := app.DB().NewQuery(`
		UPDATE {{leafen_page_history_versions}} SET [[created_at]]={:now}
		WHERE [[page_id]]={:pageId} AND [[version_cursor]]={:cursor}
	`).Bind(dbx.Params{"now": now, "pageId": pageID, "cursor": version.VersionCursor}).Execute(); err != nil {
		return storedPageHistoryVersion{}, false, err
	}
	version.CreatedAt = now
	// A snapshot already made of it or a later version shows less than it
	// now holds: made again when asked.
	if _, err := app.DB().NewQuery(`
		DELETE FROM {{leafen_page_history_snapshot_jobs}} WHERE [[page_id]]={:pageId} AND [[version_cursor]]>={:cursor}
	`).Bind(dbx.Params{"pageId": pageID, "cursor": version.VersionCursor}).Execute(); err != nil {
		return storedPageHistoryVersion{}, false, err
	}
	// What else a new version does: the activity (one a minute for a person's
	// edits of a page) and the webhooks hear of the change.
	page, err := app.FindRecordById(pagesCollection, pageID)
	if err != nil {
		return storedPageHistoryVersion{}, false, err
	}
	single, err := json.Marshal(pageHistoryEventEnvelope{Format: 1, Update: update, TextDeltas: deltas})
	if err != nil {
		return storedPageHistoryVersion{}, false, err
	}
	if err := recordWorkspacePageHistoryActivity(app, page, version, single); err != nil {
		return storedPageHistoryVersion{}, false, err
	}
	recordPageHistoryWebhookEvent(app, page, version, single)
	return version, true, nil
}
