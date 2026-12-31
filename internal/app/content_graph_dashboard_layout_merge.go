package app

import (
	"encoding/json"
	"slices"
)

// A dashboard's layout is three settings that name each other's places — its
// rows, their heights and its widgets' widths (database_dashboard_widgets.go)
// — and each widget added, moved, sized or taken out writes the whole of it.
// Two people who each put a widget somewhere changed nothing of each other's,
// so it merges widget by widget where a view's other settings merge key by
// key (mergeGraphView): what the writer changed is done to the layout as it
// stands now, and the rest stays. A widget both moved, and a row or a widget
// both sized, is as the later of the two has it. The screens take a step of
// ⌘Z on a layout back by the same rule (web/src/lib/dashboardLayoutStep.ts).

type dashboardLayoutWidget struct {
	id    string
	width float64
}

type dashboardLayoutRow struct {
	height  float64
	widgets []dashboardLayoutWidget
}

type dashboardLayout []dashboardLayoutRow

// dashboardLayoutPlace is where a layout has a widget: its row and its index
// there, its place among all of them, and the sizes it has.
type dashboardLayoutPlace struct {
	row, index, order int
	height, width     float64
}

var dashboardLayoutKeys = []string{"dashboardRows", "dashboardRowHeights", "dashboardWidgetWidths"}

// rebaseDashboardLayout gives an update of a dashboard whose layout changed
// since its writer read it that layout as it stands now, with the writer's
// change done to it. Any other update, and one out of shape, it gives back as
// it came.
func rebaseDashboardLayout(update graphDatabaseViewUpdate, current databaseViewAuthority) (graphDatabaseViewUpdate, error) {
	for _, viewType := range []string{update.Base.Type, update.View.Type, current.Type} {
		if viewType != graphViewTypeDashboard {
			return update, nil
		}
	}
	stored, err := json.Marshal(current.Config)
	if err != nil {
		return update, err
	}
	base, baseRead := readDashboardLayout(update.Base.Config)
	next, nextRead := readDashboardLayout(update.View.Config)
	now, nowRead := readDashboardLayout(stored)
	if !baseRead || !nextRead || !nowRead {
		return update, nil
	}
	standing := map[string]json.RawMessage{}
	if err := json.Unmarshal(stored, &standing); err != nil {
		return update, err
	}
	if update.Base.Config, err = withDashboardLayoutSettings(update.Base.Config, standing); err != nil {
		return update, err
	}
	wanted := standing
	if merged := mergeDashboardLayout(base, next, now); !dashboardLayoutsEqual(merged, now) {
		if wanted, err = merged.settings(); err != nil {
			return update, err
		}
	}
	update.View.Config, err = withDashboardLayoutSettings(update.View.Config, wanted)
	return update, err
}

// mergeDashboardLayout is the layout as it stands (now) with what its writer
// changed: base is the one they read and next the one they want. A widget
// they took out leaves; one they moved or added goes beside the widgets it
// is beside in next, or in a row of its own under the row above it there,
// after what others put there since, and under a row that is full by now. One
// others took out meanwhile stays out, its moves and sizes with it.
func mergeDashboardLayout(base, next, now dashboardLayout) dashboardLayout {
	was, wants, stands := base.places(), next.places(), now.places()
	left := dashboardWidgetsLeftInPlace(next, was)
	merged := dashboardLayout{}
	for _, row := range now {
		row.widgets = slices.DeleteFunc(slices.Clone(row.widgets), func(widget dashboardLayoutWidget) bool {
			_, known := was[widget.id]
			return known && !left[widget.id]
		})
		if len(row.widgets) > 0 {
			merged = append(merged, row)
		}
	}
	for _, row := range next {
		sized := false
		for _, widget := range row.widgets {
			at, stays := merged.places()[widget.id]
			if !left[widget.id] || !stays {
				continue
			}
			if widget.width != was[widget.id].width {
				merged[at.row].widgets[at.index].width = widget.width
			}
			if !sized && row.height != was[widget.id].height {
				merged[at.row].height = row.height
			}
			sized = true
		}
	}
	theirs := func(id string) bool {
		_, known := was[id]
		_, wanted := wants[id]
		return !known && !wanted
	}
	for rowIndex, row := range next {
		for index, widget := range row.widgets {
			before, known := was[widget.id]
			at, standing := stands[widget.id]
			if left[widget.id] || known != standing {
				continue // Where it was, taken out by others, or put back by them already.
			}
			height := row.height
			if known && widget.width == before.width {
				widget.width = at.width
			}
			if known && height == before.height {
				height = at.height
			}
			merged = merged.withWidgetAsIn(next, rowIndex, index, dashboardLayoutRow{height, []dashboardLayoutWidget{widget}}, theirs)
		}
	}
	return merged
}

// withWidgetAsIn is the layout with a widget, given in a row of its own, put
// where model has it at rowIndex and index; what others put there since
// (theirs) stays before it.
func (layout dashboardLayout) withWidgetAsIn(
	model dashboardLayout, rowIndex, index int, alone dashboardLayoutRow, theirs func(string) bool,
) dashboardLayout {
	places, mates := layout.places(), model[rowIndex].widgets
	beside, at := -1, 0
	for offset := index - 1; offset >= 0 && beside < 0; offset-- {
		if place, found := places[mates[offset].id]; found {
			beside, at = place.row, place.index+1
			for at < len(layout[beside].widgets) && theirs(layout[beside].widgets[at].id) {
				at++
			}
		}
	}
	for offset := index + 1; offset < len(mates) && beside < 0; offset++ {
		if place, found := places[mates[offset].id]; found {
			beside, at = place.row, place.index
		}
	}
	if beside >= 0 && len(layout[beside].widgets) < maxDashboardWidgetsPerRow {
		layout[beside].widgets = slices.Insert(slices.Clone(layout[beside].widgets), at, alone.widgets...)
		return layout
	}
	for above := rowIndex - 1; above >= 0 && beside < 0; above-- {
		for _, widget := range model[above].widgets {
			if place, found := places[widget.id]; found {
				beside = max(beside, place.row)
			}
		}
	}
	under := beside + 1
	for under < len(layout) && !slices.ContainsFunc(layout[under].widgets, func(widget dashboardLayoutWidget) bool { return !theirs(widget.id) }) {
		under++
	}
	return slices.Insert(layout, under, alone)
}

// dashboardWidgetsLeftInPlace is those of a layout's widgets a change to it
// left as they stood (was): the longest run still in that order, but for one
// that came to share a row, or no longer shares one, with the one before it.
func dashboardWidgetsLeftInPlace(next dashboardLayout, was map[string]dashboardLayoutPlace) map[string]bool {
	ids, order, rows := []string{}, []int{}, []int{}
	for rowIndex, row := range next {
		for _, widget := range row.widgets {
			if place, known := was[widget.id]; known {
				ids, order, rows = append(ids, widget.id), append(order, place.order), append(rows, rowIndex)
			}
		}
	}
	left, last := map[string]bool{}, -1
	for _, index := range longestRisingRun(order) {
		if last < 0 || (rows[index] == rows[last]) == (was[ids[index]].row == was[ids[last]].row) {
			left[ids[index]], last = true, index
		}
	}
	return left
}

func (layout dashboardLayout) places() map[string]dashboardLayoutPlace {
	places := map[string]dashboardLayoutPlace{}
	for rowIndex, row := range layout {
		for index, widget := range row.widgets {
			places[widget.id] = dashboardLayoutPlace{rowIndex, index, len(places), row.height, widget.width}
		}
	}
	return places
}

func dashboardLayoutsEqual(left, right dashboardLayout) bool {
	return slices.EqualFunc(left, right, func(a, b dashboardLayoutRow) bool {
		return a.height == b.height && slices.Equal(a.widgets, b.widgets)
	})
}

// readDashboardLayout reads a dashboard's settings as its rows, a size left
// out as the default; false for rows, or sizes of them, out of shape, which
// the check of what is stored names (validateGraphDashboardView).
func readDashboardLayout(raw []byte) (dashboardLayout, bool) {
	config := dashboardViewConfig{}
	if len(raw) != 0 && json.Unmarshal(raw, &config) != nil || validateDashboardLayoutSizes(config) != nil {
		return nil, false
	}
	layout := dashboardLayout{}
	for rowIndex, ids := range config.DashboardRows {
		row := dashboardLayoutRow{}
		if config.DashboardRowHeights != nil {
			row.height = config.DashboardRowHeights[rowIndex]
		}
		for index, id := range ids {
			widget := dashboardLayoutWidget{id, 1}
			if config.DashboardWidgetWidths != nil {
				widget.width = config.DashboardWidgetWidths[rowIndex][index]
			}
			row.widgets = append(row.widgets, widget)
		}
		if len(row.widgets) == 0 {
			return nil, false
		}
		layout = append(layout, row)
	}
	return layout, true
}

// settings are the layout as a dashboard keeps it, sizes only where one is
// not the default.
func (layout dashboardLayout) settings() (map[string]json.RawMessage, error) {
	rows, heights, widths := [][]string{}, []float64{}, [][]float64{}
	tall, wide := false, false
	for _, row := range layout {
		ids, shares := []string{}, []float64{}
		for _, widget := range row.widgets {
			ids, shares = append(ids, widget.id), append(shares, widget.width)
			wide = wide || widget.width != 1
		}
		rows, heights, widths = append(rows, ids), append(heights, row.height), append(widths, shares)
		tall = tall || row.height != 0
	}
	settings := map[string]json.RawMessage{}
	for key, value := range map[string]any{
		dashboardLayoutKeys[0]: rows, dashboardLayoutKeys[1]: heights, dashboardLayoutKeys[2]: widths,
	} {
		if len(layout) == 0 || key == dashboardLayoutKeys[1] && !tall || key == dashboardLayoutKeys[2] && !wide {
			continue
		}
		written, err := json.Marshal(value)
		if err != nil {
			return nil, err
		}
		settings[key] = written
	}
	return settings, nil
}

func withDashboardLayoutSettings(raw json.RawMessage, layout map[string]json.RawMessage) (json.RawMessage, error) {
	config := map[string]json.RawMessage{}
	if len(raw) != 0 {
		if err := json.Unmarshal(raw, &config); err != nil {
			return nil, err
		}
	}
	if config == nil {
		config = map[string]json.RawMessage{}
	}
	for _, key := range dashboardLayoutKeys {
		delete(config, key)
		if value, kept := layout[key]; kept {
			config[key] = value
		}
	}
	return json.Marshal(config)
}
