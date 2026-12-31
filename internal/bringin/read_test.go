package bringin

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

// Whoever looks a shared file through sees what whoever brings it in gets: a
// file written so that two readers read it two ways is read by neither.
func TestWhatComesInIsReadOneWay(t *testing.T) {
	type line struct {
		Kind  string          `json:"kind"`
		Value map[string]any  `json:"value"`
		Whole json.RawMessage `json:"whole"`
	}
	for _, twice := range []string{
		`{"kind":"block","value":{"text":"hidden"},"value":{"id":"b1"}}`,
		`{"kind":"block","kind":"view","value":{}}`,
		`{"kind":"block","value":{"content":{"url":"https://a.test"},"content":{}}}`,
		`{"kind":"block","value":{"runs":[{"insert":"one","insert":"another"}]}}`,
		`{"kind":"block","value":{"te\u0078t":"hidden","text":"seen"}}`,
		`{"kind":"block","value":{},"whole":{"deep":[{"a":1,"a":2}]}}`,
		"{\"kind\":\"block\",\"value\":{\"text\":\"\xff\"}}",
		`{"kind":"block","Kind":"view","value":{}}`,
		`{"kind":"block","value":{"text":"seen","runs":[{"insert":"a","inſert":"b"}]}}`,
		`{"kind":"row","value":{"values":{"aB":{"type":"text","TYPE":"files"}}}}`,
	} {
		var read line
		if err := ReadJSON([]byte(twice), &read); err == nil {
			t.Errorf("%q reads as %+v", twice, read)
		}
		if values, err := ReadJSONValues([]byte("{}\n" + twice)); err == nil {
			t.Errorf("%q reads as %v", twice, values)
		}
	}
	// A name in other letters is another name, and never the one it looks like.
	var other line
	if err := ReadJSON([]byte(`{"Kind":"block","value":{"text":"a"}}`), &other); err != nil || other.Kind != "" || other.Value["text"] != "a" {
		t.Errorf("other letters read as %+v, %v", other, err)
	}
	// IDs and an app's own names are read letter by letter wherever they are.
	for _, others := range []string{
		`{"kind":"row","value":{"values":{"aB":{"type":"text"},"Ab":{"type":"text"}}}}`,
		`{"kind":"block","value":{"content":{"props":{"a":{"x":1,"X":2},"A":1}}}}`,
	} {
		if err := ReadJSON([]byte(others), &line{}); err != nil {
			t.Errorf("%s: %v", others, err)
		}
	}
	// What a Leafen writes is read as it always was.
	written := []byte(`{"kind":"row","value":{"n":12345678901234567890,"list":[{"id":"a"},{"id":"b"}],"nothing":null,"half":"\ud83d"}, "whole": {"b" : 1, "a":[ ]}}`)
	var read, was line
	if err := ReadJSON(written, &read); err != nil || json.Unmarshal(written, &was) != nil || !reflect.DeepEqual(read, was) {
		t.Errorf("reads as %+v, and as %+v before: %v", read, was, err)
	}
	values, err := ReadJSONValues(append(written, "\n[1]\n"...))
	if err != nil || len(values) != 2 || values[0].(map[string]any)["value"].(map[string]any)["n"] != json.Number("12345678901234567890") {
		t.Errorf("values read as %v: %v", values, err)
	}
	if err := ReadJSON(append(written, " {}"...), &read); err == nil {
		t.Error("two values read as one")
	}
}

// What a file says of itself is shown before anything else of it is looked at.
func TestAnAboutSaysEachThingOnce(t *testing.T) {
	_, about := madeFile(t, About{}, "bytes")
	raw, err := json.Marshal(about)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ParseAbout(raw); err != nil {
		t.Fatal(err)
	}
	twice := strings.Replace(string(raw), `"title":`, `"title":"Another","title":`, 1)
	if _, err := ParseAbout([]byte(twice)); refusal(t, err).Code != CodeDamaged {
		t.Errorf("a title said twice: %v", err)
	}
}

// A text that is JSON of its own is kept as it was read, for whatever reads it next.
func TestATextThatIsJSONIsKeptAsItWasRead(t *testing.T) {
	kept := Shut(map[string]any{"data": `{"picture":{"src":"https://a.test/1"},"picture":{"wide":2}}`, "same": `{"b": 1, "a": 2}`}, nil,
		func([]string, string) any { return "" }).(map[string]any)
	if kept["data"] != `{"picture":{"wide":2}}` || kept["same"] != `{"b": 1, "a": 2}` {
		t.Errorf("kept as %v", kept)
	}
}
