package app

import (
	"bytes"
	"encoding/json"
)

// commentBodyWrittenAsStored is a comment's body as its writer sent it, with
// the mentions they read in marks in it — of a page closed to them, or one
// whose name mentions such a page (mention_names_inside.go) — by the words
// the comment keeps for them (stored, its body until now), or "Untitled", as
// a page's text takes one copied into it (content_graph_writer_mentions.go):
// kept in marks, whoever may open the page read none of its name either. The
// quote stays as it was read: it is matched with the page's text as it stands
// (comment_quote_mentions.go).
func commentBodyWrittenAsStored(stored string, body json.RawMessage) (json.RawMessage, error) {
	if !holdsMentionMarks(string(body)) && !bytes.Contains(bytes.ToLower(body), []byte(`\ue00`)) {
		return body, nil
	}
	parts := map[string]json.RawMessage{}
	spans := []any{}
	if json.Unmarshal(body, &parts) != nil || json.Unmarshal(parts["rich"], &spans) != nil || !graphSpansHoldMention(spans) {
		return body, nil
	}
	names := newRestoredNames(nil)
	names.takeWritten(stored)
	restoreContentSpans(names, spans)
	rich, err := json.Marshal(spans)
	if err != nil {
		return nil, err
	}
	parts["rich"] = rich
	return json.Marshal(parts)
}
