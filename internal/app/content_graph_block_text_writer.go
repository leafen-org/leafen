package app

import (
	"slices"
	"unicode/utf8"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Words given over a block's (content_graph_block_text_over.go) are told apart
// from the block's as their writer reads them: a mention closed to them is
// marks there (content_graph_reader_mentions.go). Told apart from the words as
// stored, a block naming a page its writer can't open took no change between
// two such mentions, not even its own words sent back, and a mention copied
// from it went into the page's text as its marks, for everyone.

// graphTextWriter reads a block's words as a change's writer does, and puts
// what their reading left out back in the words they write.
type graphTextWriter struct {
	app    core.App
	closer func() searchMentionCloser
	// names holds the words the block keeps for the mentions closed to them.
	names *restoredNames
}

func newGraphTextWriter(app core.App, closer func() searchMentionCloser) *graphTextWriter {
	names := newRestoredNames(closer)
	names.written, names.given = map[string][]string{}, map[string]int{}
	return &graphTextWriter{app: app, closer: closer, names: names}
}

// reads is a span's words as the writer reads them.
func (writer *graphTextWriter) reads(span graphTextSpan) string {
	if !searchMentionHasNoWords(span.Mention) {
		return span.Text
	}
	reach := spanMentionReach(writer.closer(), span)
	if reach == mentionOpens {
		return span.Text
	}
	target := restoredNameKey(span.Mention, span.PageID, span.BlockID, span.DatabaseID)
	writer.names.written[target] = append(writer.names.written[target], span.Text)
	return unnamedMentionWords(reach, true)
}

// writes is spans the writer puts in, as the page keeps them: a mention closed
// to them with the words its block keeps for it, or its target's name, and no
// marks in what isn't one, which a reading gives as words alone.
func (writer *graphTextWriter) writes(spans []graphTextSpan) ([]graphTextSpan, error) {
	written := []graphTextSpan{}
	for _, span := range spans {
		if searchMentionHasNoWords(span.Mention) && holdsMentionMarks(span.Text) {
			span.Text = writer.names.wordsOfMarks(span.Text, span.Mention, span.PageID, span.BlockID, span.DatabaseID)
		} else {
			span.Text = withoutMentionMarks(span.Text)
		}
		written = appendGraphRich(written, []graphTextSpan{span})
	}
	return written, writer.names.failed
}

// graphSpansInOneMark is spans with each mention sent in several marks in one,
// as it reads now (readAs), in a copy.
func graphSpansInOneMark(spans []graphTextSpan) []graphTextSpan {
	read := slices.Clone(spans)
	for index, span := range read {
		if searchMentionHasNoWords(span.Mention) && closedMentionText(span.Text) {
			_, size := utf8.DecodeRuneInString(span.Text)
			read[index].Text = span.Text[:size]
		}
	}
	return read
}
