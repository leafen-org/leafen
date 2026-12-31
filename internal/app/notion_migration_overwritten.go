package app

import (
	"encoding/json"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/reearth/ygo/crdt"
)

// What a run again wrote over that somebody had changed here. A run again
// takes what the source changed since the run before, whatever was changed of
// it in Leafen (notion_migration_source_change.go), and counted it with all
// it changed: the words a person had written were gone and nothing said so
// (2026-12-30, a quotation changed on both sides). The run keeps where it did,
// with the words it wrote over, for its report and the window's end to tell.

// notionMigrationHeldBlock is a block somebody changed since the run that
// last made or wrote it, as it stood when a run came to write it again.
type notionMigrationHeldBlock struct {
	overwrote *notionMigrationTouches
	block     storedNotionBlock
	state     string
	words     string
}

// heldBlock is the block the run is about to write, when it isn't as a run
// left it; nil when it is, and when the ledger doesn't know. One moved here
// and otherwise as it was isn't changed: writing it leaves it where it is.
func (payload notionImportJobPayload) heldBlock(
	app core.App, job storedJob, source storedNotionSource, stored storedNotionBlock, document *crdt.Doc,
) (*notionMigrationHeldBlock, error) {
	if payload.overwrote == nil {
		return nil, nil
	}
	left, err := notionMigrationLedgerState(app, payload.MigrationID, source.SourceID, "block")
	if err != nil || left == "" {
		return nil, err
	}
	parent, err := notionImportMappedID(app, job.ID, source.ParentSourceID, "block")
	if err != nil {
		return nil, err
	}
	if document == nil {
		if document, _, err = readPageText(app, stored.PageID); err != nil {
			return nil, err
		}
	}
	text := &notionYgoDocument{doc: document}
	for _, under := range []string{stored.ParentID, parent, ""} {
		asPlaced := stored
		asPlaced.ParentID = under
		if asLeft, err := notionMigrationBlockAsLeft(asPlaced, text, left); err != nil || asLeft {
			return nil, err
		}
	}
	held := &notionMigrationHeldBlock{overwrote: payload.overwrote, block: stored}
	if held.state, err = notionMigrationBlockState(stored, text); err != nil {
		return nil, err
	}
	held.words = notionMigrationTouchWords(document, stored, notionMigrationTouchSayer(app, job.WorkspaceID))
	return held, nil
}

// heldFile is heldBlock of a file whose size may be somebody's (sized): the
// size stays theirs, so one changed in nothing else isn't written over.
func (payload notionImportJobPayload) heldFile(
	app core.App, job storedJob, source storedNotionSource, stored storedNotionBlock, metadata notionFileSourceMetadata, sized bool,
) (*notionMigrationHeldBlock, error) {
	held, err := payload.heldBlock(app, job, source, stored, nil)
	if err != nil || held == nil || !sized || metadata.Size == nil {
		return held, err
	}
	content := map[string]any{}
	if json.Unmarshal([]byte(stored.Content), &content) != nil {
		return held, nil
	}
	for _, key := range notionMigrationMediaSizeKeys {
		delete(content, key)
	}
	metadata.Size.into(content)
	encoded, err := json.Marshal(content)
	if err != nil {
		return nil, err
	}
	stored.Content = string(encoded)
	if beside, err := payload.heldBlock(app, job, source, stored, nil); err != nil || beside == nil {
		return nil, err
	}
	return held, nil
}

// wrote notes the block, now of a kind and content, unless it was written as
// it stood.
func (held *notionMigrationHeldBlock) wrote(blockType string, content json.RawMessage, document *crdt.Doc) error {
	if held == nil {
		return nil
	}
	now := held.block
	now.Type, now.Content = blockType, string(content)
	if document != nil {
		if state, err := notionMigrationBlockState(now, &notionYgoDocument{doc: document}); err != nil || state == held.state {
			return err
		}
	} else if now.Type == held.block.Type && now.Content == held.block.Content {
		return nil
	}
	held.overwrote.add(notionMigrationTouch{PageID: now.PageID, BlockID: now.ID, Was: held.words})
	return nil
}

// notionMigrationHeldCells are a row's cells as they stood when a run came to
// write some of them again.
type notionMigrationHeldCells struct {
	overwrote *notionMigrationTouches
	rowID     string
	cells     map[string]notionMigrationHeldCell
	say       func(graphTextSpan) string
}

type notionMigrationHeldCell struct {
	PropertyID string `db:"property_id"`
	Value      string `db:"value"`
	Spans      string `db:"spans"`
}

// notionMigrationHeldCellTypes are the kinds of cells a person's words and
// choices are told apart in by what the ledger keeps of the row. People's and
// files' aren't: the run gives them an account and a file of their own after.
var notionMigrationHeldCellTypes = map[string]bool{
	graphValueTypeTitle: true, graphValueTypeRichText: true, graphValueTypeNumber: true, graphValueTypeSelect: true, graphValueTypeMultiSelect: true,
	graphValueTypeStatus: true, graphValueTypeDate: true, graphValueTypeCheckbox: true, graphValueTypeURL: true, graphValueTypeEmail: true, graphValueTypePhone: true,
}

func (payload notionImportJobPayload) heldCells(
	app core.App, job storedJob, change notionMigrationRowChange, rowID string,
) (*notionMigrationHeldCells, error) {
	if payload.overwrote == nil || change.Before == nil {
		return nil, nil
	}
	stored := []notionMigrationHeldCell{}
	if err := app.DB().NewQuery(`
		SELECT [[property_id]], [[value]], COALESCE([[spans]], '') AS [[spans]] FROM {{leafen_database_row_values}} WHERE [[row_id]] = {:row}
	`).Bind(dbx.Params{"row": rowID}).All(&stored); err != nil {
		return nil, err
	}
	held := &notionMigrationHeldCells{
		overwrote: payload.overwrote, rowID: rowID, cells: map[string]notionMigrationHeldCell{},
		say: notionMigrationTouchSayer(app, job.WorkspaceID),
	}
	for _, cell := range stored {
		held.cells[cell.PropertyID] = cell
	}
	return held, nil
}

// wrote notes a cell somebody changed since the run that last took the row
// (before is what that run was given) when the run gives it another value.
func (held *notionMigrationHeldCells) wrote(language string, property databasePropertyAuthority, propertyID string, before, after graphRowValue) {
	if held == nil || !notionMigrationHeldCellTypes[property.Type] {
		return
	}
	config, err := json.Marshal(property.Config)
	if err != nil {
		return
	}
	said := func(value json.RawMessage) string {
		if len(value) == 0 || string(value) == "null" {
			return ""
		}
		return strings.TrimSpace(notionMigrationCellWords(language, notionMigrationVerifyCell{Type: property.Type, Config: string(config), Value: string(value)}, nil, ""))
	}
	stood := held.cells[propertyID]
	was, now := said(json.RawMessage(stood.Value)), said(after.Value)
	// A mention's words are its page's or person's, which a run writes after.
	left := notionMigrationWordsBesideMentions(said(before.Value), before.Spans)
	if is := notionMigrationWordsBesideMentions(was, databaseStoredSpans(stood.Spans)); comparedText(is) == comparedText(left) || comparedText(was) == comparedText(now) {
		return
	}
	// What it says now is read as it is told, once the run has written its mentions.
	held.overwrote.add(notionMigrationTouch{PageID: held.rowID, PropertyID: propertyID, Was: notionMigrationTouchCut(notionMigrationTouchedCellWords(
		language, property.Type, string(config), graphRowValue{Value: json.RawMessage(stood.Value), Spans: databaseStoredSpans(stood.Spans)}, held.say))})
}

func notionMigrationWordsBesideMentions(words string, spans []graphTextSpan) string {
	if !querySpansHoldMention(spans) {
		return words
	}
	beside := strings.Builder{}
	for _, span := range spans {
		if span.Mention != "" {
			beside.WriteString("\x00")
			continue
		}
		beside.WriteString(span.Text)
	}
	return strings.TrimSpace(beside.String())
}

// notionMigrationOverwrittenKept is how many of the places the run's report
// carries for the window's end; the report page lists as many as it keeps.
const notionMigrationOverwrittenKept = 20

// notionMigrationOverwrittenOf is what a run's report says it wrote over, nil
// when nothing.
func notionMigrationOverwrittenOf(count int, places []notionMigrationLossPlace) *notionMigrationOverwritten {
	if count == 0 {
		return nil
	}
	told := &notionMigrationOverwritten{Count: count, Places: []notionMigrationOverwrittenPlace{}}
	for _, place := range places[:min(len(places), notionMigrationOverwrittenKept)] {
		told.Places = append(told.Places, notionMigrationOverwrittenPlace{
			PageID: place.PageID, Title: place.Title, BlockID: place.BlockID, Column: place.Column, PropertyID: place.PropertyID, Words: place.Name, Was: place.Was,
		})
	}
	return told
}
