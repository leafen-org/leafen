package messenger

import (
	"encoding/json"
	"strings"
	"testing"
)

// TestDLPFind finds what is of a known shape and adds up, and leaves what
// only looks so.
func TestDLPFind(t *testing.T) {
	for _, one := range []struct {
		conditions dlpConditions
		text       string
		found      bool
	}{
		{dlpConditions{Kinds: []string{"card"}}, "pay with 4242 4242 4242 4242 today", true},
		{dlpConditions{Kinds: []string{"card"}}, "order 4242 4242 4242 4241", false},
		{dlpConditions{Kinds: []string{"card"}}, "0000 0000 0000 0000", false},
		{dlpConditions{Kinds: []string{"korean_id"}}, "번호는 900101-1234568입니다", true},
		{dlpConditions{Kinds: []string{"korean_id"}}, "900101-1234567", false},
		{dlpConditions{Kinds: []string{"korean_id"}}, "901301-1234568", false},
		{dlpConditions{Kinds: []string{"us_ssn"}}, "SSN 536-90-4399", true},
		{dlpConditions{Kinds: []string{"us_ssn"}}, "part 000-12-3456", false},
		{dlpConditions{Kinds: []string{"iban"}}, "to GB82 WEST 1234 5698 7654 32 please", true},
		{dlpConditions{Kinds: []string{"iban"}}, "to GB82 WEST 1234 5698 7654 33 please", false},
		{dlpConditions{Kinds: []string{"aws_key"}}, "AKIAIOSFODNN7EXAMPLE", true},
		{dlpConditions{Words: []string{"Project Blue"}}, "about project blue.", true},
		{dlpConditions{Words: []string{"blue"}}, "blueprint", false},
		{dlpConditions{Words: []string{"인수합병"}}, "인수합병은 비밀", true},
		{dlpConditions{Patterns: []string{`TOP-\d{4}`}}, "see TOP-1234", true},
	} {
		raw, err := json.Marshal(one.conditions)
		if err != nil {
			t.Fatal(err)
		}
		finder, ok := newDLPFinder(string(raw))
		if !ok {
			t.Fatalf("%s can't be looked for", raw)
		}
		if got := finder.find(one.text); (got != "") != one.found {
			t.Errorf("%s in %q: %q", raw, one.text, got)
		}
	}
	for _, kept := range []string{`{}`, `{"kinds":["none"]}`, `{"patterns":["("]}`, `{"patterns":["a*"]}`} {
		if _, ok := newDLPFinder(kept); ok {
			t.Errorf("%s is taken", kept)
		}
	}
	if got := covered("4242 4242 4242 4242"); got != "•••••••••••••••4242" {
		t.Errorf("covered: %q", got)
	}
}

// TestDLP hides what a rule finds before anyone reads it, tells the
// administrators, and puts it back when they say so.
func TestDLP(t *testing.T) {
	routes, _, _ := listServer(t)
	const admin, member = "admin00000000001", "member0000000002"
	plans := channelOf(t, routes, admin, "plans")
	ok(t, call(t, routes, member, "conversations.join", map[string]string{"channel": plans}), "join")
	rule := ok(t, call(t, routes, admin, "admin.dlp.rules.set", map[string]string{"name": "Cards", "action": "tombstone", "conditions": `{"kinds":["card"]}`}), "rule")["rule_id"].(string)
	// Another rule's alerts come after, many of them.
	ok(t, call(t, routes, admin, "admin.dlp.rules.set", map[string]string{"name": "Words", "action": "alert", "conditions": `{"words":["zzloud"]}`}), "another rule")
	const said = "pay with 4242 4242 4242 4242"
	ts := ok(t, call(t, routes, member, "chat.postMessage", map[string]string{"channel": plans, "text": said,
		"attachments": `[{"fallback":"the receipt","text":"the receipt"}]`}), "post")["ts"].(string)
	for range 5 {
		ok(t, call(t, routes, member, "chat.postMessage", map[string]string{"channel": plans, "text": "zzloud"}), "loud")
	}
	shown := func() string {
		return manifestText(ok(t, call(t, routes, admin, "conversations.history", map[string]string{"channel": plans}), "history")["messages"])
	}
	if got := shown(); strings.Contains(got, "4242 4242") || !strings.Contains(got, `"hidden_by":"dlp"`) {
		t.Fatalf("what is seen of it: %s", got)
	}
	if found := ok(t, call(t, routes, admin, "search.messages", map[string]string{"query": "4242"}), "search"); strings.Contains(manifestText(found["messages"]), "pay with") {
		t.Fatalf("the search finds it: %v", found)
	}
	var alerts []any
	for _, raw := range ok(t, call(t, routes, admin, "admin.dlp.alerts.list", map[string]string{"waiting": "true"}), "alerts")["alerts"].([]any) {
		if raw.(map[string]any)["ts"] == ts {
			alerts = append(alerts, raw)
		}
	}
	if len(alerts) != 1 || !strings.HasPrefix(alerts[0].(map[string]any)["text"].(string), said+"\nthe receipt") {
		t.Fatalf("the alert: %v", alerts)
	}
	if got := call(t, routes, admin, "admin.dlp.rules.remove", map[string]string{"rule_id": rule}); got["error"] != "alerts_waiting" {
		t.Fatalf("a rule goes with what it hid: %v", got)
	}
	ok(t, call(t, routes, admin, "admin.dlp.alerts.resolve", map[string]string{"alert_id": alerts[0].(map[string]any)["id"].(string), "action": "restore"}), "restore")
	if got := shown(); !strings.Contains(got, said) || !strings.Contains(got, "the receipt") || strings.Contains(got, "hidden_by") {
		t.Fatalf("put back, whole: %s", got)
	}
	// A card behind sixty numbers shaped as cards is found all the same.
	behind := strings.Repeat("1234567890123, ", 60) + "4242 4242 4242 4242"
	ok(t, call(t, routes, member, "chat.postMessage", map[string]string{"channel": plans, "text": behind}), "behind")
	if got := shown(); strings.Contains(got, "1234567890123, 1234567890123") {
		t.Fatalf("a card behind others is shown: %s", got)
	}
	for _, raw := range ok(t, call(t, routes, admin, "admin.dlp.alerts.list", map[string]string{"waiting": "true"}), "alerts")["alerts"].([]any) {
		if one := raw.(map[string]any); strings.HasPrefix(one["text"].(string), "1234567890123") {
			ok(t, call(t, routes, admin, "admin.dlp.alerts.resolve", map[string]string{"alert_id": one["id"].(string), "action": "delete"}), "deleted")
		}
	}
	ok(t, call(t, routes, member, "chat.postMessage", map[string]string{"channel": plans, "text": "nothing in it"}), "another")
	ok(t, call(t, routes, admin, "admin.dlp.rules.remove", map[string]string{"rule_id": rule}), "remove")
}
