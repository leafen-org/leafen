package app

import (
	"encoding/json"
	"slices"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// childPageTakesLineTitle reports whether a block of this type turned into a
// page is titled by its words, as the change names them: a line of text, and
// an equation, whose words are its formula.
func childPageTakesLineTitle(blockType string) bool {
	_, words := graphTextBlockTypes[blockType]
	return words || blockType == graphBlockTypeEquation
}

// titleSpansWithout cuts from a line's spans the words typed to make it a
// page (its "/" command, `omitted`, the change's childPageTitleWithout), which
// the title the change gives leaves out: what is left keeps its formatting.
// Nil when no cut of them spells the title, as before the words were named.
func titleSpansWithout(spans []graphTextSpan, omitted any, title string) []graphTextSpan {
	words, _ := omitted.(string)
	spelled := spelledName(spans)
	if words == "" || len(spelled) != len(title)+len(words) {
		return nil
	}
	for at := len(title); at >= 0; at-- {
		if spelled[at:at+len(words)] != words || spelled[:at]+spelled[at+len(words):] != title {
			continue
		}
		kept, start := []graphTextSpan{}, 0
		for _, span := range spans {
			end := start + len(span.Text)
			if from, to := max(start, at), min(end, at+len(words)); from < to {
				span.Text = span.Text[:from-start] + span.Text[to-start:]
				if span.Text == "" {
					start = end
					continue
				}
			}
			kept, start = append(kept, span), end
		}
		return kept
	}
	return nil
}

// lineTitleAsStored is the title a line is made a page with as it is kept,
// and the line's spans while they spell it. Its writer sends the line's words
// as they read them, a mention closed to them in marks — one for it in an
// answer, one for each unit of it in the page's document — which the title
// takes again as the line keeps them: in marks, it named nothing to those
// who may open that page either.
func lineTitleAsStored(app core.App, writerID, title string, spans []graphTextSpan, omitted any) (string, []graphTextSpan, error) {
	if !holdsMentionMarks(title) {
		return title, spans, nil
	}
	closer := readerCloser(app, writerID)
	for _, words := range []func(reach mentionReach, written string) string{
		func(reach mentionReach, _ string) string { return unnamedMentionWords(reach, true) }, unnamedMentionPlace,
	} {
		read := slices.Clone(spans)
		for index, span := range spans {
			if reach := spanMentionReach(closer(), span); reach != mentionOpens {
				read[index].Text = words(reach, span.Text)
			}
		}
		if spelledName(read) == title {
			return spelledName(spans), spans, nil
		}
		// Less the words typed to make it a page, none of them a mention's.
		if read = titleSpansWithout(read, omitted, title); read == nil {
			continue
		}
		names := newRestoredNames(closer)
		encoded, err := json.Marshal(spans)
		if err != nil {
			return "", nil, err
		}
		names.takeWritten(string(encoded))
		title, kept := restoreNameAsStored(names, nil, title, read)
		return title, kept, nil
	}
	return withoutMentionMarks(title), nil, nil
}
