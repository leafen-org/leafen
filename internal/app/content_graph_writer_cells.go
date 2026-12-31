package app

import (
	"encoding/json"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A database page's title or text written back as words alone — a rename
// box's, an agent's, a script's — carries only the marks its writer read for
// a mention they can't open, with no span to say what each stands for. The
// cell still keeps the mention, so it is told by those marks, as a renamed
// database's name is (restoreNameAsStored): the words as read are the cell
// as it is kept, other words keep each mention whose marks they still hold,
// in its order, and marks no mention stands for aren't stored.

// restoreCellWordsAsStored is a row's value written as words holding marks,
// with the mentions its cell keeps.
func restoreCellWordsAsStored(app core.App, names *restoredNames, rowID, propertyID string, value graphRowValue) graphRowValue {
	words := ""
	if len(value.Spans) > 0 || !holdsMentionMarks(string(value.Value)) || json.Unmarshal(value.Value, &words) != nil {
		return value
	}
	stored := ""
	_, err := queryRow(app.DB().NewQuery(`SELECT COALESCE([[spans]], '') FROM {{leafen_database_row_values}}
		WHERE [[row_id]] = {:row} AND [[property_id]] = {:property} LIMIT 1`).
		Bind(dbx.Params{"row": rowID, "property": propertyID}), &stored)
	names.fail(err)
	kept := databaseStoredSpans(stored)
	marked := names.mentionsMarkedIn(words, kept)
	spans := kept
	if !readAs(words, spelledName(marked)) {
		_, spans = renamedWithMentions(words, marked, kept)
	}
	if encoded, err := json.Marshal(spelledName(spans)); err == nil {
		value.Value, value.Spans = encoded, spans
	}
	return value
}

// mentionsMarkedIn is spans with each mention that words, read from them, hold
// the mark of in its mark: those closed to the writer, and while words hold
// more marks than those, one that opened to them since they read it, whose own
// words don't stand there.
func (names *restoredNames) mentionsMarkedIn(words string, spans []graphTextSpan) []graphTextSpan {
	marked := append([]graphTextSpan(nil), spans...)
	closed := 0
	for index, span := range spans {
		if !searchMentionHasNoWords(span.Mention) || names.closer == nil {
			continue
		}
		if reach := spanMentionReach(names.closer(), span); reach != mentionOpens {
			marked[index].Text = unnamedMentionWords(reach, true)
			closed += mentionMarksIn(marked[index].Text)
		}
	}
	if mentionMarksIn(words) <= closed {
		return marked
	}
	for index, span := range marked {
		if searchMentionHasNoWords(span.Mention) && !holdsMentionMarks(span.Text) && !strings.Contains(words, span.Text) {
			marked[index].Text = string(closedMentionMark)
		}
	}
	return marked
}
