package app

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
)

// An archive's blocks come back in two rounds: each page's blocks first
// stand at its top, then each takes its parent and goes after the sibling
// before it. The second round is applied fifty blocks at a time, so it goes
// parent by parent, each parent's blocks in their order: the sibling a block
// goes after has its own place already, wherever a turn or a change ends. An
// archive lists a database page's blocks by their IDs, and by that list a
// block could come before its sibling (2026-12-22: under a parent the import
// stopped, the sibling not being there yet; at a page's top it came in with
// its lines in another order and said nothing).
//
// The databases holding their own source take their places first, before the
// blocks around them have theirs: each goes after the database before it
// under its parent, or first, and the other blocks then go in between.

// workspaceImportArchiveBlockPlace is where a pass that places blocks has
// come to: a block's page or database page, its parent and its place there.
type workspaceImportArchiveBlockPlace struct {
	HostID   string `json:"hostId"`
	ParentID string `json:"parentId"`
	Position string `json:"position"`
	SourceID string `json:"sourceId"`
}

// workspaceImportArchivePlacingPass reports a pass that puts blocks under
// their parents in their order.
func workspaceImportArchivePlacingPass(pass workspaceImportArchiveTransformPass) bool {
	if pass.kind != workspaceExportItemBlock && pass.kind != workspaceExportItemRowPageBlock {
		return false
	}
	base, _, valid := workspaceImportArchiveBlockMode(pass.mode)
	return valid && base == "full"
}

// workspaceImportArchiveBlockHost is the column holding a block's page, or
// its database page for a database page's block, and the index its blocks are
// read in their order by.
func workspaceImportArchiveBlockHost(kind string) (column, index string) {
	if kind == workspaceExportItemRowPageBlock {
		return `json_extract(value_json, '$.rowId')`, "entities_row_block_order"
	}
	return "page_id", "entities_block_order"
}

// queryWorkspaceImportArchivePlacedBlocks reads a placing pass's blocks after
// a place, nil for its start, in the order they take their places, with the
// place the last one leaves the pass at. The rest of the page it stopped in
// and the pages after it are read apart, so that each read begins right at
// the place.
func queryWorkspaceImportArchivePlacedBlocks(
	db *sql.DB, pass workspaceImportArchiveTransformPass, after *workspaceImportArchiveBlockPlace, limit int,
) ([]workspaceImportArchiveTransformRow, []workspaceImportArchiveBlockPlace, error) {
	filter, err := workspaceImportArchivePassFilter(pass)
	if err != nil {
		return nil, nil, err
	}
	host, index := workspaceImportArchiveBlockHost(pass.kind)
	found, places := []workspaceImportArchiveTransformRow{}, []workspaceImportArchiveBlockPlace{}
	read := func(condition string, args ...any) error {
		rows, err := db.Query(fmt.Sprintf(`
			SELECT sequence, source_id, page_id, value_json, %[1]s, parent_id, position
			FROM entities INDEXED BY %[2]s
			WHERE kind = ? AND %[3]s %[4]s
			ORDER BY %[1]s, parent_id, position, source_id LIMIT ?
		`, host, index, condition, filter), append(append([]any{pass.kind}, args...), limit-len(found))...)
		if err != nil {
			return workspaceImportStorageErrorAt(err, "archive-transform-read")
		}
		defer rows.Close()
		for rows.Next() {
			row, place := workspaceImportArchiveTransformRow{}, workspaceImportArchiveBlockPlace{}
			if rows.Scan(&row.sequence, &row.sourceID, &row.pageID, &row.encoded,
				&place.HostID, &place.ParentID, &place.Position) != nil {
				return workspaceImportInputError()
			}
			place.SourceID = row.sourceID
			found, places = append(found, row), append(places, place)
		}
		if err := rows.Err(); err != nil {
			return workspaceImportStorageErrorAt(err, "archive-transform-read")
		}
		return nil
	}
	if after == nil {
		err = read("TRUE")
		return found, places, err
	}
	err = read(host+` = ? AND (parent_id, position, source_id) > (?, ?, ?)`,
		after.HostID, after.ParentID, after.Position, after.SourceID)
	if err == nil && len(found) < limit {
		err = read(host+` > ?`, after.HostID)
	}
	return found, places, err
}

// workspaceImportArchiveBlockBefore is the sibling a block goes after when it
// takes its place, "" for its parent's start: the one before it, or for a
// database holding its own source the database of that kind before it.
func workspaceImportArchiveBlockBefore(
	db *sql.DB, kind, mode string, place workspaceImportArchiveBlockPlace,
) (string, error) {
	among := ""
	if _, sourceOnly, _ := workspaceImportArchiveBlockMode(mode); sourceOnly {
		among = ` AND (` + workspaceImportArchiveSourcePredicate + `)`
	}
	host, index := workspaceImportArchiveBlockHost(kind)
	var before string
	err := db.QueryRow(strings.Join([]string{`
		SELECT source_id FROM entities INDEXED BY `, index, `
		WHERE kind = ? AND `, host, ` = ? AND parent_id = ? AND (position, source_id) < (?, ?)`, among, `
		ORDER BY position DESC, source_id DESC LIMIT 1
	`}, ""), kind, place.HostID, place.ParentID, place.Position, place.SourceID).Scan(&before)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", workspaceImportStorageError(err)
	}
	return before, nil
}
