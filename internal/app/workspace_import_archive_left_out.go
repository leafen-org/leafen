package app

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// One place of an archive this Leafen can't put back — a linked database
// whose source isn't in it, a setting a later rule refuses — comes in empty
// or in the nearest shape it has, and the import's result names it; the rest
// of the workspace comes in as it was. A backup is most often read when what
// it was made of is gone: one block refusing the whole of it left nothing.
//
// What stays a refusal, with nothing written: a file cut short or changed
// (its sizes, counts and SHA-256), a name that points out of it, someone who
// may not import here, a workspace that isn't empty, and pages and databases
// themselves that don't read. A storage error is none of these and is tried
// again as before.

// workspaceImportLeftOut is one such place: the page here it is on, what it
// was and why it couldn't come in.
type workspaceImportLeftOut struct {
	PageID string `json:"pageId,omitempty"`
	ID     string `json:"id,omitempty"`
	What   string `json:"what"`
	Why    string `json:"why,omitempty"`
}

// workspaceImportLeftOuts are an import's: the first ones, and how many.
type workspaceImportLeftOuts struct {
	Places []workspaceImportLeftOut `json:"places,omitempty"`
	Count  int                      `json:"count,omitzero"`
}

const (
	workspaceImportLeftOutKept     = 200
	workspaceImportLeftOutWhyRunes = 300
	workspaceImportLeftOutUnread   = "It names something the bundle doesn't hold, or doesn't fit the bundle's format"
)

// add notes places, one that a later pass meets again once.
func (left *workspaceImportLeftOuts) add(places ...workspaceImportLeftOut) {
	for _, place := range places {
		if place.ID != "" && slices.ContainsFunc(left.Places, func(kept workspaceImportLeftOut) bool {
			return kept.ID == place.ID && kept.What == place.What
		}) {
			continue
		}
		left.Count++
		if why := []rune(place.Why); len(why) > workspaceImportLeftOutWhyRunes {
			place.Why = string(why[:workspaceImportLeftOutWhyRunes])
		}
		if len(left.Places) < workspaceImportLeftOutKept {
			left.Places = append(left.Places, place)
		}
	}
}

// workspaceImportGraphRefusal is why the content graph refused a change, ""
// for an error that isn't a refusal of what the change holds.
func workspaceImportGraphRefusal(err error) string {
	refusal := &graphRequestError{}
	if !errors.As(err, &refusal) || refusal.status != http.StatusBadRequest {
		return ""
	}
	return refusalMessage(refusal.message, refusal.reason)
}

// workspaceImportArchiveItemsOrNearest are what one archived entity writes,
// or what is nearest to it where it can't be written, with the place that
// was and how many fewer items it writes than were counted for it.
func workspaceImportArchiveItemsOrNearest(
	db *sql.DB, pass workspaceImportArchiveTransformPass, row workspaceImportArchiveTransformRow,
) ([]workspaceImportStagedItem, string, *workspaceImportLeftOut, int, error) {
	items, title, err := workspaceImportArchiveTransformItems(db, pass, row)
	refusal := workspaceImportRefusal(err)
	if err == nil || refusal == nil {
		return items, title, nil, 0, err
	}
	left := &workspaceImportLeftOut{What: pass.kind, Why: firstNonempty(refusal.detail, workspaceImportLeftOutUnread)}
	// dropped read: a read of the archive's own file: one that fails is the archive's, its page left unnamed
	if pageID, pageErr := workspaceImportArchiveHostReference(db, row.pageID); pageErr == nil {
		left.PageID = pageID
	}
	expected, shapes := 1, []string{}
	switch pass.kind {
	case workspaceExportItemBlock, workspaceExportItemRowPageBlock:
		block := struct {
			Type  string `json:"type"`
			RowID string `json:"rowId"`
		}{}
		if json.Unmarshal([]byte(row.encoded), &block) != nil || block.Type == graphBlockTypeTable || block.Type == graphBlockTypeTableRow {
			return nil, "", nil, 0, err
		}
		left.What = block.Type
		if block.RowID != "" {
			// dropped read: a read of the archive's own file: one that fails is the archive's, its page left unnamed
			if pageID, pageErr := workspaceImportArchiveRowPageReference(db, block.RowID); pageErr == nil {
				left.PageID = pageID
			}
		}
		if database, databaseErr := parseDatabaseContainerBlockContent(workspaceImportArchiveContent(row.encoded)); block.Type == graphBlockTypeInlineDatabase &&
			databaseErr == nil && workspaceImportArchiveBringsViews(pass.mode, database) {
			views, viewsErr := workspaceImportArchiveLinkedViewSources(db, row.sourceID)
			if viewsErr != nil {
				return nil, "", nil, 0, viewsErr
			}
			expected += len(views)
			// A setting of its views that doesn't read leaves the database
			// and its other settings as they are.
			if repaired, repairErr := repairWorkspaceImportArchiveLinkedViews(db, views); repairErr != nil {
				return nil, "", nil, 0, repairErr
			} else if repaired {
				left.What = workspaceExportItemView
				shapes = append(shapes, row.encoded)
			}
		}
		shapes = append(shapes, workspaceImportArchiveReshaped(row.encoded, map[string]any{
			"type": graphBlockTypeParagraph, "content": workspaceImportArchivePlainContent(row.encoded),
		}))
	case workspaceExportItemView, workspaceExportItemProperty:
		kept, keptErr := workspaceImportArchiveSettingsThatRead(db, row.encoded)
		if keptErr != nil {
			return nil, "", nil, 0, keptErr
		}
		shapes = append(shapes, workspaceImportArchiveReshaped(row.encoded, map[string]any{"config": kept}),
			workspaceImportArchiveReshaped(row.encoded, map[string]any{"config": map[string]any{}}))
	case workspaceExportItemRow:
		kept, keptErr := workspaceImportArchiveRowValuesThatRead(db, pass.mode, row)
		if keptErr != nil {
			return nil, "", nil, 0, keptErr
		}
		shapes = append(shapes, workspaceImportArchiveReshaped(row.encoded, map[string]any{"values": kept}),
			workspaceImportArchiveReshaped(row.encoded, map[string]any{
				"values": kept, "subitemParentId": nil, "icon": "", "iconType": "", "cover": "", "reactions": []any{}, "customEmoji": nil,
			}))
	case workspaceExportItemComment, workspaceExportItemTemplate, workspaceExportItemBlockTrash,
		workspaceExportItemRowBlockTrash, workspaceExportItemCustomEmoji, workspaceExportItemDatabaseAutomation:
	default:
		return nil, "", nil, 0, err
	}
	// dropped read: a read of the archive's own file: one that fails is the archive's, the place left unnamed
	if target, _, namedErr := workspaceImportArchiveNamed(db, "", row.sourceID); namedErr == nil {
		left.ID = target
	}
	for _, shape := range shapes {
		if shape == "" {
			continue
		}
		nearest := row
		nearest.encoded = shape
		if items, title, err := workspaceImportArchiveTransformItems(db, pass, nearest); err == nil {
			return items, title, left, expected - len(items), nil
		} else if workspaceImportRefusal(err) == nil {
			return nil, "", nil, 0, err
		}
	}
	return nil, "", left, expected, nil
}

// workspaceImportArchiveReshaped is an entity with some of its fields as
// given, "" for one that doesn't read.
func workspaceImportArchiveReshaped(encoded string, fields map[string]any) string {
	value := map[string]any{}
	if json.Unmarshal([]byte(encoded), &value) != nil {
		return ""
	}
	for key, field := range fields {
		value[key] = field
	}
	reshaped, err := json.Marshal(value)
	if err != nil {
		return ""
	}
	return string(reshaped)
}

// workspaceImportArchiveContent is an entity's content as it is archived.
func workspaceImportArchiveContent(encoded string) json.RawMessage {
	block := struct {
		Content json.RawMessage `json:"content"`
	}{}
	if json.Unmarshal([]byte(encoded), &block) != nil || len(block.Content) == 0 {
		return json.RawMessage(`{}`)
	}
	return block.Content
}

// workspaceImportArchivePlainContent is what a block's content says as plain
// text, for a paragraph in its place.
func workspaceImportArchivePlainContent(encoded string) map[string]any {
	block := struct {
		Content map[string]any `json:"content"`
	}{}
	if json.Unmarshal([]byte(encoded), &block) != nil {
		return map[string]any{}
	}
	for _, field := range []string{"text", "label", "title", "name", "url"} {
		if text, ok := block.Content[field].(string); ok && strings.TrimSpace(text) != "" {
			return map[string]any{"text": text}
		}
	}
	return map[string]any{}
}

// workspaceImportArchiveRowValuesThatRead are an archived row's values the
// import can write.
func workspaceImportArchiveRowValuesThatRead(
	db *sql.DB, mode string, row workspaceImportArchiveTransformRow,
) (map[string]any, error) {
	value := struct {
		Values map[string]any `json:"values"`
	}{}
	if json.Unmarshal([]byte(row.encoded), &value) != nil {
		return map[string]any{}, nil
	}
	kept := map[string]any{}
	for propertyID, cell := range value.Values {
		alone := workspaceImportArchiveReshaped(row.encoded, map[string]any{
			"values": map[string]any{propertyID: cell}, "subitemParentId": nil, "icon": "", "iconType": "", "cover": "",
			"reactions": []any{}, "customEmoji": nil, "trashRootId": nil,
		})
		_, err := workspaceImportArchiveRowOperation(db, mode, "", alone)
		if err == nil {
			kept[propertyID] = cell
		} else if workspaceImportRefusal(err) == nil {
			return nil, err
		}
	}
	return kept, nil
}

// workspaceImportOperationShapes are a refused change and what stands
// nearest to it, the first the content graph takes being written; the first
// operation is the one shaped, a table's rows or a linked database's view
// going with it only as it was.
func workspaceImportOperationShapes(unit []graphOperation) [][]graphOperation {
	shapes := [][]graphOperation{unit}
	first := unit[0]
	empty := json.RawMessage(`{}`)
	switch {
	case first.Kind == graphOperationKindUpsertBlock && first.Block != nil && first.Block.Type == graphBlockTypeTableRow:
		// Nothing but a table's row stands in its place.
	case first.Kind == graphOperationKindUpsertBlock && first.Block != nil:
		emptied, paragraph, apart := *first.Block, *first.Block, *first.Block
		emptied.Content = empty
		paragraph.Type, paragraph.Content = graphBlockTypeParagraph, empty
		apart.Type, apart.Content, apart.ParentID, apart.AfterID = graphBlockTypeParagraph, empty, nil, nil
		for _, block := range []*graphBlock{&emptied, &paragraph, &apart} {
			shapes = append(shapes, []graphOperation{{Kind: first.Kind, Block: block}})
		}
	case first.Kind == graphOperationKindUpsertView && first.View != nil:
		plain := *first.View
		plain.Config = empty
		shapes = append(shapes, []graphOperation{{Kind: first.Kind, View: &plain}})
	case first.Kind == graphOperationKindUpsertProperty && first.Property != nil:
		plain, text := *first.Property, *first.Property
		plain.Config, text.Config, text.Type = empty, empty, graphValueTypeRichText
		shapes = append(shapes, []graphOperation{{Kind: first.Kind, Property: &plain}}, []graphOperation{{Kind: first.Kind, Property: &text}})
	case first.Kind == graphOperationKindUpsertDataSource && first.DataSource != nil:
		shapes = append(shapes, []graphOperation{{Kind: first.Kind, DataSource: &graphDataSource{ID: first.DataSource.ID, Title: first.DataSource.Title}}})
	case first.Kind == graphOperationKindUpsertRow && first.Row != nil:
		bare := *first.Row
		bare.Values, bare.SubitemParentID = map[string]graphRowValue{}, nil
		shapes = append(shapes, []graphOperation{{Kind: first.Kind, Row: &bare}})
	}
	return shapes
}

// workspaceImportOperationUnits are a page's changes, each with those that
// can't come without it: a table's rows, a linked database's first view.
func workspaceImportOperationUnits(operations []graphOperation) [][]graphOperation {
	units := [][]graphOperation{}
	for index := 0; index < len(operations); {
		end := index + 1
		first := operations[index]
		for end < len(operations) && (workspaceImportTableParentAndFirstRowOperations(first, operations[end]) ||
			end == index+1 && workspaceImportArchiveLinkedPair(&operations[index], &operations[end])) {
			end++
		}
		units = append(units, operations[index:end])
		index = end
	}
	return units
}

// workspaceImportOperationNamed is a change's thing and what it is.
func workspaceImportOperationNamed(operation graphOperation) (id, what string) {
	switch {
	case operation.Block != nil:
		return operation.Block.ID, operation.Block.Type
	case operation.View != nil:
		return operation.View.ID, workspaceExportItemView
	case operation.Property != nil:
		return operation.Property.ID, workspaceExportItemProperty
	case operation.DataSource != nil:
		return operation.DataSource.ID, workspaceExportItemDataSource
	case operation.Row != nil:
		return operation.Row.ID, workspaceExportItemRow
	}
	return "", operation.Kind
}

// applyWorkspaceArchiveOperationsApart writes a page's changes one at a time
// after the content graph refused them together, each as it was or in the
// nearest shape it takes, and returns the places that didn't come in as they
// were. What goes with each — its text, its times, a database page's look —
// is written after, apart too.
func (r *durableJobRunner) applyWorkspaceArchiveOperationsApart(
	job storedJob, pageID, mutationID string,
	operations []graphOperation, items []workspaceImportStagedItem, hooks contentGraphMutationHooks,
) ([]workspaceImportLeftOut, error) {
	hooks.AfterApply = nil
	left := []workspaceImportLeftOut{}
	missing := map[string]bool{}
	apply := func(name string, shape []graphOperation) (string, error) {
		_, err := r.ygo.applyStoredContentGraphMutation(job.Owner, pageID, graphMutationInput{
			MutationID: mutationID + name, Operations: shape,
		}, hooks)
		if err == nil {
			return "", nil
		}
		if why := workspaceImportGraphRefusal(err); why != "" {
			return why, nil
		}
		return "", workspaceImportFailureAt(err, "archive-apply-graph")
	}
	for unitIndex, unit := range workspaceImportOperationUnits(operations) {
		id, what := workspaceImportOperationNamed(unit[0])
		first := ""
		written := false
		for shapeIndex, shape := range workspaceImportOperationShapes(unit) {
			why, err := apply(fmt.Sprintf("-apart-%d-%d", unitIndex, shapeIndex), shape)
			if err != nil {
				return nil, err
			}
			if why == "" {
				written = true
				break
			}
			if first == "" {
				first = why
			}
		}
		missing[id] = !written
		if first == "" {
			continue
		}
		if unit[0].Row == nil || !written {
			left = append(left, workspaceImportLeftOut{PageID: pageID, ID: id, What: what, Why: first})
			continue
		}
		// A row is there without its values: each it takes goes in, and the
		// others are the places left out.
		cells, err := applyWorkspaceArchiveRowValuesApart(*unit[0].Row, func(name string, row *graphDatabaseRow) (string, error) {
			return apply(fmt.Sprintf("-apart-%d-%s", unitIndex, name), []graphOperation{{Kind: graphOperationKindUpsertRow, Row: row}})
		})
		if err != nil {
			return nil, err
		}
		left = append(left, cells...)
	}
	items = slices.DeleteFunc(slices.Clone(items), func(item workspaceImportStagedItem) bool {
		if item.Operation == nil {
			return true
		}
		id, _ := workspaceImportOperationNamed(*item.Operation)
		return missing[id]
	})
	for index := range items {
		alone := items[index : index+1]
		err := r.app.RunInTransaction(func(txApp core.App) error {
			return workspaceImportArchiveAfterApply(job, pageID, alone)(txApp, pageAuthorization{}, nil)
		})
		if err == nil {
			continue
		}
		why := workspaceImportGraphRefusal(err)
		if refusal := workspaceImportRefusal(err); why == "" && refusal != nil {
			why = firstNonempty(refusal.detail, workspaceImportLeftOutUnread)
		}
		if why == "" {
			return nil, workspaceImportFailureAt(err, "archive-apply-graph")
		}
		id, what := workspaceImportOperationNamed(*alone[0].Operation)
		left = append(left, workspaceImportLeftOut{PageID: pageID, ID: id, What: what, Why: why})
	}
	return left, nil
}

// applyWorkspaceArchiveRowValuesApart writes a row's values and its parent
// item one at a time and returns those it doesn't take.
func applyWorkspaceArchiveRowValuesApart(
	row graphDatabaseRow, apply func(string, *graphDatabaseRow) (string, error),
) ([]workspaceImportLeftOut, error) {
	left := []workspaceImportLeftOut{}
	try := func(name, what string, alone graphDatabaseRow) error {
		why, err := apply(name, &alone)
		if err == nil && why != "" {
			left = append(left, workspaceImportLeftOut{PageID: row.ID, ID: row.ID + "/" + name, What: what, Why: why})
		}
		return err
	}
	properties := make([]string, 0, len(row.Values))
	for propertyID := range row.Values {
		properties = append(properties, propertyID)
	}
	slices.Sort(properties)
	for _, propertyID := range properties {
		alone := row
		alone.SubitemParentID, alone.Values = nil, map[string]graphRowValue{propertyID: row.Values[propertyID]}
		if err := try(propertyID, "value", alone); err != nil {
			return nil, err
		}
	}
	if row.SubitemParentID != nil {
		alone := row
		alone.Values = map[string]graphRowValue{}
		if err := try("parent", "parentItem", alone); err != nil {
			return nil, err
		}
	}
	return left, nil
}

// workspaceImportLeftOutSaidPlaces is how many of an import's left out places
// its answer names; it counts them all.
const workspaceImportLeftOutSaidPlaces = 20

// workspaceImportLeftOutSaidOf is an import's left out places as its answer
// says them once its pages are in, each with its page as its reader opens it;
// nil for none.
func workspaceImportLeftOutSaidOf(
	app core.App, readerID, workspaceID string, left workspaceImportLeftOuts, status string,
) (*workspaceImportLeftOutSaid, error) {
	if left.Count == 0 || status != workspaceImportStatusCompleted {
		return nil, nil
	}
	places := left.Places[:min(len(left.Places), workspaceImportLeftOutSaidPlaces)]
	pageIDs := []string{}
	for _, place := range places {
		if place.PageID != "" && !slices.Contains(pageIDs, place.PageID) {
			pageIDs = append(pageIDs, place.PageID)
		}
	}
	pages, err := workspaceFilePages(app, readerID, workspaceID, pageIDs)
	if err != nil {
		return nil, err
	}
	titles := make(map[string]string, len(pages))
	for _, page := range pages {
		titles[page.ID] = page.Title
	}
	said := &workspaceImportLeftOutSaid{Count: left.Count, Places: make([]workspaceImportLeftOutPlace, 0, len(places))}
	for _, place := range places {
		one := workspaceImportLeftOutPlace{What: place.What, Why: place.Why}
		if title, opens := titles[place.PageID]; opens {
			one.PageID, one.PageTitle = place.PageID, title
		}
		said.Places = append(said.Places, one)
	}
	return said, nil
}

// workspaceImportLeftOutWarning says them in one line, for whoever reads the
// answer without the screen.
func workspaceImportLeftOutWarning(left *workspaceImportLeftOutSaid) string {
	if left == nil {
		return ""
	}
	places := make([]string, 0, len(left.Places))
	for _, place := range left.Places {
		said := place.What
		if place.PageID != "" {
			said = fmt.Sprintf("%s on %q", place.What, firstNonempty(place.PageTitle, place.PageID))
		}
		if place.Why != "" {
			said += " (" + strings.TrimSuffix(place.Why, ".") + ")"
		}
		places = append(places, said)
	}
	more := ""
	if left.Count > len(places) {
		more = fmt.Sprintf("; and %d more", left.Count-len(places))
	}
	return fmt.Sprintf("%d place(s) didn't come in as they were, and are empty or in the nearest shape; everything else came in: %s%s.",
		left.Count, strings.Join(places, "; "), more)
}
