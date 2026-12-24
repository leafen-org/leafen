// Package listdoc is what a list holds, apart from where it is kept: its
// columns and what a cell of each may hold (the Web API's column types), its
// views — what they show and in what order — and the list written out as CSV
// and read from it.
package listdoc

import (
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"leafen.org/leafen/internal/messenger/ids"
	"leafen.org/leafen/internal/messenger/nameform"
)

// The most a list holds.
const (
	MostRows    = 5000
	MostColumns = 30
	MostViews   = 50
	MostChoices = 100
	MostPicked  = 50
	MostFiles   = 10
	MostText    = 40000
	MostTitle   = 255
)

// Bad is something a list can't hold: the Web API's word for why, and what it
// was.
type Bad struct{ Code, Detail string }

func (bad *Bad) Error() string { return bad.Code + ": " + bad.Detail }

func bad(code, detail string, args ...any) error {
	return &Bad{Code: code, Detail: fmt.Sprintf(detail, args...)}
}

// Choice is one thing a select column's cells may say.
type Choice struct {
	Value string `json:"value"`
	Label string `json:"label"`
	Color string `json:"color,omitempty"`
}

// Options are a column's settings, each for some types only.
type Options struct {
	Choices        []Choice        `json:"choices,omitempty"`
	Format         string          `json:"format,omitempty"`
	Precision      *int            `json:"precision,omitempty"`
	DateFormat     string          `json:"date_format,omitempty"`
	Emoji          string          `json:"emoji,omitempty"`
	EmojiTeam      string          `json:"emoji_team_id,omitempty"`
	Max            int             `json:"max,omitempty"`
	Default        json.RawMessage `json:"default_value_typed,omitempty"`
	ShowMemberName *bool           `json:"show_member_name,omitempty"`
	NotifyUsers    *bool           `json:"notify_users,omitempty"`
}

// Column is one of a list's columns.
type Column struct {
	Key     string   `json:"key"`
	Name    string   `json:"name"`
	Primary bool     `json:"is_primary_column"`
	Type    string   `json:"type"`
	Options *Options `json:"options,omitempty"`
	ID      string   `json:"id"`
}

// The three columns of a list that tracks tasks (todo mode).
const (
	Completed = "todo_completed"
	Assignee  = "todo_assignee"
	DueDate   = "todo_due_date"
)

// holds is the name a cell's value goes by, by its column's type; a type
// missing here is none, one with "" is filled by the list itself.
var holds = map[string]string{
	"text": "rich_text", "rich_text": "rich_text", "message": "message", "number": "number",
	"select": "select", "multi_select": "select", "date": "date", "due_date": "date", DueDate: "date",
	"user": "user", "assignee": "user", Assignee: "user", "attachment": "attachment", "canvas": "canvas",
	"checkbox": "checkbox", "completed": "checkbox", Completed: "checkbox", "email": "email", "phone": "phone",
	"channel": "channel", "rating": "rating", "vote": "vote", "link": "link", "reference": "reference",
	"created_by": "", "last_edited_by": "", "created_time": "", "last_edited_time": "",
}

var (
	colors      = []string{"indigo", "blue", "cyan", "pink", "yellow", "green", "gray", "red", "purple", "orange", "brown"}
	dateFormats = []string{"default", "DD/MM/YYYY", "MM/DD/YYYY", "YYYY/MM/DD", "MMMM DD, YYYY", "DD MMMM YYYY"}
	emojiName   = regexp.MustCompile(`^:` + nameform.Emoji + `:$`)
)

// Holds is the name the column's cells' value goes by, "" for one the list
// fills itself.
func (column Column) Holds() string { return holds[column.Type] }

// Many says whether a cell of the column may hold more than one person,
// channel or choice.
func (column Column) Many() bool {
	if column.Type == "multi_select" || column.Type == Assignee && column.Options == nil {
		return true
	}
	return column.Options != nil && (column.Options.Format == "multi_select" || column.Options.Format == "multi_entity")
}

// Default is the columns a list starts with when none are given: a name.
func Default() []Column {
	return []Column{{Key: "name", Name: "Name", Primary: true, Type: "text"}}
}

// WithTasks are a list's columns with the three that track tasks, those it
// has already kept.
func WithTasks(columns []Column) []Column {
	yes := true
	for _, task := range []Column{
		{Key: Completed, Name: "Completed", Type: Completed},
		{Key: Assignee, Name: "Assignee", Type: Assignee, Options: &Options{Format: "multi_entity", ShowMemberName: &yes, NotifyUsers: &yes}},
		{Key: DueDate, Name: "Due Date", Type: DueDate},
	} {
		if !slices.ContainsFunc(columns, func(column Column) bool { return column.Type == task.Type }) {
			columns = append(columns, task)
		}
	}
	return columns
}

// Columns checks a list's columns and fills in what they left out: an ID
// for a new one, and its type's settings.
func Columns(columns []Column) ([]Column, error) {
	if len(columns) > MostColumns {
		return nil, bad("over_column_maximum", "a list has at most %d columns", MostColumns)
	}
	checked := []Column{}
	keys, once := map[string]bool{}, map[string]bool{}
	primary := 0
	for _, column := range columns {
		column.Key, column.Name = strings.TrimSpace(column.Key), strings.TrimSpace(column.Name)
		if column.Key == "" || column.Name == "" || keys[column.Key] || utf8.RuneCountInString(column.Key) > MostTitle || utf8.RuneCountInString(column.Name) > MostTitle {
			return nil, bad("invalid_schema", "a column needs a key of its own and a name: %q", column.Key)
		}
		keys[column.Key] = true
		if _, known := holds[column.Type]; !known {
			return nil, bad("invalid_column_type", "%q", column.Type)
		}
		if column.Primary {
			if primary++; column.Type != "text" {
				return nil, bad("invalid_primary_column", "the primary column is a text column")
			}
		}
		if column.Type == Completed || column.Type == Assignee || column.Type == DueDate {
			if once[column.Type] {
				return nil, bad("invalid_schema", "a list has one %s column", column.Type)
			}
			once[column.Type] = true
		}
		options, err := column.settings()
		if err != nil {
			return nil, err
		}
		column.Options = options
		if column.ID == "" {
			if column.ID, err = ids.Named("Col", 11); err != nil {
				return nil, err
			}
		}
		checked = append(checked, column)
	}
	if primary != 1 {
		return nil, bad("invalid_primary_column", "a list has one primary column")
	}
	return checked, nil
}

// settings checks a column's options and fills in its type's own.
func (column Column) settings() (*Options, error) {
	given := Options{}
	if column.Options != nil {
		given = *column.Options
	}
	kept := Options{ShowMemberName: given.ShowMemberName, Default: given.Default}
	set := given.ShowMemberName != nil
	switch column.Type {
	case "select", "multi_select":
		set = true
		kept.Format = oneOf(given.Format, "single_select", "multi_select")
		if column.Type == "multi_select" {
			kept.Format = "multi_select"
		}
		if len(given.Choices) > MostChoices {
			return nil, bad("invalid_schema", "a column has at most %d choices", MostChoices)
		}
		values := map[string]bool{}
		for _, choice := range given.Choices {
			if choice.Value == "" {
				value, err := ids.Named("Opt", 8)
				if err != nil {
					return nil, err
				}
				choice.Value = value
			}
			choice.Color = oneOf(choice.Color, "gray", colors...)
			if strings.TrimSpace(choice.Label) == "" || values[choice.Value] {
				return nil, bad("invalid_schema", "each choice of %q needs a label, and a value of its own", column.Name)
			}
			values[choice.Value] = true
			kept.Choices = append(kept.Choices, choice)
		}
	case "user", "channel", "assignee", Assignee:
		set = true
		first := "single_entity"
		if column.Type == Assignee {
			first = "multi_entity"
		}
		kept.Format, kept.NotifyUsers = oneOf(given.Format, first, "single_entity", "multi_entity"), given.NotifyUsers
	case "number":
		if given.Precision != nil {
			if *given.Precision < 0 || *given.Precision > 10 {
				return nil, bad("invalid_schema", "precision is 0 to 10")
			}
			kept.Precision, set = given.Precision, true
		}
	case "date", "due_date", DueDate:
		if given.DateFormat != "" {
			kept.DateFormat, set = oneOf(given.DateFormat, "default", dateFormats...), true
		}
	case "rating", "vote":
		set = true
		first := ":star:"
		if column.Type == "vote" {
			first = ":+1:"
		}
		if kept.Emoji, kept.EmojiTeam = given.Emoji, given.EmojiTeam; !emojiName.MatchString(kept.Emoji) {
			kept.Emoji = first
		}
		if column.Type == "rating" {
			if kept.Max = given.Max; kept.Max < 1 || kept.Max > 10 {
				kept.Max = 5
			}
		}
	}
	if len(kept.Default) > 0 {
		set = true
	}
	if !set {
		return nil, nil
	}
	return &kept, nil
}

// oneOf is a word when it is one of those allowed, the first otherwise.
func oneOf(word, first string, rest ...string) string {
	if slices.Contains(rest, word) {
		return word
	}
	return first
}

// ColumnOf finds a column by its ID.
func ColumnOf(columns []Column, id string) (Column, bool) {
	for _, column := range columns {
		if column.ID == id {
			return column, true
		}
	}
	return Column{}, false
}

// ByType finds the first column of a type.
func ByType(columns []Column, kind string) (Column, bool) {
	for _, column := range columns {
		if column.Type == kind {
			return column, true
		}
	}
	return Column{}, false
}

// Primary is a list's primary column: its items' names.
func Primary(columns []Column) Column {
	for _, column := range columns {
		if column.Primary {
			return column
		}
	}
	return Column{}
}
