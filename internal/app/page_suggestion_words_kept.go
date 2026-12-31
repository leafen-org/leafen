package app

import (
	"cmp"
	"slices"
	"unicode/utf16"
)

// A suggestion's thread keeps the words it holds for its card
// (suggestionThreadFacts), and they are read there long after they left the
// page. A page or database mention among them stands in them by its target's
// name, so the thread keeps beside the words what each one mentions and where
// it lies, as a thread's quote does (comment_quote_mentions.go), and each
// reader reads the words as they read the page: a mention closed to them, or
// one whose name holds one that is, by what of it they may read
// (unnamedMentionWords). A guest read the names of pages closed to them in
// the cards of what others suggested, and in the answer to a suggestion of
// their own. Where the mentions lie is Leafen's own to know: no answer says it.

// suggestionWords are words a suggestion holds and the page and database
// mentions among them, in turn, by their places in UTF-16 units.
type suggestionWords struct {
	text     string
	units    int
	mentions []commentQuoteMentionPlace
}

// plainSuggestionWords are words with no mention among them.
func plainSuggestionWords(text string) suggestionWords {
	return suggestionWords{text: text, units: utf16Length(text)}
}

// suggestionRunWords are the words of a run of a text with its formatting.
func suggestionRunWords(text string, attributes map[string]any) suggestionWords {
	words := plainSuggestionWords(text)
	mention, pageID, databaseID := textAttributesMention(attributes)
	if text != "" && searchMentionHasNoWords(mention) && (pageID != "" || databaseID != "") {
		words.mentions = []commentQuoteMentionPlace{{
			Mention: mention, PageID: pageID, BlockID: mapString(attributes, "blockId"), DatabaseID: databaseID, End: words.units,
		}}
	}
	return words
}

// suggestionSpanWords are a span's words.
func suggestionSpanWords(span graphTextSpan) suggestionWords {
	return suggestionRunWords(span.Text, map[string]any{
		"mention": span.Mention, "pageId": span.PageID, "blockId": span.BlockID, "databaseId": span.DatabaseID,
	})
}

// with is the words and more after them, a mention its formatting splits one.
func (words suggestionWords) with(more suggestionWords) suggestionWords {
	joined := suggestionWords{text: words.text + more.text, units: words.units + more.units, mentions: words.mentions}
	if len(more.mentions) == 0 {
		return joined
	}
	joined.mentions = slices.Clone(words.mentions)
	for _, place := range more.mentions {
		place.Start, place.End = place.Start+words.units, place.End+words.units
		if last := len(joined.mentions) - 1; last >= 0 && joined.mentions[last].End == place.Start && joined.mentions[last].sameTarget(place) {
			joined.mentions[last].End = place.End
			continue
		}
		joined.mentions = append(joined.mentions, place)
	}
	return joined
}

// sameTarget is whether two mentions name the same thing.
func (place commentQuoteMentionPlace) sameTarget(other commentQuoteMentionPlace) bool {
	return place.Mention == other.Mention && place.PageID == other.PageID && place.BlockID == other.BlockID && place.DatabaseID == other.DatabaseID
}

// letters is how many characters they are.
func (words suggestionWords) letters() int { return len([]rune(words.text)) }

// cut is the start of the words, at most so many characters.
func (words suggestionWords) cut(letters int) suggestionWords {
	runes := []rune(words.text)
	if len(runes) <= letters {
		return words
	}
	kept := plainSuggestionWords(string(runes[:max(letters, 0)]))
	for _, place := range words.mentions {
		if place.Start >= kept.units {
			break
		}
		place.End = min(place.End, kept.units)
		kept.mentions = append(kept.mentions, place)
	}
	return kept
}

// said is the words with each mention, and each stretch between them, as say
// says it; place is nil for a stretch that is no mention.
func (words suggestionWords) said(say func(text string, place *commentQuoteMentionPlace) string) suggestionWords {
	units, said, at := utf16.Encode([]rune(words.text)), suggestionWords{}, 0
	between := func(end int) {
		if end > at {
			said = said.with(plainSuggestionWords(say(string(utf16.Decode(units[at:end])), nil)))
		}
	}
	for _, place := range words.mentions {
		if place.Start < at || place.End <= place.Start || place.End > len(units) {
			continue
		}
		between(place.Start)
		mention := plainSuggestionWords(say(string(utf16.Decode(units[place.Start:place.End])), &place))
		at = place.End
		place.Start, place.End = 0, mention.units
		mention.mentions = []commentQuoteMentionPlace{place}
		said = said.with(mention)
	}
	between(len(units))
	return said
}

// suggestionReading is how a reader reads the words suggestions keep: closer
// says what is closed to them, and screen that they read on a screen rather
// than through an API or MCP (unnamedMentionWords).
type suggestionReading struct {
	closer func() searchMentionCloser
	screen bool
}

func (reading suggestionReading) read(words suggestionWords) suggestionWords {
	if len(words.mentions) == 0 {
		return words
	}
	return words.said(func(text string, place *commentQuoteMentionPlace) string {
		if place == nil {
			return text
		}
		if reach := place.reach(reading.closer()); reach != mentionOpens {
			return unnamedMentionWords(reach, reading.screen)
		}
		return cmp.Or(mentionNameNow(reading.closer(), place.Mention, place.PageID, place.DatabaseID, text, reading.screen), text)
	})
}

// suggestionMention is a mention among a thread's words, in one part of them
// (suggestionPart).
type suggestionMention struct {
	In string `json:"in"`
	commentQuoteMentionPlace
}

// suggestionPart is a part of what a thread keeps, by the name its mentions
// have for it.
type suggestionPart struct {
	in   string
	text *string
}
