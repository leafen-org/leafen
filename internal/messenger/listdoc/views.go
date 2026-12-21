package listdoc

import (
	"cmp"
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"leafen.org/leafen/internal/messenger/ids"
)

// Item is one of a list's rows: what its cells hold, by their column's ID,
// and what the list itself knows of it.
type Item struct {
	ID        string                     `json:"id"`
	Parent    string                     `json:"parent_record_id,omitempty"`
	Cells     map[string]json.RawMessage `json:"cells"`
	CreatedBy string                     `json:"created_by,omitempty"`
	UpdatedBy string                     `json:"updated_by,omitempty"`
	CreatedAt int64                      `json:"date_created"`
	UpdatedAt int64                      `json:"updated_timestamp"`
	// Position orders the items of a list.
	Position int64 `json:"position"`
	Archived bool  `json:"archived,omitempty"`
}

// Cell is what an item's cell holds, the ones the list fills itself too.
func (item Item) Cell(column Column) json.RawMessage {
	var by any
	switch column.Type {
	case "created_by":
		by = []string{item.CreatedBy}
	case "last_edited_by":
		by = []string{item.UpdatedBy}
	case "created_time":
		by = []int64{item.CreatedAt}
	case "last_edited_time":
		by = []int64{item.UpdatedAt}
	default:
		return item.Cells[column.ID]
	}
	value, _ := json.Marshal(by)
	return value
}

// Filter keeps the items whose cell of a column is as it says.
type Filter struct {
	Column   string   `json:"column_id"`
	Operator string   `json:"operator"`
	Values   []string `json:"values,omitempty"`
}

// Sort orders items by a column.
type Sort struct {
	Column     string `json:"column_id"`
	Descending bool   `json:"descending,omitempty"`
}

// ViewColumn is how a view shows a column.
type ViewColumn struct {
	ID      string `json:"id"`
	Visible bool   `json:"visible"`
	Width   int    `json:"width,omitempty"`
	// Wrap shows a cell's words whole, line after line ("필드 줄 바꿈").
	Wrap bool `json:"should_wrap_text,omitempty"`
}

// View is one way a list is shown to everyone who reads it: as a table or
// as a board, what of it, and in what order.
type View struct {
	ID            string       `json:"id"`
	Name          string       `json:"name"`
	Type          string       `json:"type"`
	AllItems      bool         `json:"is_all_items_view"`
	ShowCompleted bool         `json:"show_completed_items"`
	GroupBy       string       `json:"group_by,omitempty"`
	Filters       []Filter     `json:"filters,omitempty"`
	Any           bool         `json:"any_filter,omitempty"`
	Sorts         []Sort       `json:"sorts,omitempty"`
	Columns       []ViewColumn `json:"columns,omitempty"`
	// StickLeft keeps the items' names in sight as the table scrolls across ("필드 고정").
	StickLeft bool   `json:"stick_column_left,omitempty"`
	CreatedBy string `json:"created_by,omitempty"`
	CreatedAt int64  `json:"date_created"`
}

// AllItems is the view every list has: all of its items, in their order.
func AllItems(by string, at int64) (View, error) {
	id, err := ids.Named("View", 10)
	return View{ID: id, Name: "All items", Type: "table", AllItems: true, ShowCompleted: true, CreatedBy: by, CreatedAt: at}, err
}

var operators = []string{"is", "is_not", "contains", "not_contains", "is_empty", "is_not_empty", "greater", "less"}

// Check checks a view against its list's columns: what it says of a column
// that is gone is dropped.
func (view View) Check(columns []Column) (View, error) {
	if view.Name = strings.TrimSpace(view.Name); view.Name == "" || utf8.RuneCountInString(view.Name) > 60 {
		return view, bad("invalid_view_metadata", "a view's name has 1 to 60 characters")
	}
	view.Type = oneOf(view.Type, "table", "board")
	there := func(id string) bool { _, ok := ColumnOf(columns, id); return ok }
	view.Filters = slices.DeleteFunc(view.Filters, func(filter Filter) bool { return !there(filter.Column) })
	view.Sorts = slices.DeleteFunc(view.Sorts, func(sort Sort) bool { return !there(sort.Column) })
	view.Columns = slices.DeleteFunc(view.Columns, func(column ViewColumn) bool { return !there(column.ID) })
	if !there(view.GroupBy) {
		view.GroupBy = ""
	}
	if len(view.Filters) > MostColumns || len(view.Sorts) > MostColumns || len(view.Columns) > MostColumns {
		return view, bad("invalid_view_metadata", "a view has at most %d filters, sorts and columns", MostColumns)
	}
	for _, filter := range view.Filters {
		if !slices.Contains(operators, filter.Operator) || len(filter.Values) > MostChoices {
			return view, bad("invalid_view_metadata", "%q", filter.Operator)
		}
	}
	return view, nil
}

// Shown are the items a view shows, in its order: subtasks are left out, as
// they are shown under their own item.
func (view View) Shown(items []Item, columns []Column, names Names) []Item {
	shown := []Item{}
	for _, item := range items {
		if view.Shows(item, columns, names) {
			shown = append(shown, item)
		}
	}
	view.Order(shown, columns, names)
	return shown
}

// Shows says whether the view shows an item, wherever it stands.
func (view View) Shows(item Item, columns []Column, names Names) bool {
	completed, tracks := ByType(columns, Completed)
	if item.Parent != "" || tracks && !view.ShowCompleted && len(item.Cells[completed.ID]) > 0 {
		return false
	}
	return view.takes(item, columns, names)
}

// Order puts items in the view's order, those it orders alike as they
// came.
func (view View) Order(items []Item, columns []Column, names Names) {
	for _, sort := range slices.Backward(view.Sorts) {
		column, ok := ColumnOf(columns, sort.Column)
		if !ok {
			continue
		}
		slices.SortStableFunc(items, func(a, b Item) int {
			one, other := a.Cell(column), b.Cell(column)
			// Empty cells stand last, whichever way the rest is sorted.
			if len(one) == 0 || len(other) == 0 {
				return cmp.Compare(min(len(other), 1), min(len(one), 1))
			}
			order := column.compare(one, other, names)
			if sort.Descending {
				return -order
			}
			return order
		})
	}
}

// OrderKey is of an item only what the view's order reads: its own fields
// and the cells of the columns it sorts by.
func (view View) OrderKey(item Item) Item {
	cells := map[string]json.RawMessage{}
	for _, sort := range view.Sorts {
		if cell, ok := item.Cells[sort.Column]; ok {
			cells[sort.Column] = cell
		}
	}
	item.Cells = cells
	return item
}

func (view View) takes(item Item, columns []Column, names Names) bool {
	if len(view.Filters) == 0 {
		return true
	}
	for _, filter := range view.Filters {
		column, ok := ColumnOf(columns, filter.Column)
		if fits := !ok || column.fits(item.Cell(column), filter, names); fits == view.Any {
			return fits
		}
	}
	return !view.Any
}

// fits says whether a cell is as a filter says. A filter still without its
// values keeps everything.
func (column Column) fits(value json.RawMessage, filter Filter, names Names) bool {
	switch filter.Operator {
	case "is_empty":
		return len(value) == 0
	case "is_not_empty":
		return len(value) > 0
	}
	if len(filter.Values) == 0 {
		return true
	}
	switch column.Holds() {
	case "select", "user", "channel", "vote", "attachment", "canvas":
		held := Strings(value)
		some := slices.ContainsFunc(filter.Values, func(wanted string) bool { return slices.Contains(held, wanted) })
		return some == (filter.Operator == "is" || filter.Operator == "contains")
	case "checkbox":
		return (len(value) > 0) == (strings.EqualFold(filter.Values[0], "true") == (filter.Operator == "is"))
	}
	switch filter.Operator {
	case "greater", "less":
		if len(value) == 0 {
			return false
		}
		order := column.against(value, filter.Values[0], names)
		return order > 0 && filter.Operator == "greater" || order < 0 && filter.Operator == "less"
	}
	text, wanted := strings.ToLower(column.Text(value, names)), strings.ToLower(filter.Values[0])
	switch filter.Operator {
	case "is":
		return text == wanted
	case "is_not":
		return text != wanted
	case "contains":
		return strings.Contains(text, wanted)
	default:
		return !strings.Contains(text, wanted)
	}
}

// compare orders two cells of a column: numbers by size, choices in their
// column's order, days by time, the rest by their words.
func (column Column) compare(a, b json.RawMessage, names Names) int {
	if name := column.Holds(); name == "select" {
		return cmp.Compare(column.place(a), column.place(b))
	} else if name == "number" || name == "rating" || name == "" && strings.HasSuffix(column.Type, "_time") {
		return cmp.Compare(size(a), size(b))
	} else if name == "vote" {
		return cmp.Compare(len(Strings(a)), len(Strings(b)))
	}
	return strings.Compare(strings.ToLower(column.Text(a, names)), strings.ToLower(column.Text(b, names)))
}

// against orders a cell beside a word of a filter.
func (column Column) against(value json.RawMessage, word string, names Names) int {
	if name := column.Holds(); name == "number" || name == "rating" {
		wanted, _ := strconv.ParseFloat(word, 64)
		return cmp.Compare(size(value), wanted)
	}
	return strings.Compare(strings.ToLower(column.Text(value, names)), strings.ToLower(word))
}

func size(value json.RawMessage) float64 {
	numbers := []float64{}
	if json.Unmarshal(value, &numbers) != nil || len(numbers) == 0 {
		return 0
	}
	return numbers[0]
}

// place is where a cell's first choice stands among its column's.
func (column Column) place(value json.RawMessage) int {
	picked := Strings(value)
	if len(picked) == 0 || column.Options == nil {
		return len(picked)
	}
	return slices.IndexFunc(column.Options.Choices, func(choice Choice) bool { return choice.Value == picked[0] })
}

// Nested are items with each followed by its subtasks.
func Nested(items []Item) []Item {
	under := map[string][]Item{}
	for _, item := range items {
		if item.Parent != "" {
			under[item.Parent] = append(under[item.Parent], item)
		}
	}
	nested := make([]Item, 0, len(items))
	for _, item := range items {
		if item.Parent == "" {
			nested = append(append(nested, item), under[item.ID]...)
			delete(under, item.ID)
		}
	}
	// A subtask whose item is put away stands alone.
	for _, item := range items {
		if len(under[item.Parent]) > 0 && item.Parent != "" {
			nested = append(nested, item)
		}
	}
	return nested
}
