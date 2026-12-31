package app

import (
	"encoding/json"
	"slices"
	"strings"
	"unicode"
	"unicode/utf16"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/reearth/ygo/crdt"
)

// A discussion on a callout or a code block itself, or on the whole value of
// a database page's property, quotes the words that stood there with no place
// for them: none is marked. Those words name the pages and databases they
// mention, and a relation's the rows it points to, so the quote keeps where
// each lies in it as one on marked words does (comment_quote_mentions.go),
// found as the comment is stored by matching the quote with the text or the
// value it was left on. Each reader then reads one closed to them in marks
// (comment_quote_readers.go), whatever the text or value holds later. One
// kept before these were is matched as it is read, with what stands there
// then; a mention gone from it since is known to no one, and its name stays.

// quotePiece is a stretch of the text a quote was left on: plain words, or a
// mention, or a related row, by the words the quote may say it in.
type quotePiece struct {
	mention *commentQuoteMentionPlace
	words   []string
}

// onWhole reports whether a quote is of a block's whole words or a whole
// value, with no place in it.
func (anchor commentQuoteAnchor) onWhole() bool {
	return strings.TrimSpace(anchor.Quote) != "" && anchor.QuoteStart == nil && anchor.QuoteEnd == nil
}

// keepWholeQuoteMentions keeps where the mentions in the quote of a new
// discussion on a whole block or value (room's) lie. Not kept, they are found
// as it is read, so the discussion is whole without them.
func keepWholeQuoteMentions(app core.App, room string, comment commentRecord, quote string) {
	mentions, err := (&notionCommentOriginals{}).wholeQuoteMentions(app, room, comment, quote)
	if err == nil {
		err = storeCommentQuoteMentions(app, comment.ID, mentions, nil)
	}
	if err != nil {
		app.Logger().Warn("mentions in a discussion's quote not kept", "comment", comment.ID, "error", err)
	}
}

// wholeQuoteMentions are the mentions in a quote of a whole block or value of
// the page or database page (room) holding its discussion (record), as what
// it was left on holds them now.
func (originals *notionCommentOriginals) wholeQuoteMentions(
	app core.App, room string, record commentRecord, quote string,
) ([]quoteMentionAt, error) {
	writer := readerCloser(app, record.AuthorID)
	texts := [][]quotePiece{}
	if record.BlockID != "" {
		document, err := originals.text(app, room)
		if err != nil {
			return nil, err
		}
		blocks, err := wholeQuoteBlocks(app, record.BlockID)
		if err != nil {
			return nil, err
		}
		for _, id := range blocks {
			texts = append(texts, quotePieces(app, crdtTextRuns(document.GetText(ygoBlockTextRootPrefix+id).ToDelta()), writer))
		}
	} else if propertyID, _ := commentPropertyAnchor(string(record.Body)); propertyID != "" {
		value, isText, err := storedCellText(app, room, propertyID)
		if err != nil {
			return nil, err
		}
		if isText {
			texts = append(texts, quotePieces(app, graphTextRuns(value.spans), writer))
		} else if related, err := relatedQuotePieces(app, room, propertyID); err != nil {
			return nil, err
		} else {
			texts = append(texts, related)
		}
	}
	looked := []quotePiece{}
	for _, pieces := range texts {
		if places, whole := quotePiecesAligned(quote, pieces); whole {
			return places, nil
		}
		looked = append(looked, pieces...)
	}
	return quotePiecesFound(quote, looked), nil
}

// wholeQuoteBlocks are the blocks whose text a quote of a whole block may
// say: its own, or, of a callout, its first line's, which the screen reads as
// the callout's words.
func wholeQuoteBlocks(app core.App, blockID string) ([]string, error) {
	first := []string{}
	err := app.DB().NewQuery(`
		SELECT [[line]].[[id]] FROM {{leafen_blocks}} AS [[line]]
		JOIN {{leafen_blocks}} AS [[callout]] ON [[callout]].[[id]] = [[line]].[[parent_id]] AND [[callout]].[[type]] = {:callout}
		WHERE [[line]].[[parent_id]] = {:id} AND ` + blockStandsSQL("line") + `
		ORDER BY [[line]].[[position]], [[line]].[[id]] LIMIT 1
	`).Bind(dbx.Params{"id": blockID, "callout": graphBlockTypeCallout}).Column(&first)
	return append(first, blockID), err
}

// quotePieces are a text's runs as a quote may say them: a page or database
// mention by the words it is kept in, by its name now, which a cell shows,
// or as its writer reads it.
func quotePieces(app core.App, runs []textRun, writer func() searchMentionCloser) []quotePiece {
	pieces := make([]quotePiece, 0, len(runs))
	for _, run := range runs {
		mention, pageID, databaseID := textAttributesMention(run.attributes)
		if !searchMentionHasNoWords(mention) || pageID == "" && databaseID == "" {
			pieces = append(pieces, quotePiece{words: []string{run.text}})
			continue
		}
		place := commentQuoteMentionPlace{Mention: mention, PageID: pageID, DatabaseID: databaseID, BlockID: mapString(run.attributes, "blockId")}
		// A mention a format splits in two runs is one.
		if last := len(pieces) - 1; last >= 0 && pieces[last].mention != nil && *pieces[last].mention == place {
			run.text = pieces[last].words[0] + run.text
			pieces = pieces[:last]
		}
		words := []string{run.text}
		if place.BlockID == "" {
			words = append(words, mentionedNameNow(app, place.target(), 0))
		}
		for _, inPlace := range []bool{false, true} {
			words = append(words, wordsReading{closer: writer, inPlace: inPlace}.words(run))
		}
		pieces = append(pieces, quotePiece{mention: &place, words: words})
	}
	return pieces
}

// crdtTextRuns are a block's text as such runs.
func crdtTextRuns(delta []crdt.Delta) []textRun {
	runs := make([]textRun, 0, len(delta))
	for _, part := range delta {
		text, _ := part.Insert.(string)
		runs = append(runs, textRun{text: text, attributes: part.Attributes})
	}
	return runs
}

// relatedQuotePieces are the rows a relation's value points to, by their
// names now; none for a value of another kind, which names no page.
func relatedQuotePieces(app core.App, rowID, propertyID string) ([]quotePiece, error) {
	values := []string{}
	if err := app.DB().NewQuery(`
		SELECT [[value]] FROM {{leafen_database_row_values}}
		WHERE [[row_id]] = {:row} AND [[property_id]] = {:property} AND [[type]] = {:relation}
	`).Bind(dbx.Params{"row": rowID, "property": propertyID, "relation": graphValueTypeRelation}).Column(&values); err != nil {
		return nil, err
	}
	pieces := []quotePiece{}
	for _, value := range values {
		for _, id := range graphRelationRowIDs(json.RawMessage(value)) {
			pieces = append(pieces, quotePiece{
				mention: &commentQuoteMentionPlace{Mention: "page", PageID: id, Related: true},
				words:   []string{mentionedNameNow(app, mentionTarget{mention: "page", id: id}, 0)},
			})
		}
	}
	return pieces, nil
}

// quotedNamesDeep bounds how far a name's own mentions are followed.
const quotedNamesDeep = 8

// mentionedNameNow is the name a page or database is shown by now, each
// mention in it by its own; "" for one nothing answers to.
func mentionedNameNow(app core.App, target mentionTarget, deep int) string {
	spans := mentionedNameSpans(app, target.mention, target.id, mentionHolderPageID(app, target.mention, target.id))
	if len(spans) == 0 {
		return mentionedTitleNow(app, target.mention, target.id)
	}
	said := strings.Builder{}
	for _, span := range spans {
		words := span.Text
		if targets := spansMentionTargets(nil, []graphTextSpan{span}); len(targets) > 0 && deep < quotedNamesDeep {
			words = firstNonempty(mentionedNameNow(app, targets[0], deep+1), words)
		}
		said.WriteString(words)
	}
	return said.String()
}

// quoteLetters are a quote's words, in UTF-16 units, without what a screen
// adds or folds between them — spaces, the "@" of a mention in a name, the
// comma between related rows — and where each stood.
type quoteLetters struct {
	units []uint16
	at    []int
}

func quoteLettersOf(words string) quoteLetters {
	letters := quoteLetters{}
	for index, unit := range utf16.Encode([]rune(words)) {
		if unicode.IsSpace(rune(unit)) || unit == '@' || unit == ',' {
			continue
		}
		letters.units, letters.at = append(letters.units, unit), append(letters.at, index)
	}
	return letters
}

// wholeQuoteUnits is the length a value's quote is cut to on the screen
// (rowPropertyDiscussion.ts).
const wholeQuoteUnits = 200

// placed is the mention at letters [from, to) of the quote.
func (letters quoteLetters) placed(piece quotePiece, from, to int) quoteMentionAt {
	place := *piece.mention
	place.Start, place.End = letters.at[from], letters.at[to-1]+1
	return quoteMentionAt{commentQuoteMentionPlace: place, words: piece.words[0]}
}

// quotePiecesAligned are where the mentions of a text lie in a quote that says
// all of it, or its start where the quote was cut; false for any other quote.
func quotePiecesAligned(quote string, pieces []quotePiece) ([]quoteMentionAt, bool) {
	letters, at, found := quoteLettersOf(quote), 0, []quoteMentionAt{}
	cut := len(utf16.Encode([]rune(quote))) >= wholeQuoteUnits
	for _, piece := range pieces {
		length, matched := 0, false
		for _, words := range piece.words {
			sought, rest := quoteLettersOf(words).units, letters.units[at:]
			if cut && len(sought) > len(rest) {
				sought = sought[:len(rest)]
			}
			if len(sought) <= len(rest) && slices.Equal(rest[:len(sought)], sought) && (!matched || len(sought) > length) {
				length, matched = len(sought), true
			}
		}
		if !matched {
			return nil, false
		}
		if piece.mention != nil && length > 0 {
			found = append(found, letters.placed(piece, at, at+length))
		}
		at += length
	}
	return found, at == len(letters.units)
}

// quotePiecesFound are where mentions lie in a quote of words that aren't
// those a text holds now, each where its longest words first stand and no
// other's do, or at the quote's end where it was cut among them.
func quotePiecesFound(quote string, pieces []quotePiece) []quoteMentionAt {
	letters, taken := quoteLettersOf(quote), []quoteMentionAt{}
	free := func(from, to int) bool {
		return !slices.ContainsFunc(taken, func(other quoteMentionAt) bool {
			return letters.at[from] < other.End && letters.at[to-1] >= other.Start
		})
	}
	type name struct {
		piece int
		units []uint16
	}
	names, placed := []name{}, map[int]bool{}
	for index, piece := range pieces {
		for _, words := range piece.words {
			if units := quoteLettersOf(words).units; piece.mention != nil && len(units) > 0 {
				names = append(names, name{piece: index, units: units})
			}
		}
	}
	slices.SortStableFunc(names, func(a, b name) int { return len(b.units) - len(a.units) })
	for _, name := range names {
		for from := 0; !placed[name.piece] && from+len(name.units) <= len(letters.units); from++ {
			if to := from + len(name.units); slices.Equal(letters.units[from:to], name.units) && free(from, to) {
				taken, placed[name.piece] = append(taken, letters.placed(pieces[name.piece], from, to)), true
			}
		}
	}
	if cut := len(utf16.Encode([]rune(quote))) >= wholeQuoteUnits; cut {
		for _, name := range names {
			for length := min(len(name.units), len(letters.units)); !placed[name.piece] && length > 0; length-- {
				from, to := len(letters.units)-length, len(letters.units)
				if slices.Equal(letters.units[from:], name.units[:length]) && free(from, to) {
					taken, placed[name.piece] = append(taken, letters.placed(pieces[name.piece], from, to)), true
				}
			}
		}
	}
	slices.SortFunc(taken, func(a, b quoteMentionAt) int { return a.Start - b.Start })
	return taken
}
