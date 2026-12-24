package app

import (
	"bytes"
	"database/sql/driver"
	"encoding/json"
	"io"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"golang.org/x/text/unicode/norm"
	"modernc.org/sqlite"

	"leafen.org/leafen/internal/composed"
)

// Text is stored composed: Hangul as its syllables, not as the letters
// spelled one by one (NFD) that macOS file names and some Notion pages hold,
// an accented letter as one character, and a character whole already as the
// one it came as (internal/composed). The two spellings read the same, yet a
// search or a database's SQL comparing them finds nothing, so what comes in is
// composed before it is kept, whichever way it comes: a page's title however
// the page is made, named or brought in (registerComposedTextHooks), an
// import's file names and words (composedWorkspaceImportAdmission), an
// uploaded file's name (normalizeProductFileUploadInput, notionFileUploadName),
// a Notion import's every answer, a change's text and values, a comment's
// words (storedCommentBody), a suggestion's (createSuggestion) — and what is
// spelled in parts and what isn't is stored the same.

// composedText is value composed, as it is when it already is.
func composedText(value string) string { return composed.Text(value) }

// comparedText is value as it is compared with another text that reads the
// same: a Notion import run again with what the run before kept, a plan's names
// with the source's, a SQL query's values, a title with the words looked for in
// it where a search doesn't fold them (foldSearchText does, and reads so too).
// What is stored is composedText.
func comparedText(value string) string { return composed.Compared(value) }

// leafen_compared is comparedText in the data database's SQL.
func init() {
	sqlite.MustRegisterDeterministicScalarFunction("leafen_compared", 1,
		func(_ *sqlite.FunctionContext, args []driver.Value) (driver.Value, error) {
			if text, ok := args[0].(string); ok {
				return comparedText(text), nil
			}
			return args[0], nil
		})
}

// composedJSON is encoded JSON with its strings composed, each as the text
// it says: a mark after a line break the JSON writes "\n" stays a mark, and
// the JSON reads as before but for its words (composed.JSON).
func composedJSON(encoded []byte) []byte { return composed.JSON(encoded) }

// composedReader reads JSON composed so as it streams.
func composedReader(source io.Reader) io.Reader { return composed.JSONReader(source) }

// storedCommentBody is a comment's body as it is stored, its words — the
// text of its "rich" runs — composed, however it was written: in the app, by
// the API, an agent or Notion's API, made or edited (insertCommentRow,
// updateCommentRecordForTarget). A body sent as JSON may spell its letters
// as escapes ("\u1100"), which the bytes alone don't show, so the runs are
// read; the rest — the quoted words, the page's own and matched against it,
// and the body's other parts — is kept as it came, and a body whose words are
// composed already is kept byte for byte.
func storedCommentBody(body json.RawMessage) string {
	if norm.NFC.IsNormal(body) && !bytes.Contains(body, []byte(`\u`)) {
		return string(body)
	}
	parts := map[string]json.RawMessage{}
	spans := []map[string]json.RawMessage{}
	if json.Unmarshal(body, &parts) != nil || json.Unmarshal(parts["rich"], &spans) != nil {
		return string(body)
	}
	changed := false
	for _, span := range spans {
		text := ""
		if json.Unmarshal(span["text"], &text) != nil || composedText(text) == text {
			continue
		}
		if encoded, err := json.Marshal(composedText(text)); err == nil {
			span["text"], changed = encoded, true
		}
	}
	if !changed {
		return string(body)
	}
	rich, err := json.Marshal(spans)
	if err != nil {
		return string(body)
	}
	parts["rich"] = rich
	encoded, err := json.Marshal(parts)
	if err != nil {
		return string(body)
	}
	return string(encoded)
}

// composedTitle is a page's title and the spans written with it, composed.
func composedTitle(title string, spans *[]graphTextSpan) (string, *[]graphTextSpan) {
	title = composedText(title)
	if spans == nil {
		return title, nil
	}
	kept := composedSpans(*spans)
	return title, &kept
}

// composedSpans are spans with each one's words composed.
func composedSpans(spans []graphTextSpan) []graphTextSpan {
	kept := make([]graphTextSpan, len(spans))
	for index, span := range spans {
		span.Text = composedText(span.Text)
		kept[index] = span
	}
	return kept
}

// registerComposedTextHooks keeps a page's title, and the spans that spell
// it, composed as the page is saved, whichever way it was written: made by
// the app or an agent, named after a file it was imported from, copied,
// restored or renamed.
func registerComposedTextHooks(app core.App) {
	compose := func(event *core.RecordEvent) error {
		page := event.Record
		if title := page.GetString("title"); composedText(title) != title {
			page.Set("title", composedText(title))
		}
		if spans := page.GetString("title_spans"); spans != "" {
			if kept := string(composedJSON([]byte(spans))); kept != spans {
				page.Set("title_spans", kept)
			}
		}
		return event.Next()
	}
	app.OnRecordCreateExecute(pagesCollection).BindFunc(compose)
	app.OnRecordUpdateExecute(pagesCollection).BindFunc(compose)
}
