package slackapi

import (
	"encoding/json"
	"testing"
)

// TestWhole gives an app a server's addresses whole and leaves words alone.
func TestWhole(t *testing.T) {
	given := Result{"text": "/messenger/x", "files": []map[string]any{{"url_private": "/messenger/files/F1", "size": 9007199254740993, "permalink": "https://elsewhere.test/a"}},
		"emoji": map[string]any{"cat": "/messenger/emoji/c", "kitty": "alias:cat"}, "user": json.RawMessage(`{"image_72":"/messenger/photos/p"}`)}
	got, err := Whole(given, "https://leafen.test", "/messenger/")
	if err != nil {
		t.Fatal(err)
	}
	said, _ := json.Marshal(got)
	const want = `{"emoji":{"cat":"https://leafen.test/messenger/emoji/c","kitty":"alias:cat"},` +
		`"files":[{"permalink":"https://elsewhere.test/a","size":9007199254740993,"url_private":"https://leafen.test/messenger/files/F1"}],"text":"/messenger/x",` +
		`"user":{"image_72":"https://leafen.test/messenger/photos/p"}}`
	if string(said) != want {
		t.Fatalf("got %s", said)
	}
}
