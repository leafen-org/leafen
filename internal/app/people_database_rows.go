package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"maps"
	"slices"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/reearth/ygo/crdt"
)

// People's rows are written a turn at a time, each turn a change of its own:
// a workspace's first rows, or every row as what they say changes, can be
// tens of thousands, and the one write connection was theirs until the last
// of them was in (measured: ten thousand members' first rows held every other
// write for over a minute on a small server, each refused as busy after ten
// seconds, and a command on the server's data with them). Between two turns
// people's edits go first (yieldToPeople).

// peopleRowsPerTurn is how many rows one turn writes: a fraction of a second
// on a small server.
const peopleRowsPerTurn = 32

// errPeopleRowsUpToDate ends a turn whose rows another run wrote meanwhile;
// nothing of it is kept.
var errPeopleRowsUpToDate = errors.New("people rows: up to date")

// peopleRows brings a People database's rows up to its people.
type peopleRows struct {
	database peopleDatabase
	// What People kept before it was a database, and the properties it has of it.
	move  peopleDatabaseMove
	owned map[string]bool
	// When each person's row was made.
	madeAt map[string]peopleRowMade
	// Who made the changes its automations hear of; quiet, they hear of none.
	actors map[string]string
	quiet  bool
}

// peopleRowWrite is a person's row to make or change, and what the
// database's automations hear of it.
type peopleRowWrite struct {
	operation graphOperation
	event     peopleRowEvent
}

// writes are the rows of people that don't say what they should yet, in
// people's order.
func (rows peopleRows) writes(people []peoplePerson, kept map[string]peopleRowKept) []peopleRowWrite {
	writes := []peopleRowWrite{}
	for _, person := range people {
		want := peopleRowValues(rows.database, person)
		row, has := kept[person.UserID]
		if !has {
			row = peopleRowKept{RowID: peopleRowID(rows.database.WorkspaceID, person.UserID),
				Position: peopleRowPosition(rows.madeAt[person.UserID].Created, person.UserID)}
			peopleMovedRowValues(rows.move, person.UserID, rows.owned, want)
		} else {
			maps.DeleteFunc(want, func(id string, value graphRowValue) bool { return string(row.Values[id]) == string(value.Value) })
			if len(want) == 0 {
				continue
			}
		}
		writes = append(writes, peopleRowWrite{
			operation: graphOperation{Kind: graphOperationKindUpsertRow, Row: &graphDatabaseRow{
				ID: row.RowID, DataSourceID: rows.database.DataSourceID, Position: row.Position, Values: want,
			}},
			event: peopleRowEvent{UserID: person.UserID, RowID: row.RowID, Added: !has, Changed: slices.Collect(maps.Keys(want))},
		})
	}
	return writes
}

// bring writes the rows, a turn after another until ctx ends; the first is
// written whatever it took to find them, all there are in most workspaces.
func (rows peopleRows) bring(ctx context.Context, app core.App, writes []peopleRowWrite) error {
	written := 0
	for turn := range slices.Chunk(writes, peopleRowsPerTurn) {
		if err := ctx.Err(); err != nil && written > 0 {
			return err
		}
		yieldToPeople(ctx)
		userIDs := make([]string, 0, len(turn))
		for _, write := range turn {
			userIDs = append(userIDs, write.event.UserID)
		}
		if err := rows.write(app, userIDs); err != nil && !errors.Is(err, errPeopleRowsUpToDate) {
			return err
		}
		written += len(turn)
	}
	return nil
}

// write writes these people's rows as the server, names the rows it made
// the people's, made by the server when they joined, and sets off the
// database's automations with them. What each row says is read again in the
// turn: a person changed, or another run wrote their row, since it was found.
func (rows peopleRows) write(app core.App, userIDs []string) error {
	database := rows.database
	persistence, ok := app.Store().Get(ygoPersistenceStoreKey).(*pocketBaseYgoPersistence)
	if !ok {
		return errors.New("people database: no page store")
	}
	workspace, err := app.FindRecordById(workspacesCollection, database.WorkspaceID)
	if err != nil {
		return err
	}
	// Each turn is a change of its own: the same values written again later are written again.
	hash := peopleDigest("people-rows", database.WorkspaceID, newPageID())
	ctx, cancel := context.WithTimeout(context.Background(), peopleSyncTimeout)
	defer cancel()
	writes := []peopleRowWrite{}
	// The rows the server writes are a version of People that is Leafen's, not
	// its owner's (contentGraphMutationHooks.LeafenOwn).
	_, err = persistence.applyContentGraphMutationContext(ctx, workspacePermissionOwnerID(workspace), database.PageID,
		graphMutationInput{MutationID: "people-rows:" + hash[:32]},
		contentGraphMutationHooks{
			SuppressNotifications: true, SuppressAutomationEvents: true, PreserveRowEditStamps: true, LeafenOwn: true,
			ResolveRequestHash: func(core.App, pageAuthorization, *crdt.Doc) (string, error) { return hash, nil },
			Prepare: func(txApp core.App, _ pageAuthorization, _ *crdt.Doc) (contentGraphMutationPreparation, error) {
				people, err := loadPeopleForRows(txApp, database.WorkspaceID, userIDs)
				if err != nil {
					return contentGraphMutationPreparation{}, err
				}
				kept, err := loadPeopleRowValues(txApp, database, userIDs)
				if err != nil {
					return contentGraphMutationPreparation{}, err
				}
				if writes = rows.writes(people, kept); len(writes) == 0 {
					return contentGraphMutationPreparation{}, errPeopleRowsUpToDate
				}
				operations := make([]graphOperation, 0, len(writes))
				for _, write := range writes {
					operations = append(operations, write.operation)
				}
				return contentGraphMutationPreparation{Operations: operations}, nil
			},
			AfterApply: func(txApp core.App, place pageAuthorization, _ *crdt.Doc) error {
				events := make([]peopleRowEvent, 0, len(writes))
				for _, write := range writes {
					events = append(events, write.event)
					if !write.event.Added {
						continue
					}
					if err := stampPeopleRowMade(txApp, database.WorkspaceID, write.event.UserID, rows.madeAt[write.event.UserID]); err != nil {
						return err
					}
				}
				if rows.quiet {
					return nil
				}
				return admitPeopleRowAutomationEvents(txApp, place, database, events, rows.actors)
			},
		})
	return err
}

// loadPeopleForRows reads everyone People lists in a workspace as their rows
// show them, or those of userIDs, in the order userIDs have, else by ID.
func loadPeopleForRows(app core.App, workspaceID string, userIDs []string) ([]peoplePerson, error) {
	params := dbx.Params{"workspaceId": workspaceID, "ownerId": peopleWorkspaceOwner(app, workspaceID), "readerId": ""}
	shown := ` AND NOT ` + integrationAccountSQL("[[user]].[[id]]")
	if userIDs != nil {
		shown += ` AND [[user]].[[id]] IN (SELECT [[value]] FROM json_each({:userIds}))`
		encoded, _ := json.Marshal(userIDs)
		params["userIds"] = string(encoded)
	}
	people := []peoplePerson{}
	if err := app.DB().NewQuery(peopleDirectorySQL(shown) + ` ORDER BY [[person]].[[user_id]]`).Bind(params).All(&people); err != nil {
		return nil, err
	}
	if userIDs != nil {
		slices.SortStableFunc(people, func(left, right peoplePerson) int {
			return slices.Index(userIDs, left.UserID) - slices.Index(userIDs, right.UserID)
		})
	}
	return people, nil
}

type peopleRowKept struct {
	RowID, Position string
	Values          map[string]json.RawMessage
}

// loadPeopleRowValues reads each person's row, or those of userIDs, and the
// values the server keeps in it.
func loadPeopleRowValues(app core.App, database peopleDatabase, userIDs []string) (map[string]peopleRowKept, error) {
	stored := []struct {
		UserID     string         `db:"user_id"`
		RowID      string         `db:"row_id"`
		Position   sql.NullString `db:"position"`
		PropertyID sql.NullString `db:"property_id"`
		Value      sql.NullString `db:"value"`
	}{}
	params := dbx.Params{"workspaceId": database.WorkspaceID, "name": database.NamePropertyID, "about": database.AboutPropertyID,
		"membership": database.MembershipPropertyID, "person": database.PersonPropertyID}
	asked := ""
	if userIDs != nil {
		asked = ` AND [[person]].[[user_id]] IN (SELECT [[value]] FROM json_each({:userIds}))`
		encoded, _ := json.Marshal(userIDs)
		params["userIds"] = string(encoded)
	}
	if err := app.DB().NewQuery(`SELECT [[person]].[[user_id]], [[person]].[[row_id]], [[row]].[[position]], [[value]].[[property_id]], [[value]].[[value]]
		FROM {{leafen_workspace_people_rows}} [[person]]
		LEFT JOIN {{leafen_database_rows}} [[row]] ON [[row]].[[id]] = [[person]].[[row_id]]
		LEFT JOIN {{leafen_database_row_values}} [[value]] ON [[value]].[[row_id]] = [[person]].[[row_id]]
			AND [[value]].[[property_id]] IN ({:name}, {:about}, {:membership}, {:person})
		WHERE [[person]].[[workspace_id]] = {:workspaceId}` + asked).Bind(params).All(&stored); err != nil {
		return nil, err
	}
	kept := map[string]peopleRowKept{}
	for _, row := range stored {
		entry, has := kept[row.UserID]
		if !has {
			entry = peopleRowKept{RowID: row.RowID, Position: row.Position.String, Values: map[string]json.RawMessage{}}
		}
		if row.PropertyID.Valid {
			entry.Values[row.PropertyID.String] = json.RawMessage(row.Value.String)
		}
		kept[row.UserID] = entry
	}
	return kept, nil
}
