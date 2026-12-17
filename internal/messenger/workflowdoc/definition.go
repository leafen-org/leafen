// Package workflowdoc is what a workflow says, apart from where it is kept
// and who runs it: what starts it, its steps in their order — some holding
// steps of their own, a branch's and a repeat's — and the values one step
// hands to the next.
package workflowdoc

import (
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// The most a workflow holds.
const (
	MostSteps     = 100
	MostBranches  = 15
	MostQuestions = 25
	MostChannels  = 20
	MostRepeats   = 100
	MostVariables = 20
	MostButtons   = 5
	MostTitle     = 70
	MostAbout     = 72
)

// Bad is something a workflow can't say: the step it is in ("" for its
// start), a word for why, and what it was.
type Bad struct{ Step, Code, Detail string }

func (bad *Bad) Error() string { return bad.Code + ": " + bad.Detail }

func bad(step, code, detail string, args ...any) error {
	return &Bad{Step: step, Code: code, Detail: fmt.Sprintf(detail, args...)}
}

// Definition is a workflow: what starts it and what it does then.
type Definition struct {
	Trigger Trigger `json:"trigger"`
	Steps   []Step  `json:"steps"`
}

// What starts a workflow.
const (
	Link     = "link"
	Schedule = "schedule"
	Webhook  = "webhook"
	Reaction = "reaction"
	Keyword  = "keyword"
	Joined   = "joined"
	ListItem = "list_item"
)

// Trigger is what starts a workflow, with the settings of its kind.
type Trigger struct {
	Type string `json:"type,omitempty"`
	// A schedule: when it first starts ("2026-12-14T08:00" in its time
	// zone), and how it comes again — once, daily, weekdays, weekly (on
	// Days), monthly, yearly.
	Start string   `json:"start,omitempty"`
	Zone  string   `json:"tz,omitempty"`
	Every string   `json:"every,omitempty"`
	Days  []string `json:"days,omitempty"`
	// A web request: the values that come with it, each its name and type.
	Variables []Variable `json:"variables,omitempty"`
	// Where a reaction, a message with words, or someone joining is
	// watched for.
	Channels []string `json:"channels,omitempty"`
	Emoji    string   `json:"emoji,omitempty"`
	// Once starts it at a message's first such reaction alone.
	Once bool `json:"once,omitempty"`
	// A message holds every word of one of the groups.
	Groups [][]string `json:"groups,omitempty"`
	// A list's item made or changed, or a column of it set to something.
	List   string `json:"list,omitempty"`
	On     string `json:"on,omitempty"`
	Column string `json:"column,omitempty"`
	Equals string `json:"equals,omitempty"`
}

// Variable is a value a web request brings.
type Variable struct {
	Key  string `json:"key"`
	Type string `json:"type"`
}

// Step is one thing a workflow does, with what it is told (Inputs) and the
// steps within it.
type Step struct {
	ID       string                     `json:"id"`
	Type     string                     `json:"type"`
	Inputs   map[string]json.RawMessage `json:"inputs,omitempty"`
	Branches []Branch                   `json:"branches,omitempty"`
	Steps    []Step                     `json:"steps,omitempty"`
}

// Branch is one way a workflow may go on: the first whose conditions hold,
// the last one without any being for the rest.
type Branch struct {
	ID         string      `json:"id"`
	Name       string      `json:"name,omitempty"`
	Color      string      `json:"color,omitempty"`
	Any        bool        `json:"any,omitempty"`
	Conditions []Condition `json:"conditions,omitempty"`
	Steps      []Step      `json:"steps,omitempty"`
}

// Condition asks something of a value: that of Variable beside Value, which
// may hold values too.
type Condition struct {
	Variable string `json:"variable"`
	Operator string `json:"operator"`
	Value    string `json:"value,omitempty"`
}

// Question is one question of a form.
type Question struct {
	ID       string   `json:"id"`
	Label    string   `json:"label"`
	Type     string   `json:"type"`
	Hint     string   `json:"hint,omitempty"`
	Required bool     `json:"required,omitempty"`
	Options  []string `json:"options,omitempty"`
}

// Button is one of a message's buttons: pressed, the workflow goes on (into
// the branch that asks for it) or an address opens.
type Button struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	Style string `json:"style,omitempty"`
	URL   string `json:"url,omitempty"`
}

// What a step takes. need names what it can't do without.
type spec struct{ takes, need []string }

// Steps are the steps there are, by type, as Slack's: what each takes.
var specs = map[string]spec{
	"send_channel":    {[]string{"channel", "message", "buttons", "once"}, []string{"channel", "message"}},
	"send_user":       {[]string{"users", "message", "buttons", "once"}, []string{"users", "message"}},
	"send_ephemeral":  {[]string{"channel", "users", "message"}, []string{"channel", "users", "message"}},
	"reply":           {[]string{"to", "message", "buttons", "once"}, []string{"to", "message"}},
	"add_reaction":    {[]string{"to", "emoji"}, []string{"to", "emoji"}},
	"remove_reaction": {[]string{"to", "emoji"}, []string{"to", "emoji"}},
	"form":            {[]string{"title", "questions"}, []string{"title", "questions"}},
	"branch":          {nil, nil},
	"repeat":          {[]string{"items", "times"}, nil},
	"delay":           {[]string{"seconds", "until"}, nil},
	"collect":         {[]string{"values"}, []string{"values"}},
	"convert":         {[]string{"value", "type", "name"}, []string{"value", "type"}},
	"channel_create":  {[]string{"name", "private", "users"}, []string{"name"}},
	"channel_archive": {[]string{"channel"}, []string{"channel"}},
	"channel_restore": {[]string{"channel"}, []string{"channel"}},
	"channel_info":    {[]string{"channel"}, []string{"channel"}},
	"channel_topic":   {[]string{"channel", "topic"}, []string{"channel", "topic"}},
	"channel_add":     {[]string{"channel", "users"}, []string{"channel", "users"}},
	"pin":             {[]string{"to"}, []string{"to"}},
	"unpin":           {[]string{"to"}, []string{"to"}},
	"group_create":    {[]string{"name", "handle", "users"}, []string{"name", "handle"}},
	"group_add":       {[]string{"group", "users"}, []string{"group", "users"}},
	"group_remove":    {[]string{"group", "users"}, []string{"group", "users"}},
	"canvas_create":   {[]string{"title", "content", "users"}, []string{"title"}},
	"canvas_copy":     {[]string{"canvas", "title"}, []string{"canvas"}},
	"canvas_update":   {[]string{"canvas", "content", "where"}, []string{"canvas", "content"}},
	"canvas_share":    {[]string{"canvas", "users", "channel", "access"}, []string{"canvas"}},
	"canvas_tab":      {[]string{"canvas", "channel"}, []string{"canvas", "channel"}},
	"canvas_reply":    {[]string{"canvas", "to"}, []string{"canvas", "to"}},
	"list_add":        {[]string{"list", "cells"}, []string{"list", "cells"}},
	"list_update":     {[]string{"list", "item", "cells"}, []string{"list", "item", "cells"}},
	"list_delete":     {[]string{"list", "item"}, []string{"list", "item"}},
	"list_item":       {[]string{"list", "item"}, []string{"list", "item"}},
	"list_find":       {[]string{"list", "column", "equals"}, []string{"list"}},
	"list_copy":       {[]string{"list", "name"}, []string{"list"}},
	"list_share":      {[]string{"list", "users", "channel", "access"}, []string{"list"}},
	"list_due_digest": {[]string{"list", "days"}, []string{"list"}},
	"list_due_remind": {[]string{"list", "days"}, []string{"list"}},
	"list_notify":     {[]string{"list", "item", "users", "message"}, []string{"list", "item", "users"}},
}

// Interactive says whether a step waits for someone to do something.
func Interactive(step Step) bool { return step.Type == "form" || len(step.Buttons()) > 0 }

// Input reads one of a step's inputs, whether it has it.
func (step Step) Input(name string, into any) bool {
	raw, ok := step.Inputs[name]
	return ok && json.Unmarshal(raw, into) == nil
}

// Word is a step's input that is words, "" without one.
func (step Step) Word(name string) string {
	word := ""
	step.Input(name, &word)
	return word
}

// Questions are a form's.
func (step Step) Questions() []Question {
	questions := []Question{}
	step.Input("questions", &questions)
	return questions
}

// Buttons are a message's that the workflow waits for: not those that only
// open an address.
func (step Step) Buttons() []Button {
	buttons := []Button{}
	step.Input("buttons", &buttons)
	return slices.DeleteFunc(buttons, func(button Button) bool { return button.URL != "" })
}

// Walk calls look for every step, those within others too, with the steps
// that come before it on its way.
func (definition Definition) Walk(look func(step Step, before []Step)) {
	walk(definition.Steps, nil, look)
}

func walk(steps, before []Step, look func(Step, []Step)) {
	before = slices.Clone(before)
	for _, step := range steps {
		look(step, before)
		before = append(before, step)
		for _, branch := range step.Branches {
			walk(branch.Steps, before, look)
		}
		walk(step.Steps, before, look)
	}
}

// Block are the steps of one of a workflow's blocks: the workflow's own
// (""), a branch's or a repeat's, by its ID.
func (definition Definition) Block(id string) []Step {
	if id == "" {
		return definition.Steps
	}
	var found []Step
	definition.Walk(func(step Step, _ []Step) {
		if step.ID == id {
			found = step.Steps
		}
		for _, branch := range step.Branches {
			if branch.ID == id {
				found = branch.Steps
			}
		}
	})
	return found
}

// Check says what keeps a workflow from being published: everything it
// needs to run is there.
func (definition Definition) Check() error {
	if err := definition.Trigger.check(); err != nil {
		return err
	}
	if len(definition.Steps) == 0 {
		return bad("", "no_steps", "a workflow does at least one thing")
	}
	count, ids := 0, map[string]bool{}
	var wrong error
	definition.Walk(func(step Step, before []Step) {
		count++
		if wrong != nil {
			return
		}
		if step.ID == "" || ids[step.ID] {
			wrong = bad(step.ID, "invalid_step", "each step has an ID of its own")
			return
		}
		ids[step.ID] = true
		wrong = step.check(definition.Trigger, before)
	})
	if wrong == nil && count > MostSteps {
		wrong = bad("", "too_many_steps", "a workflow has at most %d steps", MostSteps)
	}
	return wrong
}

func (trigger Trigger) check() error {
	switch trigger.Type {
	case Link:
	case Schedule:
		if _, err := trigger.Next(time.Time{}); err != nil {
			return err
		}
	case Webhook:
		keys := map[string]bool{}
		for _, variable := range trigger.Variables {
			if variable.Key == "" || keys[variable.Key] || !slices.Contains([]string{"text", "user", "channel", "number", "boolean"}, variable.Type) {
				return bad("", "invalid_trigger", "each value has a name of its own and a type: %q", variable.Key)
			}
			keys[variable.Key] = true
		}
		if len(trigger.Variables) > MostVariables {
			return bad("", "invalid_trigger", "at most %d values", MostVariables)
		}
	case Reaction:
		if trigger.Emoji == "" || len(trigger.Channels) == 0 {
			return bad("", "invalid_trigger", "an emoji and a channel")
		}
	case Keyword:
		if len(trigger.Channels) == 0 || len(trigger.Groups) == 0 || slices.ContainsFunc(trigger.Groups, func(group []string) bool { return len(group) == 0 }) {
			return bad("", "invalid_trigger", "a channel and words to look for")
		}
	case Joined:
		if len(trigger.Channels) == 0 {
			return bad("", "invalid_trigger", "a channel")
		}
	case ListItem:
		if trigger.List == "" {
			return bad("", "invalid_trigger", "a list")
		}
	default:
		return bad("", "no_trigger", "what starts it")
	}
	if len(trigger.Channels) > MostChannels {
		return bad("", "invalid_trigger", "at most %d channels", MostChannels)
	}
	return nil
}

// appStep is what the type of a step an app does begins with.
const appStep = "app:"

// AppStep is the type of a step an app does, one of its functions.
func AppStep(app, function string) string { return appStep + app + "/" + function }

// App is the app that does a step and which of its functions it is.
func (step Step) App() (app, function string, ok bool) {
	named, ok := strings.CutPrefix(step.Type, appStep)
	if !ok {
		return "", "", false
	}
	app, function, ok = strings.Cut(named, "/")
	return app, function, ok && app != "" && function != ""
}

func (step Step) check(trigger Trigger, before []Step) error {
	if _, _, ok := step.App(); ok {
		// What it is told is looked over with its app at hand.
		return nil
	}
	takes, known := specs[step.Type]
	if !known {
		return bad(step.ID, "invalid_step", "%q", step.Type)
	}
	for _, name := range takes.need {
		if empty(step.Inputs[name]) {
			return bad(step.ID, "missing_input", "%s", name)
		}
	}
	switch step.Type {
	case "form":
		// A form opens for whoever pressed something: the workflow's link,
		// or a button of a message before it.
		if trigger.Type != Link && !slices.ContainsFunc(before, Interactive) {
			return bad(step.ID, "nobody_to_ask", "a form comes after a link or a button someone presses")
		}
		questions := step.Questions()
		if len(questions) == 0 || len(questions) > MostQuestions {
			return bad(step.ID, "missing_input", "questions")
		}
		for _, question := range questions {
			if question.ID == "" || strings.TrimSpace(question.Label) == "" || questionTypes[question.Type] == "" ||
				slices.Contains([]string{"select", "multi_select", "checkboxes", "radio"}, question.Type) && len(question.Options) == 0 {
				return bad(step.ID, "invalid_question", "%q", question.Label)
			}
		}
	case "branch":
		if len(step.Branches) == 0 || len(step.Branches) > MostBranches+1 {
			return bad(step.ID, "missing_input", "branches")
		}
		for at, branch := range step.Branches {
			if branch.ID == "" || len(branch.Conditions) == 0 && at != len(step.Branches)-1 {
				return bad(step.ID, "missing_input", "conditions")
			}
		}
	case "repeat":
		if empty(step.Inputs["items"]) && empty(step.Inputs["times"]) || len(step.Steps) == 0 {
			return bad(step.ID, "missing_input", "items")
		}
		// A number of times written as it is keeps to the most a run takes
		// (a variable's is held to it as the step runs).
		if times := constantTimes(step.Inputs["times"]); times > MostRepeats {
			return bad(step.ID, "too_many_items", "times: at most %d", MostRepeats)
		}
	case "delay":
		if empty(step.Inputs["seconds"]) && empty(step.Inputs["until"]) {
			return bad(step.ID, "missing_input", "seconds")
		}
	}
	if buttons := []Button{}; step.Input("buttons", &buttons) && len(buttons) > MostButtons {
		return bad(step.ID, "too_many_buttons", "at most %d", MostButtons)
	}
	return nil
}

// empty says whether an input says nothing.
// constantTimes is a number of times written as it is ("250" or 250), 0
// for one a variable gives or none.
func constantTimes(raw json.RawMessage) int {
	var number float64
	if json.Unmarshal(raw, &number) == nil {
		return int(number)
	}
	var words string
	if json.Unmarshal(raw, &words) == nil {
		if n, err := strconv.Atoi(strings.TrimSpace(words)); err == nil {
			return n
		}
	}
	return 0
}

func empty(raw json.RawMessage) bool {
	text := strings.TrimSpace(string(raw))
	return text == "" || text == "null" || text == `""` || text == "[]" || text == "{}"
}

// questionTypes are the kinds of a form's questions, as Slack's, with what
// kind of value each answers.
var questionTypes = map[string]string{
	"short": Text, "long": Text, "rich_text": Rich, "select": Text, "multi_select": Texts, "checkboxes": Texts, "radio": Text,
	"files": Files, "user": User, "users": Users, "channel": Channel, "channels": Channels, "date": Text, "datetime": Time, "number": Number,
}

// Titled checks a workflow's name and what it says of itself.
func Titled(title, about string) bool {
	return strings.TrimSpace(title) != "" && utf8.RuneCountInString(title) <= MostTitle && utf8.RuneCountInString(about) <= MostAbout
}

var weekdays = []string{"sun", "mon", "tue", "wed", "thu", "fri", "sat"}

// Next is when a schedule starts after a time; the zero time, without an
// error, when it doesn't any more.
func (trigger Trigger) Next(after time.Time) (time.Time, error) {
	zone, err := time.LoadLocation(trigger.Zone)
	if err != nil || trigger.Zone == "" {
		return time.Time{}, bad("", "invalid_trigger", "time zone %q", trigger.Zone)
	}
	start, err := time.ParseInLocation("2006-01-02T15:04", trigger.Start, zone)
	if err != nil {
		return time.Time{}, bad("", "invalid_trigger", "start %q", trigger.Start)
	}
	if trigger.Every == "weekly" && slices.ContainsFunc(trigger.Days, func(day string) bool { return !slices.Contains(weekdays, day) }) {
		return time.Time{}, bad("", "invalid_trigger", "days")
	}
	day := func(add int) time.Time {
		return time.Date(start.Year(), start.Month(), start.Day()+add, start.Hour(), start.Minute(), 0, 0, zone)
	}
	// The days from the start on, from the day before the one asked after.
	from := max(0, int(after.Sub(start).Hours()/24)-1)
	if after.IsZero() {
		from = 0
	}
	// Far enough for any rule's next day: a year's, from a day a short year
	// keeps on its last day of the month, comes within one.
	for add := from; add < from+800; add++ {
		at := day(add)
		if !at.After(after) {
			continue
		}
		on := false
		switch trigger.Every {
		case "", "once":
			if add > 0 {
				return time.Time{}, nil
			}
			on = true
		case "daily":
			on = true
		case "weekdays":
			on = at.Weekday() != time.Saturday && at.Weekday() != time.Sunday
		case "weekly":
			on = len(trigger.Days) == 0 && at.Weekday() == start.Weekday() || slices.Contains(trigger.Days, weekdays[at.Weekday()])
		case "monthly":
			// A month without the day has it on its last.
			last := time.Date(at.Year(), at.Month()+1, 0, 0, 0, 0, 0, zone).Day()
			on = at.Day() == min(start.Day(), last)
		case "yearly":
			// A year without the day (the 29th of February) has it on the
			// month's last, as a month without it does.
			last := time.Date(at.Year(), at.Month()+1, 0, 0, 0, 0, 0, zone).Day()
			on = at.Month() == start.Month() && at.Day() == min(start.Day(), last)
		default:
			return time.Time{}, bad("", "invalid_trigger", "every %q", trigger.Every)
		}
		if on {
			return at, nil
		}
	}
	return time.Time{}, nil
}
