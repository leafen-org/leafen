package app

import (
	"bytes"
	"encoding/json"
	"slices"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A discussion started on a page's words is no edit of the page
// (pageHistoryVersionCommentMarks): its updates, its last edited time and
// what an agent reads of its history leave it out. The version history's
// screen shows it, asked with comments=true: it is an entry by who started
// it, its change is listed ("commented"), and a version's words are marked
// with the discussions open then. Without it nobody was told why a line whose
// words had not changed was among a later version's changes, nor who had
// commented.

const (
	// pageHistoryChangeCommented is a discussion started on a block's words.
	pageHistoryChangeCommented = "commented"
	// pageHistoryCommentReadIDs is how many discussions are read at once.
	pageHistoryCommentReadIDs = 400
)

// pageHistoryAsksComments is whether a read of a page's history asks for its
// discussions.
func pageHistoryAsksComments(event *core.RequestEvent) bool {
	return event.Request.URL.Query().Get("comments") == "true"
}

// pageHistoryListedVersion is the condition that a page's versions list one:
// an edit of it and, with its comments, a discussion someone started on its
// words. One that only moved marks names nobody (moveCommentThreadMarks). Nor
// is one on a database's value listed: Leafen writes its mark
// (writeCommentCell), so the page holding the database keeps it as nobody's
// and the row's own page as the workspace owner's, whoever left it. It keeps
// the page's values where one on words keeps their text's change.
func pageHistoryListedVersion(comments bool) string {
	if !comments {
		return pageHistoryEditVersion("")
	}
	return "(" + pageHistoryEditVersion("") + ` OR ([[actor_id]] <> '' AND EXISTS (
		SELECT 1 FROM {{leafen_page_history_events}} [[held]]
		WHERE [[held.page_id]] = {{leafen_page_history_versions}}.[[page_id]]
			AND [[held.version_cursor]] = {{leafen_page_history_versions}}.[[version_cursor]]
			AND [[held.kind]] = '` + pageHistoryEventCollaboration + `')))`
}

// pageHistoryListedChange is a version's change as its page's history lists
// it, and whether it does: one of a version that only marked words with a
// discussion is that discussion, listed with the page's comments where
// someone started it on a block.
func pageHistoryListedChange(version storedPageHistoryVersion, change pageHistoryChangeWire, comments bool) (pageHistoryChangeWire, bool) {
	if version.Source != pageHistoryVersionCommentMarks {
		return change, true
	}
	return pageHistoryChangeWire{Kind: pageHistoryChangeCommented, BlockID: change.BlockID, BlockType: change.BlockType},
		comments && version.ActorID != "" && change.BlockID != "" && !change.Deleted
}

// pageHistoryCommentsThen leaves, on the words of a page's version made at a
// time, the marks of the discussions open then: a mark stays in the page's
// text as its discussion is resolved or deleted, which writes nothing there.
// One resolved since was open then, by when it was last changed; one deleted
// since too, and one a reply took over goes by the discussion's name now.
func pageHistoryCommentsThen(app core.App, at int64, version *pageHistorySnapshotResponse) error {
	raws := []*json.RawMessage{}
	values := func(cells map[string]pageHistoryRowValue) []string {
		marked := []string{}
		for propertyID, cell := range cells {
			if hasCommentMarks(cell.Spans) {
				marked = append(marked, propertyID)
			}
		}
		return marked
	}
	for index := range version.Blocks {
		if hasCommentMarks(version.Blocks[index].Content) {
			raws = append(raws, &version.Blocks[index].Content)
		}
	}
	type cellPlace struct {
		cells      map[string]pageHistoryRowValue
		propertyID string
		spans      json.RawMessage
	}
	cells := []*cellPlace{}
	take := func(held map[string]pageHistoryRowValue) {
		for _, propertyID := range values(held) {
			place := &cellPlace{cells: held, propertyID: propertyID, spans: held[propertyID].Spans}
			cells = append(cells, place)
			raws = append(raws, &place.spans)
		}
	}
	take(version.Values)
	for _, database := range version.databaseTables() {
		for _, row := range database.Rows {
			take(row.Values)
		}
	}
	if len(raws) == 0 {
		return nil
	}
	decoded := make([]any, len(raws))
	threads := map[string]bool{}
	for index, raw := range raws {
		decoder := json.NewDecoder(bytes.NewReader(*raw))
		decoder.UseNumber()
		if err := decoder.Decode(&decoded[index]); err != nil {
			return err
		}
		renameCommentMarks(decoded[index], func(thread string) string {
			threads[thread] = true
			return thread
		})
	}
	ids := make([]string, 0, len(threads))
	for id := range threads {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	shown, err := pageHistoryDiscussionsThen(app, ids, at)
	if err != nil {
		return err
	}
	for index, raw := range raws {
		renameCommentMarks(decoded[index], func(thread string) string { return shown[thread] })
		encoded, err := json.Marshal(decoded[index])
		if err != nil {
			return err
		}
		*raw = encoded
	}
	for _, place := range cells {
		cell := place.cells[place.propertyID]
		cell.Spans = place.spans
		place.cells[place.propertyID] = cell
	}
	return nil
}

// hasCommentMarks is whether stored text may be marked with a discussion.
func hasCommentMarks(raw json.RawMessage) bool {
	return bytes.Contains(raw, []byte(`"commentId"`))
}

// renameCommentMarks gives each discussion a text is marked with the name it
// is shown by, wherever the text lies in a stored value; "" takes its mark
// away.
func renameCommentMarks(value any, name func(thread string) string) {
	switch held := value.(type) {
	case []any:
		for _, item := range held {
			renameCommentMarks(item, name)
		}
	case map[string]any:
		if marked, ok := held["commentId"].(string); ok {
			kept := []string{}
			for _, thread := range strings.Fields(marked) {
				if shown := name(thread); shown != "" && !slices.Contains(kept, shown) {
					kept = append(kept, shown)
				}
			}
			if len(kept) == 0 {
				delete(held, "commentId")
			} else {
				held["commentId"] = strings.Join(kept, " ")
			}
		}
		for _, item := range held {
			renameCommentMarks(item, name)
		}
	}
}

// pageHistoryDiscussionsThen names, of some discussions by their first
// comments, those open at a time as they are named now; the others have no
// name.
func pageHistoryDiscussionsThen(app core.App, ids []string, at int64) (map[string]string, error) {
	shown := make(map[string]string, len(ids))
	type discussion struct {
		ID         string `db:"id"`
		Resolved   bool   `db:"resolved"`
		UpdatedAt  string `db:"updated_at"`
		DeletedAt  string `db:"deleted_at"`
		TargetKind string `db:"target_kind"`
		TargetID   string `db:"target_id"`
		Workspace  string `db:"workspace_id"`
		NamedAs    string `db:"notion_discussion_id"`
	}
	after := func(written string) bool {
		moment, err := time.Parse(time.RFC3339Nano, written)
		return err == nil && moment.UnixMilli() > at
	}
	openThen := func(one discussion) bool { return !one.Resolved || after(one.UpdatedAt) }
	for chunk := range slices.Chunk(ids, pageHistoryCommentReadIDs) {
		listed := make([]any, len(chunk))
		for index, id := range chunk {
			listed[index] = id
		}
		found := []discussion{}
		if err := queryAll(app.DB().Select("id", "resolved", "updated_at").From("leafen_comments").
			Where(dbx.And(dbx.In("id", listed...), dbx.HashExp{"parent_id": ""})).Build(), &found); err != nil {
			return nil, err
		}
		for _, one := range found {
			if openThen(one) {
				shown[one.ID] = one.ID
			}
		}
		gone := []discussion{}
		if err := queryAll(app.DB().Select("id", "deleted_at", "target_kind", "target_id", "workspace_id", "notion_discussion_id").
			From("leafen_comment_tombstones").Where(dbx.In("id", listed...)).Build(), &gone); err != nil {
			return nil, err
		}
		for _, one := range gone {
			key := one.NamedAs
			if key == "" {
				if derived, err := notionRootCommentDiscussionID(one.Workspace, one.ID); err == nil {
					key = derived
				}
			}
			heirs := []discussion{}
			if key != "" {
				if err := queryAll(app.DB().Select("id", "resolved", "updated_at").From("leafen_comments").
					Where(dbx.HashExp{"target_kind": one.TargetKind, "target_id": one.TargetID, "parent_id": "", "notion_discussion_id": key}).
					Limit(1).Build(), &heirs); err != nil {
					return nil, err
				}
			}
			switch {
			case len(heirs) > 0 && openThen(heirs[0]):
				shown[one.ID] = heirs[0].ID
			case len(heirs) == 0 && after(one.DeletedAt):
				shown[one.ID] = one.ID
			}
		}
	}
	return shown, nil
}
