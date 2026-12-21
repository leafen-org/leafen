package workflowdoc

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

// TestNext walks schedules over a month's end, a weekend and the night a
// zone's clocks change.
func TestNext(t *testing.T) {
	at := func(zone, text string) time.Time {
		where, err := time.LoadLocation(zone)
		if err != nil {
			t.Fatal(err)
		}
		when, err := time.ParseInLocation("2006-01-02T15:04", text, where)
		if err != nil {
			t.Fatal(err)
		}
		return when
	}
	const seoul, york = "Asia/Seoul", "America/New_York"
	for _, one := range []struct {
		trigger     Trigger
		after, next string
	}{
		{Trigger{Start: "2026-12-14T08:00", Zone: seoul}, "2026-12-13T10:00", "2026-12-14T08:00"},
		{Trigger{Start: "2026-12-14T08:00", Zone: seoul}, "2026-12-14T08:00", ""},
		{Trigger{Start: "2026-12-14T08:00", Zone: seoul, Every: "daily"}, "2026-12-20T08:00", "2026-12-21T08:00"},
		{Trigger{Start: "2026-12-14T08:00", Zone: seoul, Every: "weekdays"}, "2026-12-18T09:00", "2026-12-21T08:00"},
		{Trigger{Start: "2026-12-14T08:00", Zone: seoul, Every: "weekly", Days: []string{"tue", "thu"}}, "2026-12-15T08:00", "2026-12-17T08:00"},
		{Trigger{Start: "2026-12-31T08:00", Zone: seoul, Every: "monthly"}, "2027-01-31T08:00", "2027-02-28T08:00"},
		{Trigger{Start: "2026-12-14T08:00", Zone: seoul, Every: "yearly"}, "2026-12-14T08:00", "2027-12-14T08:00"},
		{Trigger{Start: "2028-02-29T09:00", Zone: seoul, Every: "yearly"}, "2028-02-29T09:00", "2029-02-28T09:00"},
		{Trigger{Start: "2028-02-29T09:00", Zone: seoul, Every: "yearly"}, "2031-02-28T09:00", "2032-02-29T09:00"},
		{Trigger{Start: "2026-03-01T08:00", Zone: york, Every: "daily"}, "2026-03-07T09:00", "2026-03-08T08:00"},
	} {
		next, err := one.trigger.Next(at(one.trigger.Zone, one.after))
		if err != nil {
			t.Fatalf("%+v: %v", one.trigger, err)
		}
		if one.next == "" {
			if !next.IsZero() {
				t.Errorf("%+v starts again at %s", one.trigger, next)
			}
			continue
		}
		if !next.Equal(at(one.trigger.Zone, one.next)) {
			t.Errorf("%+v after %s: %s, not %s", one.trigger, one.after, next, one.next)
		}
	}
}

func TestCheck(t *testing.T) {
	read := func(text string) Definition {
		definition := Definition{}
		if err := json.Unmarshal([]byte(text), &definition); err != nil {
			t.Fatal(err)
		}
		return definition
	}
	form := `{"id":"f","type":"form","inputs":{"title":"T","questions":[{"id":"q","label":"Q","type":"short"}]}}`
	for text, want := range map[string]string{
		`{"trigger":{},"steps":[]}`:                                                                      "no_trigger",
		`{"trigger":{"type":"link"},"steps":[]}`:                                                         "no_steps",
		`{"trigger":{"type":"link"},"steps":[` + form + `]}`:                                             "",
		`{"trigger":{"type":"joined","channels":["C1"]},"steps":[` + form + `]}`:                         "nobody_to_ask",
		`{"trigger":{"type":"link"},"steps":[{"id":"s","type":"send_channel","inputs":{"channel":""}}]}`: "missing_input",
		`{"trigger":{"type":"link"},"steps":[{"id":"s","type":"delay","inputs":{"seconds":"5"}},{"id":"s","type":"delay","inputs":{"seconds":"5"}}]}`: "invalid_step",
		`{"trigger":{"type":"link"},"steps":[{"id":"r","type":"repeat","inputs":{"times":"250"},"steps":[` + form + `]}]}`:                            "too_many_items",
		`{"trigger":{"type":"link"},"steps":[{"id":"r","type":"repeat","inputs":{"times":"100"},"steps":[` + form + `]}]}`:                            "",
	} {
		err, got := read(text).Check(), ""
		if err != nil {
			got = err.(*Bad).Code
		}
		if got != want {
			t.Errorf("%s: %q, not %q", text, got, want)
		}
	}
}

func TestValues(t *testing.T) {
	vars := Vars{"trigger.user": {Type: User, Is: "U1"}, "ask.size": {Type: Text, Is: "Big"}, "ask.tags": {Type: Texts, Is: []any{"a", "b"}}, "n.n": {Type: Number, Is: 12.0}}
	if got := vars.Fill("{{ask.size}} {{n.n}} {{ask.tags}} {{gone.x}}."); got != "Big 12 a, b ." {
		t.Errorf("filled: %q", got)
	}
	if got := vars.One("{{trigger.user}}"); got.Type != User || got.IDs()[0] != "U1" {
		t.Errorf("a whole value: %v", got)
	}
	for _, one := range []struct {
		condition Condition
		holds     bool
	}{
		{Condition{"ask.size", "is", "big"}, true}, {Condition{"ask.size", "is_not", "Big"}, false},
		{Condition{"ask.tags", "contains", "b"}, true}, {Condition{"gone.x", "is_empty", ""}, true},
		{Condition{"n.n", "greater", "9"}, true},
	} {
		if got := one.condition.Holds(vars); got != one.holds {
			t.Errorf("%+v: %v", one.condition, got)
		}
	}
	raw, err := vars.FillBlocks(json.RawMessage(`[{"type":"rich_text","elements":[{"type":"rich_text_section","elements":[{"type":"text","text":"Hi {{trigger.user}}!"}]}]}]`), Shape{})
	if err != nil {
		t.Fatal(err)
	}
	var blocks []any
	if err := json.Unmarshal(raw, &blocks); err != nil {
		t.Fatal(err)
	}
	parts := blocks[0].(map[string]any)["elements"].([]any)[0].(map[string]any)["elements"].([]any)
	if len(parts) != 3 || parts[1].(map[string]any)["user_id"] != "U1" {
		t.Errorf("the blocks: %s", raw)
	}
}

// TestTextNames has what an app or a message names in plain words — a
// person, a channel, an address — named in the message those words go into,
// and leaves what the workflow's maker wrote as it is.
func TestTextNames(t *testing.T) {
	vars := Vars{"app.greeting": {Type: Text, Is: "Hi <@U1>, see <#C2|plans> &amp; <https://a.test/x|this>"}}
	raw, err := vars.FillBlocks(json.RawMessage(`[{"type":"rich_text","elements":[{"type":"rich_text_section","elements":[{"type":"text","text":"<@U9> {{app.greeting}}"}]}]}]`), Shape{})
	if err != nil {
		t.Fatal(err)
	}
	const want = `[{"elements":[{"elements":[{"text":"<@U9> ","type":"text"},{"text":"Hi ","type":"text"},{"type":"user","user_id":"U1"},{"text":", see ","type":"text"},` +
		`{"channel_id":"C2","type":"channel"},{"text":" & ","type":"text"},{"text":"this","type":"link","url":"https://a.test/x"}],"type":"rich_text_section"}],"type":"rich_text"}]`
	got := strings.NewReplacer(`\u003c`, "<", `\u003e`, ">", `\u0026`, "&").Replace(string(raw))
	if got != want {
		t.Fatalf("got %s", got)
	}
}
