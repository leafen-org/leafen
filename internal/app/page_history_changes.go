package app

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"reflect"
	"sort"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A version entry's changes one by one, as "버전의 모든 변경 사항 보기" lists
// them: a block edited, added or deleted, moved
// or turned into another type, the page's name and its other fields, and its
// databases, newest first. Edits one person made to one thing in a row are
// one change, at the latest of them.

const (
	pageHistoryChangeEdited         = "edited"
	pageHistoryChangeMoved          = "moved"
	pageHistoryChangeTypeChanged    = "typeChanged"
	pageHistoryChangeRenamed        = "renamed"
	pageHistoryChangePageEdited     = "pageEdited"
	pageHistoryChangeDatabaseEdited = "databaseEdited"
)

type pageHistoryChangeSpan struct {
	ValidFrom    int           `db:"valid_from"`
	ValidThrough sql.NullInt64 `db:"valid_through"`
	AfterID      string        `db:"after_id"`
	ParentID     string        `db:"parent_id"`
	Type         string        `db:"type"`
	Content      string        `db:"content"`
}

// holds reports whether the span is a block's state at a version.
func (span pageHistoryChangeSpan) holds(version int) bool {
	return span.ValidFrom <= version && (!span.ValidThrough.Valid || int(span.ValidThrough.Int64) >= version)
}

func listPageHistoryChanges(event *core.RequestEvent) error {
	user, ok := authenticatedUser(event)
	if !ok {
		return apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	pageID := strings.TrimSpace(event.Request.PathValue("pageId"))
	versionID := strings.TrimSpace(event.Request.PathValue("versionId"))
	sinceID := strings.TrimSpace(event.Request.URL.Query().Get("since"))
	if sinceID == "" {
		sinceID = versionID
	}
	limit, err := parsePageHistoryLimit(event.Request.URL.Query().Get("limit"), pageHistoryChangePageSize)
	if err != nil || pageID == "" || versionID == "" {
		return refusePageHistoryQuery(event, "Check the page history query.", err)
	}
	response := pageHistoryChangesResponse{}
	err = runReadSnapshot(event.Request.Context(), event.App, func(txApp core.App) error {
		if _, err := authorizePageHistoryContents(txApp, user.Id, pageID); err != nil {
			return err
		}
		version, err := loadPageHistoryVersion(txApp, pageID, versionID)
		if err != nil {
			return pageHistoryChangesVersionError(err)
		}
		since, err := loadPageHistoryVersion(txApp, pageID, sinceID)
		if err != nil {
			return pageHistoryChangesVersionError(err)
		}
		start, err := pageHistoryStartCursor(txApp, pageID)
		if err != nil {
			return err
		}
		if since.VersionCursor < start {
			return errPageHistoryVersionMissing
		}
		if since.VersionCursor > version.VersionCursor {
			return refuse(errPageHistoryCursorInvalid, "since is the version itself or one before it, and %.80q is after it", sinceID)
		}
		cursor, err := decodePageHistoryCursor(
			event.Request.URL.Query().Get("cursor"), "changes", user.Id, pageID, versionID, limit,
		)
		if err != nil {
			return err
		}
		through := version.VersionCursor
		if cursor.SnapshotFrontier != 0 {
			if cursor.SinceID != sinceID || cursor.SnapshotFrontier != version.VersionCursor ||
				cursor.VersionCursor >= version.VersionCursor || cursor.VersionCursor < since.VersionCursor {
				return errPageHistoryCursorInvalid
			}
			through = cursor.VersionCursor
		}
		// Each page of changes reads the changes of at most limit versions.
		low := max(since.VersionCursor, through-limit+1, 1)
		changes, err := pageHistoryChangesBetween(txApp, pageID, start, low, through, pageHistoryAsksComments(event))
		if err != nil {
			return err
		}
		// Changes that reach the history's first version list the page's making.
		if since.VersionCursor == 0 && low <= 1 {
			if changes, err = withPageHistoryMaking(txApp, pageID, since, changes); err != nil {
				return err
			}
		}
		// A maker's run of edits to one thing reads as its latest, as the
		// history panel lists it; coalesce=false keeps every change, for
		// get-version-changes' first edits and contributors.
		if event.Request.URL.Query().Get("coalesce") != "false" {
			changes = coalescePageHistoryChanges(changes)
		}
		actorIDs := make([]string, 0, len(changes))
		for _, change := range changes {
			actorIDs = append(actorIDs, change.ActorID)
		}
		profiles, err := pageHistoryActorProfiles(txApp, actorIDs)
		if err != nil {
			return err
		}
		if changes, err = redactPageHistoryChanges(txApp, user.Id, changes); err != nil {
			return err
		}
		// What names a page closed to this reader (content_graph_reader_mentions.go).
		historyChangesAsRead(txApp, user.Id, changes)
		// What each change's words read as, for a preview coloring them by
		// maker (page_history_change_words.go).
		if event.Request.URL.Query().Get("words") == "true" {
			if err := fillPageHistoryChangeWords(txApp, user.Id, pageID, start, low, through, since.VersionCursor, version.VersionCursor, changes); err != nil {
				return err
			}
		}
		response = pageHistoryChangesResponse{
			PageID: pageID, VersionID: versionID, SinceID: sinceID,
			Changes: changes, ActorProfiles: profiles,
		}
		if low-1 >= max(since.VersionCursor, 1) {
			next, err := encodePageHistoryCursor(pageHistoryCursor{
				Kind: "changes", PrincipalID: user.Id, PageID: pageID, VersionID: versionID, SinceID: sinceID,
				SnapshotFrontier: version.VersionCursor, VersionCursor: low - 1, Limit: limit,
			})
			if err != nil {
				return err
			}
			response.NextCursor, response.HasMore = &next, true
		}
		return nil
	})
	return writePageHistoryResult(event, response, err, "changes")
}

func pageHistoryChangesVersionError(err error) error {
	if pageHistoryVersionMissing(err) {
		return errPageHistoryVersionMissing
	}
	return err
}

// pageHistoryChangesBetween lists the changes of a page's versions from low
// through through, newest first, its history starting at start. A version
// that only marked words with a discussion lists it with the page's comments
// alone (pageHistoryListedChange), though the page's state it leaves is the
// one the next version changes.
func pageHistoryChangesBetween(app core.App, pageID string, start, low, through int, comments bool) ([]pageHistoryChangeWire, error) {
	if low > through {
		return []pageHistoryChangeWire{}, nil
	}
	// Each by its maker as the history names them (page_history_kept_actors.go).
	versions, err := pageHistoryVersionsBetween(app, pageID, low, through)
	if err != nil {
		return nil, err
	}
	events, err := loadPageHistoryEvents(app, pageID, low-1, through)
	if err != nil {
		return nil, err
	}
	byCursor := make(map[int]storedPageHistoryEvent, len(events))
	for _, event := range events {
		byCursor[event.VersionCursor] = event
	}
	page, err := readPageHistorySnapshotPageState(app, pageID, max(low-1, start))
	if err != nil {
		return nil, err
	}
	reader := pageHistoryChangeReader{app: app, pageID: pageID, spans: map[string]pageHistoryChangeSpan{}}
	// The databases' states before a version: read where a version first
	// changes one, then carried from version to version.
	var databases map[string]pageHistoryDatabaseState
	databasesBefore := func(version int) (map[string]pageHistoryDatabaseState, error) {
		if databases == nil {
			state, err := materializePageHistoryVersion(app, pageID, max(version-1, start))
			if err != nil {
				return nil, err
			}
			databases = state.Databases
			if databases == nil {
				databases = map[string]pageHistoryDatabaseState{}
			}
		}
		return databases, nil
	}
	changes := []pageHistoryChangeWire{}
	for _, version := range versions {
		event, found := byCursor[version.VersionCursor]
		if !found {
			continue
		}
		add := func(change pageHistoryChangeWire) {
			change, listed := pageHistoryListedChange(version, change, comments)
			if !listed {
				return
			}
			change.VersionID, change.ActorID, change.CreatedAt = version.ID, version.ActorID, version.CreatedAt
			change.ConnectionName, change.ConnectionKind = version.ConnectionName, pageHistoryConnectionKind(version.ConnectionID)
			changes = append(changes, change)
		}
		switch event.Kind {
		case pageHistoryEventGraph:
			envelope, err := pageHistoryEventPayload(event.Payload)
			if err != nil {
				return nil, err
			}
			if envelope.GraphDeltas, err = reader.withoutWikiLinkSwaps(envelope.GraphDeltas, version.VersionCursor); err != nil {
				return nil, err
			}
			// The page and blocks whose blocks the version added or deleted
			// (page_history_block_list_changes.go), in their order.
			added, deleted, err := reader.listChanges(envelope.GraphDeltas, version.VersionCursor, pageHistoryConnectionKind(version.ConnectionID))
			if err != nil {
				return nil, err
			}
			for _, change := range added {
				add(change)
			}
			for _, delta := range envelope.GraphDeltas {
				blockChanges, err := reader.blockChanges(delta, version.VersionCursor)
				if err != nil {
					return nil, err
				}
				for _, change := range blockChanges {
					add(change)
				}
			}
			for _, change := range deleted {
				add(change)
			}
			sources := make([]string, 0, len(envelope.Databases))
			for sourceID := range envelope.Databases {
				sources = append(sources, sourceID)
			}
			sort.Strings(sources)
			if len(sources) > 0 {
				states, err := databasesBefore(version.VersionCursor)
				if err != nil {
					return nil, err
				}
				for _, sourceID := range sources {
					before, held := states[sourceID]
					after := envelope.Databases[sourceID]
					made := false
					for _, change := range pageHistoryDatabaseChangeCards(before, held, after) {
						add(change)
						made = made || change.Kind == pageHistoryChangeViewCreated
					}
					// A view made edits its database's block too, listed so.
					if made {
						block, err := pageHistoryDatabaseBlock(app, pageID, sourceID)
						if err != nil {
							return nil, err
						}
						if block.ID != "" {
							add(pageHistoryChangeWire{Kind: pageHistoryChangeEdited, BlockID: block.ID, BlockType: block.Type})
						}
					}
					if after == nil {
						delete(states, sourceID)
					} else {
						states[sourceID] = *after
					}
				}
			}
			for _, row := range envelope.Rows {
				kind := row.Change
				switch kind {
				case pageHistoryChangeRowTrashed:
					kind = pageHistoryChangeRowRemoved
				case pageHistoryChangeRowRestored:
					kind = pageHistoryChangeRowAdded
				}
				add(pageHistoryChangeWire{Kind: kind, ItemID: row.ID, RowValues: row.Values})
			}
		case pageHistoryEventCollaboration:
			envelope, err := pageHistoryEventPayload(event.Payload)
			if err != nil {
				return nil, err
			}
			seen := map[string]struct{}{}
			for _, delta := range envelope.TextDeltas {
				if _, done := seen[delta.BlockID]; done {
					continue
				}
				seen[delta.BlockID] = struct{}{}
				span, found, err := reader.spanAt(delta.BlockID, version.VersionCursor)
				if err != nil {
					return nil, err
				}
				change := pageHistoryChangeWire{Kind: pageHistoryChangeEdited, BlockID: delta.BlockID}
				if found {
					// A block its write removes lists the removal alone
					// (page_history_change_removals.go).
					if removed, err := reader.removedByWrite(version, delta.BlockID, span); err != nil {
						return nil, err
					} else if removed {
						continue
					}
					change.BlockType = span.Type
				}
				add(change)
			}
		case pageHistoryEventPage, pageHistoryEventMetadata:
			next := pageHistoryPageState{}
			if err := json.Unmarshal(event.Payload, &next); err != nil {
				return nil, err
			}
			if next.Title != page.Title {
				add(pageHistoryChangeWire{Kind: pageHistoryChangeRenamed})
			}
			before, after := page, next
			before.Title, after.Title = "", ""
			if !reflect.DeepEqual(pageHistoryComparablePage(before), pageHistoryComparablePage(after)) {
				add(pageHistoryChangeWire{Kind: pageHistoryChangePageEdited})
			}
			page = next
		case pageHistoryEventRestore, pageHistoryEventRewrite:
			// These versions keep their whole state; the page reads as it,
			// and its databases are read again where next changed.
			if page, err = readPageHistorySnapshotPageState(app, pageID, version.VersionCursor); err != nil {
				return nil, err
			}
			databases = nil
			add(pageHistoryChangeWire{Kind: pageHistoryChangePageEdited})
		}
	}
	for left, right := 0, len(changes)-1; left < right; left, right = left+1, right-1 {
		changes[left], changes[right] = changes[right], changes[left]
	}
	return changes, nil
}

// pageHistoryComparablePage is a page state as JSON values, so states that
// read the same compare equal however their values were written.
func pageHistoryComparablePage(state pageHistoryPageState) any {
	encoded, err := json.Marshal(state)
	if err != nil {
		return nil
	}
	var value any
	if json.Unmarshal(encoded, &value) != nil {
		return nil
	}
	return value
}

// coalescePageHistoryChanges keeps, of changes listed newest first, the
// latest of each run one maker made to one thing: edits to a block until
// another change to it, as a move or a type change. A maker is a person by
// hand, or through one connection; so an integration, its own bot, or a
// person's agent never merges with the person. Type changes and deletions
// stay each. A page's or block's own change (Itself) merged with a change of
// its words reads as that, and a maker who renamed the page lists no change of
// its blocks besides (page_history_block_list_changes.go).
func coalescePageHistoryChanges(changes []pageHistoryChangeWire) []pageHistoryChangeWire {
	maker := func(change pageHistoryChangeWire) string {
		return change.ActorID + "\x00" + change.ConnectionKind + "\x00" + change.ConnectionName
	}
	renamed := map[string]bool{}
	for _, change := range changes {
		if change.Kind == pageHistoryChangeRenamed {
			renamed[maker(change)] = true
		}
	}
	kept := changes[:0]
	// The runs still open, by block and then by kind and maker, each at its
	// change kept.
	open := map[string]map[string]int{}
	for _, change := range changes {
		if change.Kind == pageHistoryChangePageEdited && change.Itself == pageHistoryItselfList && renamed[maker(change)] {
			continue
		}
		run := change.Kind + "\x00" + maker(change)
		merges := change.Kind != pageHistoryChangeTypeChanged && !change.Deleted
		// The thing changed: a block, or a database's property or view.
		thing := change.BlockID + "\x00" + change.ItemID
		if at, found := open[thing][run]; found && merges {
			kept[at].Itself = pageHistoryItselfMerged(kept[at].Itself, change.Itself)
			continue
		}
		// Another change to a block ends its other runs.
		if thing != "\x00" || !merges || open[thing] == nil {
			open[thing] = map[string]int{}
		}
		if merges {
			open[thing][run] = len(kept)
		}
		kept = append(kept, change)
	}
	return kept
}

// pageHistoryChangeReader reads blocks' states in a page's history, keeping
// the last read of each block.
type pageHistoryChangeReader struct {
	app    core.App
	pageID string
	spans  map[string]pageHistoryChangeSpan
}

// spanAt reads a block's state at a version, if it had one.
func (reader pageHistoryChangeReader) spanAt(blockID string, version int) (pageHistoryChangeSpan, bool, error) {
	if span, found := reader.spans[blockID]; found && span.holds(version) {
		return span, true, nil
	}
	span := pageHistoryChangeSpan{}
	err := reader.app.DB().NewQuery(`
		SELECT [[valid_from]],[[valid_through]],[[after_id]],[[parent_id]],[[type]],[[content]]
		FROM {{leafen_page_history_block_spans}}
		WHERE [[page_id]]={:pageId} AND [[block_id]]={:blockId} AND [[valid_from]]<={:version}
		ORDER BY [[valid_from]] DESC LIMIT 1
	`).Bind(dbx.Params{"pageId": reader.pageID, "blockId": blockID, "version": version}).One(&span)
	if errors.Is(err, sql.ErrNoRows) {
		return span, false, nil
	}
	if err != nil {
		return span, false, err
	}
	reader.spans[blockID] = span
	return span, span.holds(version), nil
}

// blockChanges reads what a version's change to one block was against the
// block's state before it. A block only shifted by the blocks around it
// changed nothing.
func (reader pageHistoryChangeReader) blockChanges(
	delta pageHistoryGraphDelta, version int,
) ([]pageHistoryChangeWire, error) {
	before, existed, err := reader.spanAt(delta.BlockID, version-1)
	if err != nil {
		return nil, err
	}
	change := pageHistoryChangeWire{Kind: pageHistoryChangeEdited, BlockID: delta.BlockID, BlockType: delta.Type}
	switch {
	case delta.Deleted:
		// A database taken off the page edits the page; its preview leaves the
		// database out.
		content := map[string]any{}
		_ = json.Unmarshal([]byte(before.Content), &content)
		_, database, err := pageHistoryDatabaseOf(reader.app, delta.BlockID, structuralBlockMetadata{Type: before.Type, Content: content})
		if err != nil {
			return nil, err
		}
		if database {
			return []pageHistoryChangeWire{{
				Kind: pageHistoryChangePageEdited, BlockID: delta.BlockID, BlockType: before.Type, Deleted: true,
			}}, nil
		}
		change.Deleted, change.BlockType = true, before.Type
		return []pageHistoryChangeWire{change}, nil
	case !existed:
		return []pageHistoryChangeWire{change}, nil
	}
	changes := []pageHistoryChangeWire{}
	if delta.Moved || before.ParentID != delta.ParentID {
		changes = append(changes, pageHistoryChangeWire{
			Kind: pageHistoryChangeMoved, BlockID: delta.BlockID, BlockType: delta.Type,
		})
	}
	if before.Type != delta.Type {
		changes = append(changes, pageHistoryChangeWire{
			Kind: pageHistoryChangeTypeChanged, BlockID: delta.BlockID, BlockType: delta.Type, FromType: before.Type,
		})
	} else if !pageHistorySameJSON(before.Content, string(delta.Content)) {
		changes = append(changes, change)
	}
	return changes, nil
}

func pageHistorySameJSON(left, right string) bool {
	if left == right {
		return true
	}
	var a, b any
	if json.Unmarshal([]byte(left), &a) != nil || json.Unmarshal([]byte(right), &b) != nil {
		return false
	}
	return reflect.DeepEqual(a, b)
}
