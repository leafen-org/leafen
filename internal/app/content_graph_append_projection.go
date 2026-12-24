package app

import (
	"database/sql"
	"errors"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/reearth/ygo/crdt"
)

type structuralAppendTail struct {
	ID       string `db:"id"`
	Position string `db:"position"`
}

type structuralAppendState struct {
	tailID string
	// tailPlace is the last block's place, after which the next one goes.
	tailPlace string
	fast      bool
}

type structuralAppendProjection struct {
	enabled bool
	states  map[string]structuralAppendState
}

func newStructuralAppendProjection(enabled bool) *structuralAppendProjection {
	return &structuralAppendProjection{
		enabled: enabled,
		states:  map[string]structuralAppendState{},
	}
}

// readsStored says whether insert reads a parent's stored blocks, as it does
// for the first it puts there.
func (projection *structuralAppendProjection) readsStored(parentID string) bool {
	_, loaded := projection.states[parentID]
	return projection.enabled && parentID == "" && !loaded
}

func (projection *structuralAppendProjection) insert(
	app core.App,
	doc *crdt.Doc,
	owner, pageID, blockID, parentID string,
	afterID *string,
	kept string,
) (string, bool, error) {
	if !projection.enabled || parentID != "" {
		return "", false, nil
	}
	state, loaded := projection.states[parentID]
	if !loaded {
		var tail structuralAppendTail
		err := app.DB().NewQuery(`
			SELECT [[id]], [[position]] FROM {{leafen_blocks}}
			WHERE [[owner]] = {:owner} AND [[page_id]] = {:pageId} AND [[parent_id]] = {:parentId}
			ORDER BY [[position]] DESC, [[id]] DESC LIMIT 1
		`).Bind(dbx.Params{
			"owner": owner, "pageId": pageID, "parentId": parentID,
		}).One(&tail)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return "", false, err
		}
		// The last block by place is the last in the order, with a place a
		// next one goes after (content_graph_structure_places.go); the places
		// are no longer one number each, as a block put in among others takes
		// one between its neighbours'.
		state = structuralAppendState{tailID: tail.ID, tailPlace: tail.Position, fast: true}
		array := doc.GetArray(blockOrderRoot(parentID))
		if tail.ID == "" {
			state.fast = array.Len() == 0
		} else if !storedStructuralPlace(tail.Position) || array.Len() == 0 || array.Get(array.Len()-1) != tail.ID {
			state.fast = false
		}
	}
	expectedAfter := ""
	if afterID != nil {
		expectedAfter = *afterID
	}
	if !state.fast || expectedAfter != state.tailID {
		projection.states[parentID] = structuralAppendState{fast: false}
		return "", false, nil
	}
	position, ok := structuralPlaceBetween(state.tailPlace, "")
	if storedStructuralPlace(kept) && kept > state.tailPlace {
		// The place it was given, where it stands after the last block's
		// (content_graph_position_place.go).
		position, ok = kept, true
	}
	if !ok || len(position) > maxStructuralPlaceLength {
		projection.states[parentID] = structuralAppendState{fast: false}
		return "", false, nil
	}
	doc.Transact(func(txn *crdt.Transaction) {
		txn.GetArray(blockOrderRoot(parentID)).Push(txn, []any{blockID})
	})
	state.tailID, state.tailPlace = blockID, position
	projection.states[parentID] = state
	return position, true, nil
}
