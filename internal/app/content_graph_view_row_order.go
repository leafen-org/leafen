package app

import (
	"encoding/json"
	"slices"
	"sort"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A view's own order of its rows (databaseViewRowOrderKey) is one list, and
// each row made, copied or dragged in the view writes the whole of it. Two
// people who each put a row somewhere changed nothing of each other's, so it
// merges row by row where a view's other settings merge key by key
// (mergeGraphView): the rows the writer put somewhere go where they put them
// and the rest stay as they stand now. A row both put somewhere goes where
// the later of the two put it.

// rebaseViewRowOrder gives an update of a view whose order changed since its
// writer read it that order as it stands now, with the writer's rows put in
// it. Any other update it gives back as it came.
func rebaseViewRowOrder(app core.App, update graphDatabaseViewUpdate, current databaseViewAuthority) (graphDatabaseViewUpdate, error) {
	stored, err := json.Marshal(map[string]any{databaseViewRowOrderKey: current.Config[databaseViewRowOrderKey]})
	if err != nil {
		return update, err
	}
	base, next, now := parseDatabaseNaturalOrder(string(update.Base.Config)),
		parseDatabaseNaturalOrder(string(update.View.Config)), parseDatabaseNaturalOrder(string(stored))
	for _, order := range []databaseNaturalOrder{base, next, now} {
		if order.Mode == databaseNaturalOrderPosition {
			return update, nil // The database's one order: the view keeps none of its own.
		}
	}
	if slices.Equal(base.Order, next.Order) || slices.Equal(now.Order, base.Order) || slices.Equal(now.Order, next.Order) {
		return update, nil
	}
	shown, err := loadViewOrderShown(app, base, next)
	if err != nil {
		return update, err
	}
	if update.Base.Config, err = withDatabaseViewRowOrder(update.Base.Config, now.Order); err != nil {
		return update, err
	}
	update.View.Config, err = withDatabaseViewRowOrder(update.View.Config, mergeViewRowOrder(base, shown, next, now))
	return update, err
}

// mergeViewRowOrder is the order as it stands (now) with what its writer
// changed: base is the order they read, shown the one the view showed them
// by it, and next the one they want. A row they took out leaves it. One they
// moved, or placed where now has none, goes after the row before it in next
// that nobody moved, and after what others put there since, or first when
// there is none before it: a row made at a table's end stays at its end when
// someone else moves the last one away.
func mergeViewRowOrder(base, shown, next, now databaseNaturalOrder) []string {
	stays := rowsLeftInOrder(shown, next.Order, func(id string) bool { return base.has(id) || now.has(id) })
	stood := rowsLeftInOrder(shown, now.Order, shown.has)
	put, after := map[string][]string{}, ""
	for _, id := range next.Order {
		switch {
		case !stays[id], !base.has(id) && !now.has(id):
			put[after] = append(put[after], id)
		case stood[id]:
			after = id
		}
	}
	merged, waiting := append([]string{}, put[""]...), []string(nil)
	for _, id := range now.Order {
		if stood[id] {
			merged, waiting = append(merged, waiting...), nil
		}
		if stays[id] || !base.has(id) && !next.has(id) {
			merged = append(merged, id)
		}
		if stays[id] && stood[id] {
			waiting = put[id]
		}
	}
	return append(merged, waiting...)
}

func (order databaseNaturalOrder) has(id string) bool {
	_, placed := order.Placed[id]
	return placed
}

// rowsLeftInOrder is those of the rows an order was made of from shown that
// were left as they stood in it: the longest run still in that order.
func rowsLeftInOrder(shown databaseNaturalOrder, order []string, compared func(string) bool) map[string]bool {
	rows, places := []string{}, []int{}
	for _, id := range order {
		if compared(id) {
			rows, places = append(rows, id), append(places, shown.Placed[id])
		}
	}
	left := map[string]bool{}
	for _, index := range longestRisingRun(places) {
		left[rows[index]] = true
	}
	return left
}

// longestRisingRun is the places, by their index, of the longest run that
// rises: the rows of a list left in the order they had.
func longestRisingRun(places []int) []int {
	ends, before := []int{}, make([]int, len(places))
	for index, place := range places {
		length := sort.Search(len(ends), func(at int) bool { return places[ends[at]] >= place })
		before[index] = -1
		if length > 0 {
			before[index] = ends[length-1]
		}
		if length == len(ends) {
			ends = append(ends, index)
		} else {
			ends[length] = index
		}
	}
	run := []int{}
	if len(ends) > 0 {
		for index := ends[len(ends)-1]; index >= 0; index = before[index] {
			run = append(run, index)
		}
	}
	slices.Reverse(run)
	return run
}

// loadViewOrderShown is the order a view showed its writer the rows of next
// in: those it had placed, and the rest after them, newest first
// (databaseNaturalOrder).
func loadViewOrderShown(app core.App, base, next databaseNaturalOrder) (databaseNaturalOrder, error) {
	rest := slices.DeleteFunc(slices.Clone(next.Order), base.has)
	if len(rest) > 1 {
		ids, err := json.Marshal(rest)
		if err != nil {
			return databaseNaturalOrder{}, err
		}
		rows := []struct {
			ID      string `db:"id"`
			Created int64  `db:"created"`
		}{}
		if err := app.DB().NewQuery(`
			SELECT [[row]].[[id]], [[row]].[[created]]
			FROM json_each({:ids}) AS [[wanted]] CROSS JOIN {{leafen_database_rows}} AS [[row]]
			WHERE [[row]].[[id]] = [[wanted]].[[value]]
		`).Bind(dbx.Params{"ids": string(ids)}).All(&rows); err != nil {
			return databaseNaturalOrder{}, err
		}
		order, key := databaseNaturalOrder{Mode: databaseNaturalOrderNewest}, map[string]string{}
		for _, id := range rest {
			key[id] = order.placeOf(storedDatabaseQueryRow{ID: id}).sortKey()
		}
		for _, row := range rows {
			key[row.ID] = order.placeOf(storedDatabaseQueryRow{ID: row.ID, RowCreated: row.Created}).sortKey()
		}
		slices.SortFunc(rest, func(left, right string) int { return strings.Compare(key[left], key[right]) })
	}
	return databaseNaturalOrderOf(append(slices.Clone(base.Order), rest...)), nil
}

func withDatabaseViewRowOrder(config json.RawMessage, order []string) (json.RawMessage, error) {
	settings := map[string]json.RawMessage{}
	if err := json.Unmarshal(config, &settings); err != nil {
		return nil, err
	}
	written, err := json.Marshal(append([]string{}, order...)) // [] where it places none, never null
	if err != nil {
		return nil, err
	}
	settings[databaseViewRowOrderKey] = written
	return json.Marshal(settings)
}
