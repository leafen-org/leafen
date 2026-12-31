package app

import (
	"database/sql"
	"encoding/json"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
)

func appendWorkspaceImportArchiveComments(
	w *workspaceImportArchiveChunkWriter,
	db *sql.DB,
) error {
	rows, err := db.Query(`
		SELECT value_json FROM entities WHERE kind = ? ORDER BY sequence
	`, workspaceExportItemComment)
	if err != nil {
		return workspaceImportStorageError(err)
	}
	defer rows.Close()
	for rows.Next() {
		var encoded string
		if rows.Scan(&encoded) != nil {
			return workspaceImportInputError()
		}
		item, err := workspaceImportArchiveCommentItem(db, encoded)
		if err != nil {
			return err
		}
		if err := w.append(item); err != nil {
			return err
		}
	}
	if err := rows.Err(); err != nil {
		return workspaceImportStorageError(err)
	}
	return nil
}

func workspaceImportArchiveCommentItem(
	db *sql.DB,
	encoded string,
) (workspaceImportStagedItem, error) {
	value := archiveCommentValue{}
	if json.Unmarshal([]byte(encoded), &value) != nil {
		return workspaceImportStagedItem{}, workspaceImportInputError()
	}
	waits, err := workspaceImportArchiveCommentWaits(db, value)
	if err != nil {
		return workspaceImportStagedItem{}, err
	}
	id, err := workspaceImportArchiveReference(db, value.ID, workspaceExportItemComment)
	if err != nil {
		return workspaceImportStagedItem{}, err
	}
	pageID, err := workspaceImportArchiveHostReference(db, value.PageID)
	if err != nil {
		return workspaceImportStagedItem{}, err
	}
	targetKind := value.TargetKind
	if targetKind == "" {
		targetKind = commentTargetPage
	}
	targetID := value.TargetID
	if targetID == "" && targetKind == commentTargetPage {
		targetID = value.PageID
	}
	switch targetKind {
	case commentTargetPage:
		targetID, err = workspaceImportArchiveReference(db, targetID, workspaceExportItemPage)
	case commentTargetDatabaseRow:
		targetID, err = workspaceImportArchiveReference(db, targetID, workspaceExportItemRow)
	default:
		return workspaceImportStagedItem{}, workspaceImportInputError()
	}
	if err != nil {
		return workspaceImportStagedItem{}, err
	}
	place := workspaceImportArchiveCommentPlace{db: db, sourcePageID: value.PageID, pageID: pageID, row: targetKind == commentTargetDatabaseRow, away: waits != ""}
	blockID, err := place.block(value.BlockID)
	if err != nil {
		return workspaceImportStagedItem{}, err
	}
	if waits != "" {
		blockID = waits
	}
	parentID := ""
	if value.ParentID != "" {
		parentID, err = workspaceImportArchiveReference(db, value.ParentID, workspaceExportItemComment)
		if err != nil {
			return workspaceImportStagedItem{}, err
		}
	}
	body, err := place.body(value.Body)
	if err != nil {
		return workspaceImportStagedItem{}, err
	}
	// A moved workspace's comments keep their authors and reactions where
	// the people were paired (workspace_import_archive_people.go). One by a
	// person not paired is the importing person's, as another tool's is, and
	// opens with the name the move brings for them (2026-12-02: such a
	// comment read as written by the person who moved the workspace, its
	// writer named nowhere) — or with "알 수 없는 사용자" where nothing names
	// them (workspace_import_archive_writers.go).
	// One its workspace kept by name a move brings again, by that name
	// (workspace_move_kept_people.go), which the comment opens with already.
	writer, err := workspaceImportArchiveKeptOr(db, value.KeptAuthorID, value.AuthorID)
	if err != nil {
		return workspaceImportStagedItem{}, err
	}
	person, standIn, known, err := workspaceImportArchiveWriter(db, writer)
	if err != nil {
		return workspaceImportStagedItem{}, err
	}
	authorID, keptAuthor := "", ""
	if known && standIn == nil {
		authorID = person
	} else if known {
		// Kept so that matching them to a member later makes it theirs.
		keptAuthor = person
	}
	author := strings.TrimSpace(value.Author)
	if author == "" && standIn != nil && !workspaceImportKeptPerson(writer) {
		author, _ = standIn["displayName"].(string)
		if author == "" && workspaceImportArchiveConnectionWrote(value.Body) {
			// It reads by the name its connection wrote it by.
			keptAuthor = importedCommentAuthorByName
		} else if author == "" {
			if author, err = workspaceImportArchiveUnknownWriter(db); err != nil {
				return workspaceImportStagedItem{}, err
			}
		}
	}
	if author != "" {
		if body, err = withCommentAuthorLine(body, author, value.CreatedAt, workspaceImportArchiveClock(db)); err != nil {
			return workspaceImportStagedItem{}, err
		}
	}
	if keptAuthor == "" && (author != "" || value.KeptAuthorID == importedCommentAuthorByName) {
		keptAuthor = importedCommentAuthorByName
	}
	if err := workspaceImportArchiveReactions(db, value.Reactions); err != nil {
		return workspaceImportStagedItem{}, err
	}
	return workspaceImportStagedItem{
		PageID: pageID,
		Comment: &workspaceImportStagedComment{
			ID: id, PageID: pageID, TargetKind: targetKind, TargetID: targetID,
			BlockID: blockID, ParentID: parentID,
			Body: body, Resolved: value.Resolved,
			CreatedAt: value.CreatedAt, EditedAt: value.EditedAt,
			Reactions: value.Reactions, ThreadState: value.ThreadState,
			AuthorID: authorID, KeptAuthor: keptAuthor, Waits: waits != "",
		},
	}, nil
}

// workspaceImportArchiveCommentPlace names what a comment was left on as the
// import does: a block, the blocks its words run on into, a value's property.
// A comment stays when its block is deleted, or gone from the page as an
// earlier version was restored, and the file has no line of that block: the
// comment comes with its place gone, as it stood. Refused as naming nothing,
// one such comment refused the whole file, and the whole move of a workspace.
type workspaceImportArchiveCommentPlace struct {
	db                   *sql.DB
	sourcePageID, pageID string
	row                  bool
	// away says its block is on another page (workspaceImportArchiveCommentWaits).
	away bool
}

func (place workspaceImportArchiveCommentPlace) block(sourceID string) (string, error) {
	if place.away {
		return place.named(sourceID, workspaceExportItemBlock, workspaceExportItemRowPageBlock, workspaceExportItemBlockTrash)
	}
	if place.row {
		return place.named(sourceID, workspaceExportItemRowPageBlock)
	}
	return place.named(sourceID, workspaceExportItemBlock, workspaceExportItemBlockTrash)
}

// named is a part's ID here, or for one the file has no line of the ID it
// had, when the import keeps IDs — a version that brings the block back
// brings the comment's place back too — else one nothing here has, the same
// for each comment of the page on it.
func (place workspaceImportArchiveCommentPlace) named(sourceID string, kinds ...string) (string, error) {
	if sourceID == "" {
		return "", nil
	}
	target, err := workspaceImportArchiveHeldReference(place.db, kinds, sourceID)
	if err != nil || target != sourceID || place.sourcePageID == place.pageID {
		return target, err
	}
	return uuid.NewSHA1(uuid.NameSpaceOID, []byte("workspace-import-archive\x00gone\x00"+place.pageID+"\x00"+sourceID)).String(), nil
}

// body is a comment's body with what it names named here.
func (place workspaceImportArchiveCommentPlace) body(raw json.RawMessage) (json.RawMessage, error) {
	parts := map[string]json.RawMessage{}
	if json.Unmarshal(raw, &parts) != nil {
		return rewriteWorkspaceImportArchiveJSON(place.db, raw)
	}
	places := map[string]any{}
	if quoted, found := parts["quoteBlocks"]; found {
		blocks := []commentQuoteBlock{}
		if json.Unmarshal(quoted, &blocks) != nil {
			return nil, workspaceImportInvalid("a comment's quoteBlocks isn't a list of blocks")
		}
		for index := range blocks {
			var err error
			if blocks[index].BlockID, err = place.block(blocks[index].BlockID); err != nil {
				return nil, err
			}
		}
		places["quoteBlocks"] = blocks
	}
	if property, found := parts["propertyId"]; found {
		sourceID := ""
		if json.Unmarshal(property, &sourceID) != nil {
			return nil, workspaceImportInvalid("a comment's propertyId isn't a property's ID")
		}
		target, err := place.named(sourceID, workspaceExportItemProperty)
		if err != nil {
			return nil, err
		}
		places["propertyId"] = target
	}
	if len(places) == 0 {
		return rewriteWorkspaceImportArchiveJSON(place.db, raw)
	}
	for key := range places {
		delete(parts, key)
	}
	rest, err := json.Marshal(parts)
	if err != nil {
		return nil, workspaceImportInputError()
	}
	if rest, err = rewriteWorkspaceImportArchiveJSON(place.db, rest); err != nil {
		return nil, err
	}
	parts = map[string]json.RawMessage{}
	if json.Unmarshal(rest, &parts) != nil {
		return nil, workspaceImportInputError()
	}
	for key, value := range places {
		if parts[key], err = json.Marshal(value); err != nil {
			return nil, workspaceImportInputError()
		}
	}
	encoded, err := json.Marshal(parts)
	if err != nil {
		return nil, workspaceImportInputError()
	}
	return encoded, nil
}

// withCommentAuthorLine opens a comment another tool's person wrote with
// their name and when, as a moved Notion comment opens.
func withCommentAuthorLine(body json.RawMessage, author, written string, location *time.Location) (json.RawMessage, error) {
	if utf8.RuneCountInString(author) > 255 {
		return nil, workspaceImportInvalid("a comment's author is longer than 255 characters")
	}
	fields := map[string]json.RawMessage{}
	if json.Unmarshal(body, &fields) != nil {
		return nil, workspaceImportInvalid("a comment's body isn't an object")
	}
	runs := []json.RawMessage{}
	if rich, found := fields["rich"]; found && json.Unmarshal(rich, &runs) != nil {
		return nil, workspaceImportInvalid("a comment's rich isn't a list of runs")
	}
	line, err := json.Marshal(map[string]string{"text": commentAuthorLine(author, written, location) + "\n"})
	if err != nil {
		return nil, err
	}
	if fields["rich"], err = json.Marshal(append([]json.RawMessage{line}, runs...)); err != nil {
		return nil, err
	}
	return json.Marshal(fields)
}
