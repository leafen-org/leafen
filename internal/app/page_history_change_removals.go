package app

import (
	"database/sql"
	"errors"

	"ganigeorgiev.com/pocketbase/dbx"
)

// A block a write removes has its text emptied by the same write, as a version
// of its own beside the removal's: the content graph empties it
// (applyContentGraphTextUpdates), and the page's editor in its collaborative
// text. That is no edit of the block's words, and the version's changes list
// the removal alone, as for a block deleted through the API.

// removedByWrite reports whether version, which changed the words of the block
// whose state there is span, is part of a write that removed the block.
func (reader pageHistoryChangeReader) removedByWrite(
	version storedPageHistoryVersion, blockID string, span pageHistoryChangeSpan,
) (bool, error) {
	// The state ends at the version before the one that changed the block next.
	next := int(span.ValidThrough.Int64) + 1
	if !span.ValidThrough.Valid || next <= version.VersionCursor || next-version.VersionCursor > pageHistoryWriteVersionsRead {
		return false, nil
	}
	if _, held, err := reader.spanAt(blockID, next); err != nil || held {
		return false, err
	}
	removal := storedPageHistoryVersion{}
	err := reader.app.DB().NewQuery(`
		SELECT [[id]],[[page_id]],[[version_cursor]],[[actor_id]],[[source]],[[created_at]],[[connection_name]],[[connection_id]]
		FROM {{leafen_page_history_versions}}
		WHERE [[page_id]]={:pageId} AND [[version_cursor]]={:cursor}
	`).Bind(dbx.Params{"pageId": reader.pageID, "cursor": next}).One(&removal)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return pageHistorySameWrite(version, removal), nil
}
