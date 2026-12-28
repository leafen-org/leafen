package app

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A view update names the view as its writer last saw it and the view it
// wants. The server keeps what others changed meanwhile: each field and
// each config key the writer changed takes the writer's value, the rest
// keep their stored value, and a key both changed differently is a
// conflict, but for the view's own order of rows, which merges row by row
// (rebaseViewRowOrder). Settings are compared as the screens read them, so one kept in
// another shape of the same meaning (a filter group without its empty list
// of groups) is no change. A replayed update finds its own values and
// changes nothing. A dashboard's layout merged out of shape is a conflict
// too.

var errGraphViewConflict = graphConflictError(errorCodeGraphViewConflict, "The view settings changed elsewhere. Try again.")

// graphViewMergeMissing stands for a field or key a side does not have.
type graphViewMergeMissing struct{}

func resolveGraphViewUpdates(app core.App, pageID string, operations []graphOperation) ([]graphOperation, error) {
	resolved := operations
	copied := false
	for index, operation := range operations {
		if operation.Kind != graphOperationKindUpdateView {
			continue
		}
		update := operation.ViewUpdate
		if update == nil || update.View.ID == "" || update.Base.ID != update.View.ID {
			return nil, graphContentRefused("Check the database view.", fmt.Sprintf("operations[%d].viewUpdate is {\"view\": the view as it is to be, \"base\": the same view, by its id, as it was read}", index))
		}
		current, exists, err := loadDatabaseViewRecord(app, pageID, update.View.ID)
		if err != nil {
			return nil, err
		}
		if !exists {
			return nil, errGraphViewConflict
		}
		rebased, err := rebaseViewRowOrder(app, *update, current)
		if err != nil {
			return nil, err
		}
		merged, err := mergeGraphView(rebased.Base, rebased.View, current)
		if err != nil {
			return nil, err
		}
		if !copied {
			resolved, copied = append([]graphOperation(nil), operations...), true
		}
		resolved[index] = graphOperation{Kind: graphOperationKindUpsertView, View: &merged}
	}
	return resolved, nil
}

func mergeGraphView(base, next graphDatabaseView, current databaseViewAuthority) (graphDatabaseView, error) {
	baseConfig, err := databaseJSONObject(base.Config)
	if err != nil {
		return graphDatabaseView{}, graphValueAt(err, "viewUpdate.base.config")
	}
	nextConfig, err := databaseJSONObject(next.Config)
	if err != nil {
		return graphDatabaseView{}, graphValueAt(err, "viewUpdate.view.config")
	}
	merged := graphDatabaseView{ID: next.ID}
	fields := []struct {
		target              *string
		base, next, current string
	}{
		{&merged.DataSourceID, base.DataSourceID, next.DataSourceID, current.DataSourceID},
		{&merged.ContainerID, base.ContainerID, next.ContainerID, current.ContainerID},
		{&merged.Type, base.Type, next.Type, current.Type},
		{&merged.Name, base.Name, next.Name, current.Name},
		{&merged.Position, base.Position, next.Position, current.Position},
	}
	for _, field := range fields {
		takeNext, err := graphViewMergeTakesNext(field.base, field.next, field.current)
		if err != nil {
			return graphDatabaseView{}, err
		}
		*field.target = field.current
		if takeNext {
			*field.target = field.next
		}
	}
	// Each side's settings are compared as the screens read them
	// (databaseViewConfigRead), and the one taken is kept as it was written.
	read := [3]map[string]any{
		databaseViewConfigRead(baseConfig), databaseViewConfigRead(nextConfig), databaseViewConfigRead(current.Config),
	}
	config := map[string]any{}
	looks := false
	keys := map[string]struct{}{}
	for _, values := range []map[string]any{baseConfig, nextConfig, current.Config} {
		for key := range values {
			keys[key] = struct{}{}
		}
	}
	for key := range keys {
		takeNext, err := graphViewMergeTakesNext(graphViewMergeValue(read[0], key), graphViewMergeValue(read[1], key),
			graphViewMergeValue(read[2], key))
		if err != nil {
			return graphDatabaseView{}, err
		}
		value := graphViewMergeValue(current.Config, key)
		if takeNext {
			value = graphViewMergeValue(nextConfig, key)
			looks = looks || viewLookKey(key)
		}
		if _, missing := value.(graphViewMergeMissing); !missing {
			config[key] = value
		}
	}
	if looks {
		dropOfficialViewGivenGroups(config)
	}
	if merged.Config, err = json.Marshal(config); err != nil {
		return graphDatabaseView{}, err
	}
	// A dashboard's rows and their sizes are one layout: the writer's rows
	// kept with sizes someone gave other rows meanwhile is a conflict, not
	// a layout anyone asked for.
	if validateDashboardLayoutSizes(parseDashboardViewConfig(next.Config)) == nil &&
		validateDashboardLayoutSizes(parseDashboardViewConfig(merged.Config)) != nil {
		return graphDatabaseView{}, errGraphViewConflict
	}
	return merged, nil
}

func graphViewMergeValue(values map[string]any, key string) any {
	if value, found := values[key]; found {
		return value
	}
	return graphViewMergeMissing{}
}

// graphViewMergeTakesNext tells whether the writer's value goes: not where
// the writer changed nothing (the kept value stays), yes where only the
// writer changed it, and a conflict where both changed it differently.
func graphViewMergeTakesNext(base, next, current any) (bool, error) {
	switch {
	case graphViewValuesEqual(base, next):
		return false, nil
	case graphViewValuesEqual(current, base), graphViewValuesEqual(current, next):
		return true, nil
	default:
		return false, errGraphViewConflict
	}
}

func graphViewValuesEqual(left, right any) bool {
	_, leftMissing := left.(graphViewMergeMissing)
	_, rightMissing := right.(graphViewMergeMissing)
	if leftMissing || rightMissing {
		return leftMissing == rightMissing
	}
	leftJSON, leftErr := json.Marshal(left)
	rightJSON, rightErr := json.Marshal(right)
	return leftErr == nil && rightErr == nil && bytes.Equal(leftJSON, rightJSON)
}

func isGraphViewConflict(err error) bool {
	return errors.Is(err, errGraphViewConflict)
}
