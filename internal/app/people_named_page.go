package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strconv"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/reearth/ygo/crdt"
)

// Naming people anew on a page (people_named_here.go), wherever the page
// holds them: its rows' person values and text cells, its text's mentions,
// its blocks' contents, and its databases' properties, views, names and
// descriptions. It is Leafen's own upkeep under the workspace owner's
// authority and no one's edit (contentGraphMutationHooks.LeafenOwn): no page,
// block or row reads as changed by it, no one is told and no automation runs.
// It goes a part of the page at a time, people's edits first between two
// (yieldToPeople), so a database of many rows naming someone holds no one's
// saving for all of them; each part reads what it names again as it is then,
// so one done over names nothing twice.

// A part's rows and blocks are as many as a write of about
// peopleNamedPartTime takes on the server at hand: a slow one took seconds
// for the 200 a fast one writes at once. Each write costs its page's reading
// besides, so none takes fewer than peopleNamedPartLeast.
const (
	peopleNamedPartTime  = 300 * time.Millisecond
	peopleNamedPartLeast = 20
	peopleNamedPartMost  = 200
)

// nextPeopleNamedPart is how many the next part takes, by how long the last
// took for its own: at most twice as many, or half.
func nextPeopleNamedPart(last int, took time.Duration) int {
	next := peopleNamedPartMost
	if took > 0 {
		next = int(int64(last) * int64(peopleNamedPartTime) / int64(took))
	}
	return min(max(next, last/2, peopleNamedPartLeast), last*2, peopleNamedPartMost)
}

// namedPeopleOnPage are a page's rows and blocks that can name the people.
type namedPeopleOnPage struct {
	rows, blocks []string
}

func readNamedPeopleOnPage(app core.App, pageID string, people peopleNamedHere) (namedPeopleOnPage, error) {
	named, params := namedPeopleOnPage{}, dbx.Params{"pageId": pageID}
	if err := app.DB().NewQuery(`SELECT DISTINCT [[row_id]] FROM {{leafen_database_row_values}}
		WHERE [[page_id]] = {:pageId} AND ` + peopleNamedInValueSQL(people) + ` ORDER BY 1`).Bind(params).Column(&named.rows); err != nil {
		return named, err
	}
	err := app.DB().NewQuery(`SELECT [[id]] FROM {{leafen_blocks}} WHERE [[page_id]] = {:pageId} AND ` + people.markedSQL("[[content]]") + ` ORDER BY 1`).
		Bind(params).Column(&named.blocks)
	return named, err
}

// take cuts the next part off, whose lists are never nil.
func (named *namedPeopleOnPage) take(most int) namedPeopleOnPage {
	rows := min(len(named.rows), most)
	blocks := min(len(named.blocks), most-rows)
	part := namedPeopleOnPage{rows: append([]string{}, named.rows[:rows]...), blocks: append([]string{}, named.blocks[:blocks]...)}
	named.rows, named.blocks = named.rows[rows:], named.blocks[blocks:]
	return part
}

// peopleNamedInValueSQL is, in a query of rows' values, whether one can name
// the people: in a person value, or in a text cell's mentions.
func peopleNamedInValueSQL(people peopleNamedHere) string {
	return `([[type]] = '` + graphValueTypePerson + `' AND ` + people.markedSQL("[[value]]") + ` OR [[spans]] != '' AND ` + people.markedSQL("[[spans]]") + `)`
}

// amongSQL keeps a query to the IDs given, or, for nil, to none in
// particular.
func amongSQL(column string, ids []string, params dbx.Params) string {
	if ids == nil {
		return ""
	}
	encoded, _ := json.Marshal(ids) // strings always encode
	params["among"] = string(encoded)
	return ` AND ` + column + ` IN (SELECT [[value]] FROM json_each({:among}))`
}

// namePeopleOnPage names the people here on a page, a part at a time.
// change names this going over the page: one going over it again later, for
// what came to name them since, is another change.
func (p *pocketBaseYgoPersistence) namePeopleOnPage(
	ctx context.Context, system systemJobSubject, change, pageID string, people peopleNamedHere,
) error {
	named, err := readNamedPeopleOnPage(p.app, pageID, people)
	if err != nil {
		return err
	}
	most := peopleNamedPartLeast
	for part := 0; part == 0 || len(named.rows)+len(named.blocks) > 0; part++ {
		yieldToPeople(ctx)
		if err := ctx.Err(); err != nil {
			return err
		}
		began := time.Now()
		if err := p.namePeopleOnPagePart(ctx, system, change+":"+strconv.Itoa(part), pageID, people, named.take(most), part == 0); err != nil {
			return err
		}
		most = nextPeopleNamedPart(most, time.Since(began))
	}
	return nil
}

// namePeopleOnPagePart names them in some of the page's rows and blocks, and
// with the first of them in its text and its databases' settings.
func (p *pocketBaseYgoPersistence) namePeopleOnPagePart(
	ctx context.Context, system systemJobSubject, mutationID, pageID string, people peopleNamedHere, part namedPeopleOnPage, first bool,
) error {
	digest := sha256.Sum256([]byte("people-named\x00" + mutationID))
	stamps, words, documents := []namedPeopleStamp{}, []importedPeopleMentionFormat{}, map[string]*notionYgoDocument{}
	_, err := p.applyContentGraphMutationContext(ctx, system.actorID(), pageID, graphMutationInput{MutationID: mutationID},
		contentGraphMutationHooks{
			SkipRelationPairSync: true, SuppressAutomationEvents: true, SuppressNotifications: true, AllowTrashedPage: true,
			PreserveRowEditStamps: true, KeepTrashedRowsInStep: true, LeafenOwn: true, KeepsEditTime: true,
			Authorize: func(txApp core.App) (pageAuthorization, error) {
				return system.authorizePageBody(txApp, pageID, permissionWorkspaceWrite)
			},
			ResolveRequestHash: func(core.App, pageAuthorization, *crdt.Doc) (string, error) {
				return hex.EncodeToString(digest[:]), nil
			},
			Prepare: func(txApp core.App, authorization pageAuthorization, _ *crdt.Doc) (contentGraphMutationPreparation, error) {
				// Whoever a page rule would open pages to waits (people_rule_waits.go).
				waiting, err := loadPeopleRuleWaiting(txApp, authorization.Workspace.WorkspaceID)
				if err != nil {
					return contentGraphMutationPreparation{}, err
				}
				if err := carryClosingsToAccounts(txApp, authorization.Workspace.WorkspaceID, people, time.Now().UTC().UnixMilli()); err != nil {
					return contentGraphMutationPreparation{}, err
				}
				operations, err := namedPeopleRowOperations(txApp, pageID, people, waiting, part.rows)
				if err != nil {
					return contentGraphMutationPreparation{}, err
				}
				blocks, blockIDs, err := namedPeopleBlockOperations(txApp, pageID, people, waiting, part.blocks)
				if err != nil {
					return contentGraphMutationPreparation{}, err
				}
				operations = append(operations, blocks...)
				if first {
					settings, err := namedPeopleSettingOperations(txApp, pageID, people, waiting)
					if err != nil {
						return contentGraphMutationPreparation{}, err
					}
					operations = append(operations, settings...)
					if words, err = namedPeopleWords(txApp, pageID, people, documents); err != nil {
						return contentGraphMutationPreparation{}, err
					}
				}
				for _, word := range words {
					blockIDs = append(blockIDs, word.BlockID)
				}
				stamps, err = namedPeopleStamps(txApp, operations, blockIDs)
				return contentGraphMutationPreparation{Operations: operations, Deferred: len(operations)+len(words) == 0}, err
			},
			AfterApply: func(txApp core.App, _ pageAuthorization, _ *crdt.Doc) error {
				if len(words) > 0 {
					documents[pageID].doc.Transact(func(transaction *crdt.Transaction) {
						for _, word := range words {
							transaction.GetText(ygoBlockTextRootPrefix+word.BlockID).Format(transaction, word.Index, word.Length, crdt.Attributes{"userId": word.UserID})
						}
					})
					if err := saveNotionYgoDocuments(txApp, leafenSystemAuthorID, documents); err != nil {
						return err
					}
				}
				if err := restoreNamedPeopleStamps(txApp, stamps); err != nil {
					return err
				}
				return carryNamedPersonMentions(txApp, pageID, people)
			},
		})
	return err
}

// namedPeopleWords are the mentions of the people in a page's text, whose
// document is read only when it can hold one.
func namedPeopleWords(
	app core.App, pageID string, people peopleNamedHere, documents map[string]*notionYgoDocument,
) ([]importedPeopleMentionFormat, error) {
	holds := 0
	if err := app.DB().NewQuery(`SELECT ` + peopleNamedInWordsSQL("{:pageId}", people)).Bind(dbx.Params{"pageId": pageID}).Row(&holds); err != nil || holds == 0 {
		return nil, err
	}
	document, err := loadNotionYgoDocument(app, pageID, documents)
	if err != nil {
		return nil, err
	}
	words, _, err := importedPeopleMentionFormats(app, document.doc, pageID, people)
	return words, err
}

// peopleNamedInWordsSQL is, in a query, whether the text of the page the
// expression names can mention one of the people: its stored document, or an
// update since, holds an ID as it is written (importedPeopleMarkedBlobSQL).
func peopleNamedInWordsSQL(page string, people peopleNamedHere) string {
	return `(EXISTS (SELECT 1 FROM {{leafen_ygo_document_states}} [[stored]]
			WHERE [[stored]].[[room]] = ` + page + ` AND ` + people.markedBlobSQL("[[stored]].[[state]]") + `)
		OR EXISTS (SELECT 1 FROM {{leafen_ygo_updates}} [[pending]]
			WHERE [[pending]].[[room]] = ` + page + ` AND ` + people.markedBlobSQL("[[pending]].[[update_blob]]") + `))`
}

// namedPeopleRowOperations name the people here in the person values and
// text cells of a page's rows given: a value that already names one keeps
// them once.
func namedPeopleRowOperations(
	app core.App, pageID string, people peopleNamedHere, waiting peopleRuleWaiting, rowIDs []string,
) ([]graphOperation, error) {
	cells, params := []importedPeopleRowValue{}, dbx.Params{"pageId": pageID}
	if err := app.DB().NewQuery(`
		SELECT [[cell]].*, [[row]].[[data_source_id]], [[row]].[[position]], [[row]].[[subitem_parent_id]]
		FROM (SELECT [[row_id]], [[property_id]], [[type]], [[value]], [[spans]] FROM {{leafen_database_row_values}}
			WHERE [[page_id]] = {:pageId}` + amongSQL("[[row_id]]", rowIDs, params) + ` AND ` + peopleNamedInValueSQL(people) + `) [[cell]]
		JOIN {{leafen_database_rows}} [[row]] ON [[row]].[[id]] = [[cell]].[[row_id]]
		ORDER BY [[cell]].[[row_id]], [[cell]].[[property_id]]
	`).Bind(params).All(&cells); err != nil {
		return nil, err
	}
	operations := []graphOperation{}
	var row *graphDatabaseRow
	for _, cell := range cells {
		value := graphRowValue{Type: cell.Type, Value: json.RawMessage(cell.Value)}
		if cell.Type == graphValueTypePerson {
			named, err := waiting.inDatabase(people, cell.DataSourceID).stored("", cell.Value, false)
			if err != nil {
				return nil, err
			}
			if named == "" {
				continue
			}
			value.Value = json.RawMessage(named)
		} else {
			spans, err := people.spans(cell.Spans)
			if err != nil {
				return nil, err
			}
			if spans == nil {
				continue
			}
			value.Spans = spans
		}
		if row == nil || row.ID != cell.RowID {
			row = &graphDatabaseRow{ID: cell.RowID, DataSourceID: cell.DataSourceID, Position: cell.Position, Values: map[string]graphRowValue{}}
			if parent := cell.SubitemParentID; parent != "" {
				row.SubitemParentID = &parent
			}
			operations = append(operations, graphOperation{Kind: graphOperationKindUpsertRow, Row: row})
		}
		row.Values[cell.PropertyID] = value
	}
	return operations, nil
}
