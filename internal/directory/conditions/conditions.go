// Package conditions reads what an administrator asks one of the console's
// logs for beyond parameters that must all be met: conditions joined by and or
// by or, and groups of them inside one another, as JSON (LogConditions of the
// drive's contract drive-log-wire.json). Every log takes them alike: the
// drive's and its rules', and the administrators'. A log says which fields of
// an event may be asked for and how, and writes each condition as SQL itself,
// by a text of its own with the value always bound.
package conditions

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	// levels is how far groups go inside one another, the outermost counted;
	// most how many conditions there are in all, and longest how many
	// characters one's value has.
	levels  = 3
	most    = 50
	longest = 1000
)

// Time is a time as the logs keep one.
func Time(at time.Time) string { return at.UTC().Format("2006-01-02T15:04:05.000Z") }

// Asked is how a field may be asked for.
type Asked int

const (
	// Whole is by all of its value: is it, or isn't it.
	Whole Asked = iota
	// Partly is by some of its text too.
	Partly
	// Timed is from a time on or until one, and no other way.
	Timed
)

// Test is one condition: a field, how it is asked for and by what.
type Test struct{ Field, Operator, Value string }

// How a field is asked for, by the names a condition has.
const (
	Is          = "is"
	IsNot       = "is_not"
	Contains    = "contains"
	NotContains = "not_contains"
	After       = "after"
	Before      = "before"
)

// operators are how each is written of a column.
var operators = map[string]string{
	Is: "%s = ?", IsNot: "%s <> ?", Contains: `%s LIKE ? ESCAPE '\'`, NotContains: `%s NOT LIKE ? ESCAPE '\'`, After: "%s >= ?", Before: "%s <= ?",
}

var likeSigns = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

// Of is the test of a column as SQL, with the value it binds.
func (test Test) Of(column string) (string, any) {
	value := test.Value
	if test.Operator == Contains || test.Operator == NotContains {
		value = "%" + likeSigns.Replace(value) + "%"
	}
	return fmt.Sprintf(operators[test.Operator], column), value
}

// Any is that one of the values an event has is as asked, and of what it is
// asked not to be, that none of them is: some is SQL that is true where its
// one %s is of a value, column.
func (test Test) Any(some, column string) (string, any) {
	not := ""
	switch test.Operator {
	case IsNot:
		not, test.Operator = "NOT ", Is
	case NotContains:
		not, test.Operator = "NOT ", Contains
	}
	condition, value := test.Of(column)
	return not + fmt.Sprintf(some, condition), value
}

// Conditions are some read: one, or a group of them.
type Conditions struct {
	test *Test
	join string
	of   []Conditions
}

// All are tests that must every one be met.
func All(tests ...Test) Conditions {
	all := Conditions{join: " AND "}
	for _, test := range tests {
		all.of = append(all.of, Conditions{test: &test})
	}
	return all
}

// And are these and others, all of them met.
func (conditions Conditions) And(others Conditions) Conditions {
	return Conditions{join: " AND ", of: []Conditions{conditions, others}}
}

// Unread is why conditions can't be read, as whoever asked is told.
type Unread string

func (unread Unread) Error() string { return "Invalid value for conditions: " + string(unread) }

func unread(format string, values ...any) error { return Unread(fmt.Sprintf(format, values...)) }

// Read reads what a request asks of a log whose events have fields.
func Read(given string, fields map[string]Asked) (Conditions, error) {
	var asked logConditionsWire
	reading := json.NewDecoder(strings.NewReader(given))
	reading.DisallowUnknownFields()
	if err := reading.Decode(&asked); err != nil || reading.More() {
		return Conditions{}, unread(`it takes {"op": "or", "of": [{"test": {"field": "event_name", "operator": "is", "value": "view"}}]}.`)
	}
	left := most
	return read(asked, fields, 1, &left)
}

func read(asked logConditionsWire, fields map[string]Asked, level int, left *int) (Conditions, error) {
	if asked.Test != nil {
		if asked.Op != "" || asked.Of != nil {
			return Conditions{}, unread("each is a test, or an op with of.")
		}
		if *left--; *left < 0 {
			return Conditions{}, unread("at most %d of them.", most)
		}
		test, err := readTest(Test(*asked.Test), fields)
		return Conditions{test: &test}, err
	}
	join, known := map[string]string{"and": " AND ", "or": " OR "}[asked.Op]
	switch {
	case !known:
		return Conditions{}, unread("a group's op is and or or.")
	case len(asked.Of) == 0:
		return Conditions{}, unread("a group has a condition at least.")
	case level > levels:
		return Conditions{}, unread("groups go at most %d levels inside one another.", levels)
	}
	group := Conditions{join: join}
	for _, each := range asked.Of {
		next := level
		if each.Test == nil {
			next++
		}
		one, err := read(each, fields, next, left)
		if err != nil {
			return Conditions{}, err
		}
		group.of = append(group.of, one)
	}
	return group, nil
}

func readTest(test Test, fields map[string]Asked) (Test, error) {
	asked, known := fields[test.Field]
	if !known {
		return test, unread("there is no field %s.", shortened(test.Field))
	}
	timed, partly := test.Operator == After || test.Operator == Before, test.Operator == Contains || test.Operator == NotContains
	if operators[test.Operator] == "" || timed != (asked == Timed) || partly && asked != Partly {
		return test, unread("%s can't be asked for by %s.", test.Field, shortened(test.Operator))
	}
	if test.Value == "" || utf8.RuneCountInString(test.Value) > longest {
		return test, unread("%s takes a value of at most %d characters.", test.Field, longest)
	}
	if asked == Timed {
		at, err := time.Parse(time.RFC3339, test.Value)
		if err != nil {
			return test, unread("%s takes an RFC 3339 time.", test.Field)
		}
		test.Value = Time(at)
	}
	return test, nil
}

// Each is the same conditions with every test as told says it: one's value
// looked up, or refused.
func (conditions Conditions) Each(told func(Test) (Test, error)) (Conditions, error) {
	if conditions.test != nil {
		test, err := told(*conditions.test)
		return Conditions{test: &test}, err
	}
	all := Conditions{join: conditions.join, of: make([]Conditions, 0, len(conditions.of))}
	for _, each := range conditions.of {
		one, err := each.Each(told)
		if err != nil {
			return Conditions{}, err
		}
		all.of = append(all.of, one)
	}
	return all, nil
}

// SQL is that the conditions are met, with what it binds: each test as met
// writes it. No conditions are met by every event.
func (conditions Conditions) SQL(met func(Test) (string, []any, error)) (string, []any, error) {
	if conditions.test != nil {
		return met(*conditions.test)
	}
	if len(conditions.of) == 0 {
		return "TRUE", nil, nil
	}
	parts, values := make([]string, 0, len(conditions.of)), []any{}
	for _, each := range conditions.of {
		part, bound, err := each.SQL(met)
		if err != nil {
			return "", nil, err
		}
		parts, values = append(parts, part), append(values, bound...)
	}
	return "(" + strings.Join(parts, conditions.join) + ")", values, nil
}

// shortened is a request's word as an answer repeats it.
func shortened(word string) string {
	if runes := []rune(word); len(runes) > 40 {
		return string(runes[:40]) + "…"
	}
	return word
}
