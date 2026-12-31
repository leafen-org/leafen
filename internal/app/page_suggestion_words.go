package app

import "github.com/reearth/ygo/crdt"

// A suggestion names the text it is made in as the person suggesting reads
// it (expectedText): the app from the page's document, where a page or
// database mention closed to them stands in a mark for each character of its
// name, an answer's reader with one mark for it. Either names the text as it
// is kept, and its places move to where they stand there. A text that
// changed since is told to them as they read it, so no refusal names a page
// closed to them.

// suggestionTextRead is the text a suggestion is made in as the person
// suggesting (closer) named it (expected): as it is kept, or in either
// reading; as an answer gives it to them where none of those is what they
// named, the text having changed. Its words' places in the text as it is kept
// are at.
func suggestionTextRead(text *crdt.YText, expected string, closer func() searchMentionCloser) wordsAsRead {
	runs := []textRun{}
	for _, part := range text.ToDelta() {
		if words, isText := part.Insert.(string); isText {
			runs = append(runs, textRun{text: words, attributes: part.Attributes})
		}
	}
	for _, reading := range []wordsReading{{}, {closer: closer, inPlace: true}} {
		if read := reading.read(runs); read.text() == expected {
			return read
		}
	}
	return wordsReading{closer: closer}.read(runs)
}
