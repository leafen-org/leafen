package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// loadDatabaseRowPageGraphValues are a row's cells as they are kept, with
// their spans: what goes out to a person goes as they read it
// (rowGraphValuesAsRead).
func loadDatabaseRowPageGraphValues(
	app core.App,
	authority databaseRowPageAuthority,
) (map[string]graphRowValue, error) {
	stored, err := loadGraphRowValues(
		app, authority.OwnerID, authority.ContainerPageID, []string{authority.RowID},
	)
	if err != nil {
		return nil, err
	}
	values := make(map[string]graphRowValue, len(stored))
	for _, value := range stored {
		raw := json.RawMessage(value.Value)
		if !json.Valid(raw) {
			return nil, fmt.Errorf("invalid row page value: %s", value.PropertyID)
		}
		values[value.PropertyID] = graphRowValue{Type: value.Type, Value: raw, Spans: databaseStoredSpans(value.Spans)}
	}
	return values, nil
}

func loadDatabaseRowPageWindowInTransaction(
	app core.App, principalID string, rowID string, rawCursor string, limit int, firstBlock bool,
) (databaseRowPageSnapshot, error) {
	return loadDatabaseRowPageWindowInTransactionFor(context.Background(), app, principalID, rowID, rawCursor, limit, databaseRowPageBodyRead(firstBlock))
}

// loadDatabaseRowPageWindowInTransactionFor is the row page window for the
// reader whose own request ctx carries, its untitled rows named in its
// language; body names a card's read instead (databaseRowPageCardReads).
func loadDatabaseRowPageWindowInTransactionFor(
	ctx context.Context,
	app core.App,
	principalID string,
	rowID string,
	rawCursor string,
	limit int,
	body string,
) (databaseRowPageSnapshot, error) {
	// A page of a data source in the trash reads as a page in the trash.
	authority, sourceInTrash, err := authorizeDatabaseRowPageRead(app, principalID, rowID)
	if err != nil {
		return databaseRowPageSnapshot{}, err
	}
	cursor, err := decodeDatabaseRowPageCursor(rawCursor, principalID, rowID, limit)
	if err != nil {
		return databaseRowPageSnapshot{}, err
	}
	var containerRevision int
	if err := app.DB().NewQuery(`
		SELECT COALESCE(MAX([[cursor]]), 0)
		FROM {{leafen_graph_mutations}}
		WHERE [[owner]]={:ownerId} AND [[page_id]]={:pageId}
	`).Bind(dbx.Params{
		"ownerId": authority.OwnerID, "pageId": authority.ContainerPageID,
	}).Row(&containerRevision); err != nil {
		return databaseRowPageSnapshot{}, err
	}
	// A change to the row, its body or its database between windows doesn't
	// start the read over, as the content graph's doesn't
	// (contentGraphCollection.ts): the window after it reads the page as it
	// is then, after the cursor's block, and says the revisions it read, so
	// its reader keeps the first window's and finds itself behind. Whether
	// the reader may still read the row is asked again above, window by window
	// (2026-11-14: a row page of 161 blocks, opened while another person
	// renamed a row of its database every 60 ms, failed six reads in a row
	// and closed).

	// A template's values are its own, which its window reads with its metadata.
	values := json.RawMessage(`{}`)
	if !authority.Template {
		if values, err = loadDatabaseRowPageValues(app, authority); err != nil {
			return databaseRowPageSnapshot{}, err
		}
	}
	var window []storedDatabaseRowPageBodyBlock
	if card := databaseRowPageCardReads[body]; card != nil {
		window, err = card(app, rowID)
	} else {
		window, err = loadDatabaseRowPageBodyWindow(app, authority.OwnerID, rowID, cursor.After, limit)
	}
	if err != nil {
		return databaseRowPageSnapshot{}, err
	}
	hasMore := body == "" && len(window) > limit
	if hasMore {
		window = window[:limit]
	}
	// The body's text lives in its page's document; the read carries it
	// where the row page's readers look for it.
	textDocument, err := loadRowPageTextDocument(app, rowID)
	if err != nil {
		return databaseRowPageSnapshot{}, err
	}
	blocks := make([]databaseRowPageBodyBlockWire, 0, len(window))
	for _, stored := range window {
		fields := map[string]any{}
		if err := json.Unmarshal([]byte(stored.Content), &fields); err != nil {
			return databaseRowPageSnapshot{}, fmt.Errorf("invalid row page block content: %s", stored.ID)
		}
		// A divider's are none of its words (graphBlockWordless).
		if spans, plain := rowPageBlockText(textDocument, stored.ID); len(spans) > 0 && !graphBlockWordless(stored.Type) {
			fields["notionRichTextSpans"], fields["text"] = spans, plain
		}
		content, err := json.Marshal(fields)
		if err != nil {
			return databaseRowPageSnapshot{}, err
		}
		var parentID *string
		if stored.ParentID != "" {
			value := stored.ParentID
			parentID = &value
		}
		blocks = append(blocks, databaseRowPageBodyBlockWire{
			ID: stored.ID, ParentID: parentID, Position: stored.Position,
			Type: stored.Type, Content: content,
		})
	}
	var nextCursor *string
	if hasMore && len(window) > 0 {
		last := window[len(window)-1]
		encoded, err := encodeDatabaseRowPageCursor(databaseRowPageCursor{
			PrincipalID: principalID, RowID: rowID,
			ContainerSnapshotRevision: containerRevision,
			AuthorityRevision:         authority.AuthorityRevision,
			BodySnapshotRevision:      authority.BodySnapshotRevision,
			After:                     databaseRowPageBlockPlace{ParentID: last.ParentID, Position: last.Position, ID: last.ID},
			Limit:                     limit,
		})
		if err != nil {
			return databaseRowPageSnapshot{}, err
		}
		nextCursor = &encoded
	}
	var favoriteCount int
	if err := app.DB().NewQuery(`
		SELECT COUNT(*) FROM {{leafen_page_favorites}}
		WHERE [[page_id]]={:rowId} AND [[principal_id]]={:principalId} AND [[favorite]]=1
	`).Bind(dbx.Params{"rowId": rowID, "principalId": principalID}).Row(&favoriteCount); err != nil {
		return databaseRowPageSnapshot{}, err
	}
	var subitemParentID *string
	if authority.SubitemParentID != "" {
		value := authority.SubitemParentID
		subitemParentID = &value
	}
	properties, err := loadDatabaseRowPagePropertyWires(app, authority)
	if err != nil {
		return databaseRowPageSnapshot{}, err
	}
	if err := markDatabaseRowPageProperties(app, authority.DataSourceID, properties); err != nil {
		return databaseRowPageSnapshot{}, err
	}
	role, err := databaseRowPageAccessRole(app, principalID, authority)
	if err != nil {
		return databaseRowPageSnapshot{}, err
	}
	if sourceInTrash {
		// The page holding its database answers for it (database_source_trash_rows.go).
		container, err := authorizePageBody(app, principalID, authority.ContainerPageID, permissionWorkspaceRead)
		if err != nil {
			return databaseRowPageSnapshot{}, err
		}
		role = container.AccessRole
	}
	lock, err := databaseRowPageLockStateFor(app, authority, principalID)
	if err != nil {
		return databaseRowPageSnapshot{}, err
	}
	databaseWritable, databaseLocked, databaseHeld, err := databaseRowPageDatabaseWritable(app, principalID, authority)
	if err != nil {
		return databaseRowPageSnapshot{}, err
	}
	holderLocked, err := databaseRowPageHolderLockedFor(app, principalID, authority)
	if err != nil {
		return databaseRowPageSnapshot{}, err
	}
	taskRoles, err := loadDatabaseTaskRoles(app, authority.DataSourceID)
	if err != nil {
		return databaseRowPageSnapshot{}, err
	}
	// A row is called after its database's default template; a template is not.
	untitledName := ""
	if !authority.Template {
		if untitledName, err = databaseUntitledRowNameFor(ctx, app, principalID, authority.DataSourceID); err != nil {
			return databaseRowPageSnapshot{}, err
		}
	}
	snapshot := databaseRowPageSnapshot{
		SnapshotIdentity: databaseRowPageSnapshotIdentity(
			rowID, containerRevision, authority.AuthorityRevision, authority.BodySnapshotRevision,
		),
		ContainerSnapshotRevision: containerRevision,
		BodySnapshotRevision:      authority.BodySnapshotRevision,
		Row: databaseRowPageRowWire{
			ID: rowID, ContainerPageID: authority.ContainerPageID,
			DataSourceID: authority.DataSourceID, SubitemParentID: subitemParentID,
			HoldsSubitems: !sourceInTrash && databaseRowHoldsSubitems(authority),
			Position:      authority.Position, Values: values,
			Icon: authority.Icon, IconType: authority.IconType,
			Cover: authority.Cover, CoverPosition: authority.CoverPosition, Favorite: favoriteCount == 1,
			Font: databaseRowPageFont(authority.Font), SmallText: authority.SmallText, FullWidth: authority.FullWidth,
			TableOfContentsDisplay: normalizedPageTableOfContentsDisplay(&authority.TableOfContentsDisplay),
			Locked:                 lock.Locked, UnlockedForMe: lock.UnlockedForMe, UnlockedAt: lock.UnlockedAt, LockedBy: authority.LockedBy,
			ArchivedAt: authority.ArchivedAt, ArchivedBy: authority.ArchivedBy,
			TrashedAt: databaseRowTrashTime(authority.TrashedAt), TrashedBy: authority.TrashedBy, SourceInTrash: sourceInTrash,
			CreatedAt: databaseRowPageTime(authority.CreatedAt), CreatedBy: authority.CreatedBy,
			UpdatedAt: databaseRowPageTime(authority.UpdatedAt), LastEditedBy: authority.LastEditedBy,
			AuthorityRevision: authority.AuthorityRevision,
		},
		Body: blocks, NextCursor: nextCursor, HasMore: hasMore,
		Properties: properties, AccessRole: pageAccessRoleName(role), WorkspaceID: authority.WorkspaceID,
		DatabaseWritable: databaseWritable, DatabaseLocked: databaseLocked, DatabaseStructureLocked: databaseHeld, HolderLocked: holderLocked, Template: authority.Template, TaskDatabase: taskRoles.Enabled,
		UntitledName: untitledName,
	}
	// An item in the trash says whether its reader may bring it back, as its
	// trash list does (page_trash_restore_access.go); one of a data source in
	// the trash, or a template, comes back by its own way.
	if authority.TrashedAt != 0 && !sourceInTrash && !authority.Template {
		if snapshot.RestoreClosed, err = databaseRowRestoreClosedTo(app, principalID, rowID, databaseWritable || databaseLocked); err != nil {
			return databaseRowPageSnapshot{}, err
		}
	}
	if authority.TrashedAt != 0 {
		if snapshot.DeleteClosed, err = databaseRowDeletionForGoodClosedTo(withAccessMemo(app), principalID, rowID,
			authority.ContainerPageID, authority.Template, sourceInTrash); err != nil {
			return databaseRowPageSnapshot{}, err
		}
	}
	// Read alone while a move stuck on its way back holds it or its database, or blocks on their way, it says so
	// (undo_hold_reading.go, block_move_reading.go).
	if role <= pageAccessRoleView {
		if busy := pageBusyForMember(app, principalID, rowID); holdOpenToRead(app, busy) {
			snapshot.HeldBack = busy
		}
	}
	// A People row's page is its person's profile, which the app opens in its place.
	if snapshot.Person, err = peopleRowPersonOf(app, authority.DataSourceID, rowID); err != nil {
		return databaseRowPageSnapshot{}, err
	}
	// What the database's property access rules keep from this reader, and
	// whether they may change them, as from the database.
	if err := redactDatabaseRowPage(app, principalID, &snapshot); err != nil {
		return databaseRowPageSnapshot{}, err
	}
	if snapshot.ManageAccess, err = propertyAccessManager(app, principalID, authority.DataSourceID, nil); err != nil {
		return databaseRowPageSnapshot{}, err
	}
	if snapshot.Wiki, err = databaseRowPageWiki(app, rowID, authority.DataSourceID, snapshot.Properties); err != nil {
		return databaseRowPageSnapshot{}, err
	}
	// The rows its relations name, with their values for its rollups and
	// formulas (database_row_page_related.go); a card's read, which shows
	// none of them, reads none (a row related to 3,000 rows took some 0.2 s
	// more on each card's read for them).
	if body != "" {
		return snapshot, nil
	}
	if err := giveDatabaseRowPageRelated(ctx, app, principalID, authority.OwnerID, &snapshot); err != nil {
		return databaseRowPageSnapshot{}, err
	}
	return snapshot, nil
}

// databaseRowPageTime is a database page's time as its database's rows
// carry it, to the millisecond, or empty when it has none.
func databaseRowPageTime(value int64) string {
	if value == 0 {
		return ""
	}
	return time.UnixMilli(value).UTC().Format("2006-01-02T15:04:05.000Z")
}

func loadDatabaseRowPageValues(
	app core.App,
	authority databaseRowPageAuthority,
) (json.RawMessage, error) {
	stored, err := loadGraphRowValues(
		app, authority.OwnerID, authority.ContainerPageID, []string{authority.RowID},
	)
	if err != nil {
		return nil, err
	}
	if stored, err = graphRowValuesShown(app, stored); err != nil {
		return nil, err
	}
	values := make(map[string]map[string]any, len(stored))
	for _, value := range stored {
		var decoded any
		if err := json.Unmarshal([]byte(value.Value), &decoded); err != nil {
			return nil, err
		}
		cell := map[string]any{"type": value.Type, "value": decoded}
		if spans := databaseStoredSpans(value.Spans); len(spans) > 0 {
			cell["spans"] = spans
		}
		values[value.PropertyID] = cell
	}
	return json.Marshal(values)
}

// loadDatabaseRowPageBodyWindow reads a window of a row page's body in the
// order of its blocks' parents, places and IDs, after the block a cursor
// names (the body's start for none), compared as the three they are and never
// as one joined text, whose order isn't the blocks'.
func loadDatabaseRowPageBodyWindow(
	app core.App,
	ownerID string,
	rowID string,
	after databaseRowPageBlockPlace,
	limit int,
) ([]storedDatabaseRowPageBodyBlock, error) {
	params := dbx.Params{"ownerId": ownerID, "rowId": rowID, "limit": limit + 1}
	from := ""
	if after.ID != "" {
		from = `AND ([[parent_id]], [[position]], [[id]]) > ({:afterParentId}, {:afterPosition}, {:afterId})`
		params["afterParentId"], params["afterPosition"], params["afterId"] = after.ParentID, after.Position, after.ID
	}
	blocks := []storedDatabaseRowPageBodyBlock{}
	err := app.DB().NewQuery(`
		SELECT [[id]], [[parent_id]], [[position]], [[type]], [[content]]
		FROM {{leafen_blocks}} INDEXED BY [[idx_leafen_blocks_page_order]]
		WHERE [[owner]]={:ownerId} AND [[page_id]]={:rowId} ` + from + `
		ORDER BY [[parent_id]], [[position]], [[id]]
		LIMIT {:limit}
	`).Bind(params).All(&blocks)
	return blocks, err
}

// loadDatabaseRowPageFirstBlock reads a body's first block and the first block
// inside it: a card's "페이지 콘텐츠" draws the one, or a callout's words,
// which are its first line (cardPreviewLine in the web app).
func loadDatabaseRowPageFirstBlock(app core.App, rowID string) ([]storedDatabaseRowPageBodyBlock, error) {
	blocks := []storedDatabaseRowPageBodyBlock{}
	for parentID := ""; len(blocks) < 2; parentID = blocks[len(blocks)-1].ID {
		var block storedDatabaseRowPageBodyBlock
		err := app.DB().NewQuery(`
			SELECT [[id]], [[parent_id]], [[position]], [[type]], [[content]]
			FROM {{leafen_blocks}}
			WHERE [[page_id]]={:rowId} AND [[parent_id]]={:parentId}
			ORDER BY [[position]], [[id]]
			LIMIT 1
		`).Bind(dbx.Params{"rowId": rowID, "parentId": parentID}).One(&block)
		if errors.Is(err, sql.ErrNoRows) {
			break
		}
		if err != nil {
			return nil, err
		}
		blocks = append(blocks, block)
	}
	return blocks, nil
}
