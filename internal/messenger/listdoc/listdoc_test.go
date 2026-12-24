package listdoc

import (
	"bytes"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
)

func columns(t *testing.T, given string) []Column {
	t.Helper()
	list := []Column{}
	if err := json.Unmarshal([]byte(given), &list); err != nil {
		t.Fatal(err)
	}
	checked, err := Columns(list)
	if err != nil {
		t.Fatal(err)
	}
	return checked
}

const everyType = `[{"key":"title","name":"Title","type":"text","is_primary_column":true},
	{"key":"rank","name":"Ranking","type":"number","options":{"precision":2}},
	{"key":"status","name":"Status","type":"select","options":{"choices":[{"value":"todo","label":"To do","color":"red"},{"value":"done","label":"Done","color":"nocolor"}]}},
	{"key":"labels","name":"Labels","type":"multi_select","options":{"choices":[{"value":"p0","label":"P0"},{"value":"p1","label":"P1"}]}},
	{"key":"due","name":"Due","type":"date"},{"key":"owner","name":"Owner","type":"user"},{"key":"ready","name":"Ready?","type":"checkbox"},
	{"key":"email","name":"Email","type":"email"},{"key":"phone","name":"Phone","type":"phone"},{"key":"stars","name":"Stars","type":"rating","options":{"emoji":":star:","max":5}},
	{"key":"site","name":"Site","type":"link"},{"key":"made","name":"Made","type":"created_time"}]`

// TestColumns checks what the Web API's create refuses of a schema, and what a
// column's settings are filled in with.
func TestColumns(t *testing.T) {
	list := columns(t, everyType)
	for _, column := range list {
		if !strings.HasPrefix(column.ID, "Col") {
			t.Fatalf("no ID: %+v", column)
		}
	}
	status, labels := list[2], list[3]
	if status.Options.Format != "single_select" || status.Options.Choices[1].Color != "gray" || labels.Options.Format != "multi_select" || !labels.Many() || status.Many() {
		t.Fatalf("settings: %+v %+v", status.Options, labels.Options)
	}
	if tasks := WithTasks(list); len(tasks) != len(list)+3 || len(WithTasks(tasks)) != len(tasks) {
		t.Fatalf("task columns: %d", len(tasks))
	}
	for given, code := range map[string]string{
		`[{"key":"a","name":"A","type":"text"}]`:                                                               "invalid_primary_column",
		`[{"key":"a","name":"A","type":"number","is_primary_column":true}]`:                                    "invalid_primary_column",
		`[{"key":"a","name":"A","type":"text","is_primary_column":true},{"key":"a","name":"B","type":"date"}]`: "invalid_schema",
		`[{"key":"a","name":"A","type":"text","is_primary_column":true},{"key":"b","name":"B","type":"shoe"}]`: "invalid_column_type",
	} {
		one := []Column{}
		_ = json.Unmarshal([]byte(given), &one)
		_, err := Columns(one)
		bad := &Bad{}
		if !errors.As(err, &bad) || bad.Code != code {
			t.Errorf("%s: %v, want %s", given, err, code)
		}
	}
}

// TestCells checks what each kind of column takes and refuses.
func TestCells(t *testing.T) {
	list := columns(t, everyType)
	byKey := map[string]Column{}
	for _, column := range list {
		byKey[column.Key] = column
	}
	places := Places{Message: func(string) (string, string, string) { return "", "", "" }}
	for _, test := range []struct{ key, given, kept, code string }{
		{"title", `{"text":"Write it"}`, `[{"elements":[{"elements":[{"text":"Write it","type":"text"}],"type":"rich_text_section"}],"type":"rich_text"}]`, ""},
		{"title", `{"text":" "}`, "", ""},
		{"title", `{"rich_text":[{"type":"rich_text","elements":[{"type":"rich_text_section","elements":[{"type":"link","url":"javascript:1"}]}]}]}`, "", "invalid_text_block"},
		{"rank", `{"number":[3.5]}`, `[3.5]`, ""},
		{"rank", `{"number":[]}`, "", ""},
		{"rank", `{"select":["todo"]}`, "", "invalid_input_type"},
		{"status", `{"select":["done"]}`, `["done"]`, ""},
		{"status", `{"select":["gone"]}`, "", "invalid_option_id"},
		{"status", `{"select":["todo","done"]}`, "", "over_cell_fields_limit"},
		{"labels", `{"select":["p0","p1","p0"]}`, `["p0","p1"]`, ""},
		{"due", `{"date":["2026-12-13"]}`, `["2026-12-13"]`, ""},
		{"due", `{"date":["2026-12-13:2026-12-15"]}`, `["2026-12-13:2026-12-15"]`, ""},
		{"due", `{"date":["2026-12-32"]}`, "", "invalid_date"},
		{"due", `{"timestamp":[1797120000]}`, `["2026-12-13"]`, ""},
		{"ready", `{"checkbox":true}`, `true`, ""},
		{"ready", `{"checkbox":false}`, "", ""},
		{"email", `{"email":["a@example.com"]}`, `["a@example.com"]`, ""},
		{"email", `{"email":["nobody"]}`, "", "invalid_email"},
		{"phone", `{"phone":["+1-555-123-4567"]}`, `["+1-555-123-4567"]`, ""},
		{"phone", `{"phone":["call me"]}`, "", "invalid_phone_number"},
		{"stars", `{"rating":[4]}`, `[4]`, ""},
		{"stars", `{"rating":[6]}`, "", "invalid_input_type"},
		{"site", `{"link":[{"original_url":"https://example.com/","display_name":"Example"}]}`, `[{"originalUrl":"https://example.com/","displayName":"Example"}]`, ""},
		{"site", `{"link":[{"original_url":"file:///etc"}]}`, "", "invalid_link"},
		{"made", `{"timestamp":[1]}`, "", "uneditable_column"},
	} {
		given := map[string]json.RawMessage{}
		if err := json.Unmarshal([]byte(test.given), &given); err != nil {
			t.Fatal(err)
		}
		value, err := byKey[test.key].Read(given, places)
		code, bad := "", &Bad{}
		if errors.As(err, &bad) {
			code = bad.Code
		} else if err != nil {
			t.Fatal(err)
		}
		if string(value) != test.kept || code != test.code {
			t.Errorf("%s %s: %s %q, want %s %q", test.key, test.given, value, code, test.kept, test.code)
		}
	}
}

// TestView checks a view's filters, its order and what it leaves out.
func TestView(t *testing.T) {
	list := WithTasks(columns(t, everyType))
	list, err := Columns(list)
	if err != nil {
		t.Fatal(err)
	}
	id := func(key string) string {
		return list[slices.IndexFunc(list, func(column Column) bool { return column.Key == key })].ID
	}
	item := func(name, parent string, cells map[string]string) Item {
		kept := map[string]json.RawMessage{}
		for key, value := range cells {
			kept[id(key)] = json.RawMessage(value)
		}
		return Item{ID: name, Parent: parent, Cells: kept}
	}
	items := []Item{
		item("a", "", map[string]string{"rank": `[2]`, "status": `["done"]`}),
		item("b", "", map[string]string{"rank": `[10]`, "status": `["todo"]`, Completed: "true"}),
		item("c", "", map[string]string{"status": `["todo"]`}),
		item("d", "", map[string]string{"rank": `[1]`, "status": `["todo"]`}),
		item("e", "d", map[string]string{"rank": `[0]`}),
	}
	shown := func(view View) string {
		names := []string{}
		for _, one := range view.Shown(items, list, Names{}) {
			names = append(names, one.ID)
		}
		return strings.Join(names, "")
	}
	for want, view := range map[string]View{
		"abcd": {ShowCompleted: true},
		"acd":  {},
		"dabc": {ShowCompleted: true, Sorts: []Sort{{Column: id("rank")}}},
		"badc": {ShowCompleted: true, Sorts: []Sort{{Column: id("rank"), Descending: true}}},
		"bcda": {ShowCompleted: true, Sorts: []Sort{{Column: id("status")}}},
		"bcd":  {ShowCompleted: true, Filters: []Filter{{Column: id("status"), Operator: "is", Values: []string{"todo"}}}},
		"a":    {ShowCompleted: true, Filters: []Filter{{Column: id("status"), Operator: "is_not", Values: []string{"todo"}}}},
		"c":    {ShowCompleted: true, Filters: []Filter{{Column: id("rank"), Operator: "is_empty"}}},
		"b":    {ShowCompleted: true, Filters: []Filter{{Column: id("rank"), Operator: "greater", Values: []string{"2"}}, {Column: id("status"), Operator: "is", Values: []string{"todo"}}}},
		"ab":   {ShowCompleted: true, Any: true, Filters: []Filter{{Column: id("rank"), Operator: "greater", Values: []string{"5"}}, {Column: id("status"), Operator: "is", Values: []string{"done"}}}},
	} {
		if got := shown(view); got != want {
			t.Errorf("%+v: %s, want %s", view, got, want)
		}
	}
	if nested := Nested(append([]Item{items[4]}, items[:4]...)); nested[4].ID != "e" || nested[3].ID != "d" {
		t.Errorf("a subtask doesn't come after its item: %+v", nested)
	}
}

// TestCSV writes a list and reads it as another, whose columns take the
// types their cells fit.
func TestCSV(t *testing.T) {
	list, rows, err := ReadCSV(strings.NewReader("\xef\xbb\xbfTask,Count,When,Ready,Notes\nWrite,\"1,200\",2026-12-13,TRUE,=1+1\nRead,3,,FALSE,\n"))
	if err != nil {
		t.Fatal(err)
	}
	kinds := []string{}
	for _, column := range list {
		kinds = append(kinds, column.Type)
	}
	if strings.Join(kinds, " ") != "text number date checkbox text" || list[0].Name != "Task" || !list[0].Primary {
		t.Fatalf("columns: %v %+v", kinds, list[0])
	}
	items := []Item{}
	for _, row := range rows {
		items = append(items, Item{Cells: row})
	}
	var written bytes.Buffer
	if err := WriteCSV(&written, list, items, Names{}); err != nil {
		t.Fatal(err)
	}
	if want := "Task,Count,When,Ready,Notes\nWrite,1200,2026-12-13,TRUE,'=1+1\nRead,3,,,\n"; written.String() != want {
		t.Fatalf("%q, want %q", written.String(), want)
	}
}
