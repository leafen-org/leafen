package app

import (
	"encoding/json"
	"errors"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

const (
	pageHistoryVersionBaseline = "baseline"
	// pageHistoryVersionLock is a version that only locked or unlocked an
	// inline database: its event is the graph change, its listing a lock.
	pageHistoryVersionLock = "lock"
	// pageHistoryVersionCommentMarks is a version that only marked text with
	// the discussion left on it — a page's text, or the words of a database
	// page's value (comment_cell_anchors.go): its event is the text, graph or
	// page-state change, replayed as any other, but a discussion is no edit of
	// the page, and its last edited time stays: it is not among the page's
	// versions,
	// updates, editors or its blocks' last edits, nor its activity or
	// webhooks (pageHistoryEditVersion).
	pageHistoryVersionCommentMarks = "comment_marks"
	pageHistoryEventGraph          = "graph"
	pageHistoryEventCollaboration  = "collaboration"
	pageHistoryEventPage           = "page"
	pageHistoryEventMetadata       = "metadata"
	pageHistoryEventRestore        = "restore"
	pageHistoryEventRewrite        = "rewrite"
	// An agent's last note when it says it is done on the page; the page
	// itself is as it was.
	pageHistoryEventAgentNote = "agent_note"
)

type pageHistoryPageState struct {
	Title string `json:"title"`
	// TitleSpans are an ordinary page's title's (page_title_spans.go).
	TitleSpans             string `json:"titleSpans,omitempty"`
	Content                string `json:"content"`
	Icon                   string `json:"icon"`
	IconType               string `json:"iconType"`
	Cover                  string `json:"cover"`
	CoverPosition          int    `json:"coverPosition"`
	Font                   string `json:"font"`
	SmallText              bool   `json:"smallText"`
	FullWidth              bool   `json:"fullWidth"`
	BacklinksDisplay       string `json:"backlinksDisplay"`
	PageCommentsDisplay    string `json:"pageCommentsDisplay"`
	TableOfContentsDisplay string `json:"tableOfContentsDisplay"`
	InlineCommentsDisplay  string `json:"inlineCommentsDisplay"`
	// Values are a database page's property values.
	Values map[string]pageHistoryRowValue `json:"values,omitempty"`
}

type pageHistoryRowValue struct {
	Type  string          `json:"type"`
	Value json.RawMessage `json:"value"`
	Spans json.RawMessage `json:"spans,omitempty"`
}

type pageHistoryBlockState struct {
	ID        string          `json:"id" db:"id"`
	ParentID  string          `json:"parentId" db:"parent_id"`
	Position  string          `json:"position" db:"position"`
	Type      string          `json:"type" db:"type"`
	Content   json.RawMessage `json:"content" db:"content"`
	CreatedAt int64           `json:"createdAt" db:"created"`
	UpdatedAt int64           `json:"updatedAt" db:"updated"`
	PlainText string          `json:"plainText"`
}

type storedPageHistoryBlockState struct {
	ID        string `db:"id"`
	ParentID  string `db:"parent_id"`
	Position  string `db:"position"`
	Type      string `db:"type"`
	Content   string `db:"content"`
	CreatedAt int64  `db:"created"`
	UpdatedAt int64  `db:"updated"`
}

type pageHistoryCheckpoint struct {
	PageID             string `db:"page_id"`
	VersionCursor      int    `db:"version_cursor"`
	PageJSON           string `db:"page_json"`
	BlocksJSON         string `db:"blocks_json"`
	StructuralState    []byte `db:"structural_state"`
	CollaborationState []byte `db:"collaboration_state"`
	// DatabasesJSON is the page's databases, '' in a checkpoint kept before
	// the history kept them.
	DatabasesJSON string `db:"databases_json"`
}

type storedPageHistoryEvent struct {
	VersionCursor int    `db:"version_cursor"`
	Kind          string `db:"kind"`
	Payload       []byte `db:"payload"`
	CreatedAt     int64  `db:"created_at"`
}

type storedPageHistoryVersion struct {
	ID            string `db:"id"`
	PageID        string `db:"page_id"`
	VersionCursor int    `db:"version_cursor"`
	ActorID       string `db:"actor_id"`
	Source        string `db:"source"`
	CreatedAt     int64  `db:"created_at"`
	// ConnectionName names the connection the change came through, if any,
	// and ConnectionID is which one it is.
	ConnectionName string `db:"connection_name"`
	ConnectionID   string `db:"connection_id"`
}

func ensurePageHistoryBaseline(app core.App, pageID string) error {
	return ensurePageHistoryBaselineAs(app, pageID, pageHistoryConnection{})
}

func ensurePageHistoryBaselineAs(app core.App, pageID string, connection pageHistoryConnection) error {
	// A history begun, as most writes find it, is told in one statement.
	if begun, err := pageHistoryBegun(app, pageID); err != nil || begun {
		return err
	}
	return startPageHistoryBaseline(app, pageID, connection)
}

// startPageHistoryBaseline keeps what a page's history begun lacks of its baseline.
func startPageHistoryBaseline(app core.App, pageID string, connection pageHistoryConnection) error {
	var checkpointExists int
	if err := app.DB().NewQuery(`
		SELECT EXISTS(SELECT 1 FROM {{leafen_page_history_checkpoints}}
			WHERE [[page_id]]={:pageId} AND [[version_cursor]]=0)
	`).Bind(dbx.Params{"pageId": pageID}).Row(&checkpointExists); err != nil {
		return err
	}
	// The page read once for all the baseline takes of it: nothing here writes it.
	read := pageHistoryRecordReader(app, pageID)
	if checkpointExists == 0 {
		page, err := read()
		if err == nil {
			err = capturePageHistoryCheckpointOf(app, page, 0, nil)
		}
		if err != nil {
			return err
		}
	}
	if err := ensurePageHistoryProjectionBaselineWith(app, pageID, read); err != nil {
		return err
	}
	var versionExists int
	if err := app.DB().NewQuery(`
		SELECT EXISTS(SELECT 1 FROM {{leafen_page_history_versions}}
			WHERE [[page_id]]={:pageId} AND [[version_cursor]]=0)
	`).Bind(dbx.Params{"pageId": pageID}).Row(&versionExists); err != nil || versionExists == 1 {
		return err
	}
	page, err := read()
	if err != nil {
		return err
	}
	// A page an import is still making is made through what the import is (durable_job_connection.go).
	if connection == (pageHistoryConnection{}) && page.GetBool("notion_import_staging") {
		connection = pageHistoryConnectionOf(app)
	}
	return insertPageHistoryVersion(app, connection, dbx.Params{
		"id": pageHistoryVersionID(pageID, 0), "workspace_id": page.GetString("workspace"),
		"page_id": pageID, "version_cursor": 0,
		"actor_id": page.GetString("created_by"), "source": pageHistoryVersionBaseline,
		"created_at": pageHistoryBaselineMoment(app, page), "connection_name": connection.Name,
		"connection_id": connection.ID,
	})
}

func pageHistoryPageStateFromRecord(page *core.Record) pageHistoryPageState {
	return pageHistoryPageState{
		Title: page.GetString("title"), TitleSpans: page.GetString("title_spans"), Content: page.GetString("content"),
		Icon: page.GetString("icon"), IconType: page.GetString("icon_type"),
		Cover: page.GetString("cover"), CoverPosition: page.GetInt("cover_position"),
		Font: page.GetString("font"), SmallText: page.GetBool("small_text"),
		FullWidth:              page.GetBool("full_width"),
		BacklinksDisplay:       page.GetString("backlinks_display"),
		PageCommentsDisplay:    page.GetString("page_comments_display"),
		TableOfContentsDisplay: pageTableOfContentsDisplay(page), InlineCommentsDisplay: pageInlineCommentsDisplay(page),
	}
}

// pageHistoryPageStateFor is a page's state for its history, with a
// database page's property values.
func pageHistoryPageStateFor(app core.App, page *core.Record) (pageHistoryPageState, error) {
	if !isDatabaseRowPageRecord(page) {
		return pageHistoryPageStateFromRecord(page), nil
	}
	stored := []databaseRowStoredCell{}
	if err := app.DB().NewQuery(`
		SELECT [[property_id]], [[type]], [[value]], [[spans]] FROM {{leafen_database_row_values}} WHERE [[row_id]]={:rowId}
	`).Bind(dbx.Params{"rowId": page.Id}).All(&stored); err != nil {
		return pageHistoryPageStateFromRecord(page), err
	}
	return pageHistoryPageStateWith(page, stored), nil
}

// pageHistoryPageStateWith is a page's state with the values stored for it, a database page's.
func pageHistoryPageStateWith(page *core.Record, stored []databaseRowStoredCell) pageHistoryPageState {
	state := pageHistoryPageStateFromRecord(page)
	if !isDatabaseRowPageRecord(page) {
		return state
	}
	state.Values = make(map[string]pageHistoryRowValue, len(stored))
	for _, cell := range stored {
		value := pageHistoryRowValue{Type: cell.Type, Value: json.RawMessage(cell.Value)}
		if cell.Spans != "" {
			value.Spans = json.RawMessage(cell.Spans)
		}
		state.Values[cell.PropertyID] = value
	}
	return state
}

// recordPageHistoryGraphMutation records a change to a page's blocks, with
// the page's databases and their rows it changed.
func recordPageHistoryGraphMutation(
	app core.App, pageID, actorID string, update []byte, deltas []pageHistoryGraphDelta,
	databases pageHistoryDatabaseChanges, rows []pageHistoryRowChange,
	activityContext ...workspaceActivityGraphContext,
) error {
	var activity workspaceActivityGraphContext
	if len(activityContext) > 0 {
		activity = activityContext[0]
	}
	payload, err := json.Marshal(pageHistoryEventEnvelope{
		Format: 1, Update: append([]byte(nil), update...), GraphDeltas: deltas, Databases: databases, Rows: rows,
		KeepsEdits: activity.KeepsEdits,
	})
	if err != nil {
		return err
	}
	// The page as the event read it (2026-10-17: read again right after).
	source := pageHistoryEventGraph
	if activity.CommentMarks {
		source = pageHistoryVersionCommentMarks
	}
	version, page, err := recordPageHistoryEventKind(app, pageID, nil, actorID, source, pageHistoryEventGraph, payload,
		activity.LockOnly || activity.CommentMarks)
	if err != nil {
		return err
	}
	if activity.LockOnly {
		// Replayed as the graph change it is, listed as a lock, not an edit.
		if _, err := app.DB().NewQuery(`
			UPDATE {{leafen_page_history_versions}} SET [[source]]={:source} WHERE [[id]]={:id}
		`).Bind(dbx.Params{"source": pageHistoryVersionLock, "id": version.ID}).Execute(); err != nil {
			return err
		}
	}
	if !activity.Maintenance && !activity.LockOnly && !activity.CommentMarks {
		if err := recordWorkspaceGraphActivities(app, page, version, update, deltas, activity, databases, rows); err != nil {
			return err
		}
	}
	if !activity.Maintenance {
		activity.Rows.tellFollowers(app)
	}
	return applyPageHistoryGraphDeltas(
		app, page.GetString("workspace"), pageID, version.VersionCursor, deltas,
	)
}

// pageHistoryStarted reports whether a page's history has begun.
func pageHistoryStarted(app core.App, pageID string) (bool, error) {
	var baseline int
	err := app.DB().NewQuery(`
		SELECT EXISTS(SELECT 1 FROM {{leafen_page_history_checkpoints}}
			WHERE [[page_id]]={:pageId} AND [[version_cursor]]=0)
	`).Bind(dbx.Params{"pageId": pageID}).Row(&baseline)
	return baseline == 1, err
}

// recordPageHistoryRewrite records a change that rewrote a page's documents
// apart from its recorded changes, as blocks moved or copied into or out of
// it, as a version whose whole state is kept, as a restore's is. A page
// without history starts it at its next change.
func recordPageHistoryRewrite(app core.App, pageID, actorID string, maintenance ...bool) error {
	if started, err := pageHistoryStarted(app, pageID); err != nil || !started {
		return err
	}
	version, err := recordPageHistoryEvent(app, pageID, actorID, pageHistoryEventRewrite, []byte(`{}`), len(maintenance) > 0 && maintenance[0])
	if err != nil {
		return err
	}
	return capturePageHistoryCheckpointAndProject(app, pageID, version.VersionCursor, nil)
}

func recordPageHistoryPageMutation(app core.App, pageID, actorID string) error {
	return recordPageHistoryPageState(app, pageID, actorID, pageHistoryEventPage)
}

func recordPageHistoryMetadataMutation(app core.App, pageID, actorID string) error {
	return recordPageHistoryPageState(app, pageID, actorID, pageHistoryEventMetadata)
}

// recordPageHistoryCommentMarksState records a database page whose value's
// words a discussion marked: its state, as no edit (pageHistoryVersionCommentMarks).
func recordPageHistoryCommentMarksState(app core.App, pageID, actorID string) error {
	return recordPageHistoryPageState(app, pageID, actorID, pageHistoryVersionCommentMarks)
}

func recordPageHistoryPageState(app core.App, pageID, actorID, source string) error {
	page, err := app.FindRecordById(pagesCollection, pageID)
	if err != nil {
		return err
	}
	state, err := pageHistoryPageStateFor(app, page)
	if err != nil {
		return err
	}
	payload, err := json.Marshal(state)
	if err != nil {
		return err
	}
	// A version listed as comment marks is no edit of the page.
	kind, marks := source, source == pageHistoryVersionCommentMarks
	if marks {
		kind = pageHistoryEventMetadata
	}
	_, _, err = recordPageHistoryEventKind(app, pageID, page, actorID, source, kind, payload, marks)
	return err
}

func recordPageHistoryEvent(
	app core.App, pageID, actorID, source string, payload []byte,
	maintenance ...bool,
) (storedPageHistoryVersion, error) {
	version, _, err := recordPageHistoryEventOf(app, pageID, actorID, source, payload, maintenance...)
	return version, err
}

// pageHistoryEditVersion is the condition that a version, its row named by
// alias ("" for the table's own), is an edit of the page: one that only
// marked text with a discussion is not (pageHistoryVersionCommentMarks).
func pageHistoryEditVersion(alias string) string {
	column := "[[source]]"
	if alias != "" {
		column = "[[" + alias + "]].[[source]]"
	}
	return column + " != '" + pageHistoryVersionCommentMarks + "'"
}

// recordPageHistoryEventOf records the event and gives the page record it
// read: nothing it does writes the page. A version listed as comment marks
// keeps its change as the text change it is.
func recordPageHistoryEventOf(
	app core.App, pageID, actorID, source string, payload []byte,
	maintenance ...bool,
) (storedPageHistoryVersion, *core.Record, error) {
	kind := source
	if source == pageHistoryVersionCommentMarks {
		kind = pageHistoryEventCollaboration
	}
	return recordPageHistoryEventKind(app, pageID, nil, actorID, source, kind, payload, len(maintenance) > 0 && maintenance[0])
}

// recordPageHistoryEventKind records a version listed as source whose event,
// replayed as kind, is the payload; of the page its caller read, if one did.
func recordPageHistoryEventKind(
	app core.App, pageID string, page *core.Record, actorID, source, kind string, payload []byte, maintenance bool,
) (storedPageHistoryVersion, *core.Record, error) {
	frontiers, err := readPageHistoryFrontiers(app, []string{pageID})
	if err != nil {
		return storedPageHistoryVersion{}, nil, err
	}
	return recordPageHistoryEventAt(app, pageID, page, actorID, source, kind, payload, maintenance, frontiers[pageID])
}

// recordPageHistoryEventAt is recordPageHistoryEventKind from where the page's history stands, read before.
func recordPageHistoryEventAt(
	app core.App, pageID string, page *core.Record, actorID, source, kind string, payload []byte, maintenance bool,
	begun pageHistoryFrontier,
) (storedPageHistoryVersion, *core.Record, error) {
	if !begun.Started {
		return storedPageHistoryVersion{}, nil, errors.New(errorCodePageHistoryFailed)
	}
	frontier := begun.Frontier
	versionCursor := frontier + 1
	createdAt := pageHistoryMoment(app)
	version := storedPageHistoryVersion{
		ID: pageHistoryVersionID(pageID, versionCursor), PageID: pageID,
		VersionCursor: versionCursor, ActorID: actorID, Source: source, CreatedAt: createdAt,
	}
	connection := pageHistoryConnectionOf(app)
	version.ConnectionName, version.ConnectionID = connection.Name, connection.ID
	if page == nil {
		var err error
		if page, err = app.FindRecordById(pagesCollection, pageID); err != nil {
			return storedPageHistoryVersion{}, nil, err
		}
	}
	workspaceID := page.GetString("workspace")
	if err := insertPageHistoryVersion(app, connection, dbx.Params{
		"id": version.ID, "workspace_id": workspaceID,
		"page_id": pageID, "version_cursor": versionCursor,
		"actor_id": actorID, "source": source, "created_at": createdAt,
		"connection_name": version.ConnectionName, "connection_id": version.ConnectionID,
	}); err != nil {
		return storedPageHistoryVersion{}, nil, err
	}
	if _, err := app.DB().Insert("leafen_page_history_events", dbx.Params{
		"workspace_id": workspaceID, "page_id": pageID,
		"version_cursor": versionCursor, "kind": kind,
		"payload": packPageHistory(payload), "created_at": createdAt,
	}).Execute(); err != nil {
		return storedPageHistoryVersion{}, nil, err
	}
	if err := holdPageHistoryEventFiles(app, workspaceID, pageID, actorID, payload); err != nil {
		return storedPageHistoryVersion{}, nil, err
	}
	due, err := pageHistoryCheckpointDueSince(app, pageID, versionCursor, begun.LastCheckpoint)
	if err != nil {
		return storedPageHistoryVersion{}, nil, err
	}
	if due {
		// The history's text catches up with the page at every checkpoint.
		if err := capturePageHistoryCheckpointAndSettle(app, workspaceID, pageID, versionCursor, nil); err != nil {
			return storedPageHistoryVersion{}, nil, err
		}
	}
	if !maintenance {
		if err := recordWorkspacePageHistoryActivity(app, page, version, payload); err != nil {
			return storedPageHistoryVersion{}, nil, err
		}
	}
	recordPageHistoryWebhookEvent(app, page, version, payload)
	return version, page, nil
}
