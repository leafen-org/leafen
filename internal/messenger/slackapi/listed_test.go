package slackapi

import (
	"encoding/json"
	"testing"
)

func TestListed(t *testing.T) {
	type part struct{ Name string }
	given := map[string]any{"none": []part(nil), "words": []string(nil), "in": map[string]any{"deep": []map[string]any{{"x": []any(nil)}}}, "some": []part{{"a"}}, "null": nil}
	changed, _ := listed(given)
	raw, _ := json.Marshal(changed)
	if string(raw) != `{"in":{"deep":[{"x":[]}]},"none":[],"null":null,"some":[{"Name":"a"}],"words":[]}` {
		t.Fatalf("listed: %s", raw)
	}
	// What was given is as it was.
	if given["none"].([]part) != nil || given["in"].(map[string]any)["deep"].([]map[string]any)[0]["x"].([]any) != nil {
		t.Fatal("what was given changed")
	}
	if _, changed := listed(changed); changed {
		t.Fatal("changed again")
	}
}
