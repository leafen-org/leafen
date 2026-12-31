package app

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode/utf16"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A mention keeps its target's name as it was written, and that name may
// itself mention a page: one named "Notes on @Payroll", mentioned elsewhere,
// is kept as "Notes on Payroll". Who may open the notes and not the payroll
// read its name there, though the notes' own title leaves it unnamed to them
// (2026-12-30). So how a target stands to its reader (mentionReach) says,
// where it opens and its name holds a mention closed to them, that name as
// they read it, and the mention reads by it — a mention of a block by the
// block's words, the same.

// blockWordsMention asks a reader's closer of the words a mention of a block
// keeps, its target "<page>#<block>": what they hold closed to the reader.
const blockWordsMention = "block-words"

// nameNowMention asks it of the name of what a mention names, its target
// "page:<page>" or "database:<database>": one written by someone who couldn't
// read that name is kept "Untitled" (content_graph_writer_mentions.go), and
// reads by its name now to whoever may open it, on a screen by itself.
const nameNowMention = "name-now"

// mentionNameNow is that name as the reader reads it, "" for one kept with
// words of its own.
func mentionNameNow(closed searchMentionCloser, mention, pageID, databaseID, written string, screen bool) string {
	if closed == nil || written != notionUnresolvedMentionTitle || !searchMentionHasNoWords(mention) {
		return ""
	}
	return closed(nameNowMention, mention+":"+pageID+databaseID).said("", screen)
}

// nameSpansAsRead is typedSpansAsRead of a name's spans, a page's title's or a
// database's, one kept "Untitled" that opens to the reader by its name now: a
// list says a name by what it is sent, knowing nothing yet of the pages it
// mentions.
func nameSpansAsRead(spans []graphTextSpan, closer func() searchMentionCloser) ([]graphTextSpan, bool) {
	read, marked := typedSpansAsRead(spans, closer)
	for index, span := range spans {
		if !searchMentionHasNoWords(span.Mention) || span.Text != notionUnresolvedMentionTitle || span.BlockID != "" {
			continue
		}
		name := mentionNameNow(closer(), span.Mention, span.PageID, span.DatabaseID, span.Text, true)
		if name == "" {
			continue
		}
		if !marked {
			read, marked = slices.Clone(spans), true
		}
		read[index].Text = name
	}
	return read, marked
}

// openMentionNamed is how what nameNowMention asks of stands, by its name now
// where it opens to the reader.
func openMentionNamed(app core.App, closes searchMentionCloser, targetID string) mentionReach {
	mention, id, _ := strings.Cut(targetID, ":")
	reach := closes(mention, id)
	if !reach.opens() {
		return reach
	}
	return mentionReach{name: reach.said(mentionedTitleNow(app, mention, id), true)}
}

// mentionedTitleNow is the title now of what a page or database mention
// names, as it is kept, "" for one nothing answers to.
func mentionedTitleNow(app core.App, mention, targetID string) string {
	if mention != "database" {
		title, _, _ := pageMentionTargetNow(app, targetID)
		return title
	}
	title, _, _ := databaseContainerTitle(app, targetID) // dropped read: words only; unread, the mention keeps its written words
	if source, _, _, found, err := mentionedDataSource(app, targetID); err == nil && found {
		title, _ = mentionedDataSourceName(app, source) // dropped read: as above
	}
	return title
}

// opens is whether the reader may open what the mention names, whatever its
// name holds.
func (reach mentionReach) opens() bool { return reach.standing == mentionStandsOpen }

// holdsClosed is whether what the reader reads there names something closed to
// them, itself or in its name; one missing names nothing they may not read.
func (reach mentionReach) holdsClosed() bool {
	return reach.standing == mentionStandsClosed || strings.ContainsRune(reach.name, closedMentionMark)
}

// said is the name of what a mention names, as the reader reads it where it
// opens to them (name, as it is kept) — on a screen in marks, else in an API's
// or an agent's words.
func (reach mentionReach) said(name string, screen bool) string {
	switch {
	case reach.name == "":
		return name
	case screen:
		return reach.name
	}
	return closedMentionsSaid(reach.name, func(bool) string { return notionUnresolvedMentionTitle })
}

// openMentionReach is how a target that opens to a reader stands: by its name
// alone, or by that name as their closer reads it, where a mention in it is
// closed to them.
func openMentionReach(closes searchMentionCloser, name []graphTextSpan) mentionReach {
	read, marked := nameSpansAsRead(name, func() searchMentionCloser { return closes })
	if !marked {
		return mentionOpens
	}
	return mentionReach{name: spelledName(read)}
}

// mentionedNameSpans is the spans the name of what a mention names is spelled
// from, where they hold a mention: a page's (pageNameSpans), a database's by
// its page's or its first source's, a data source's own, a block's words.
func mentionedNameSpans(app core.App, mention, targetID, pageID string) []graphTextSpan {
	switch mention {
	case "page":
		if spans, mentions := pageNameSpans(app, pageID); mentions {
			return spans
		}
		if made, linked := linkedPageNames(app, []string{pageID})[pageID]; linked {
			return made.madeNameSpans(app)
		}
	case blockWordsMention:
		_, blockID, _ := strings.Cut(targetID, "#")
		block, there, err := pageMentionAnchorBlock(app, pageID, blockID)
		// dropped read: names only; unread, the mention goes as kept
		if err != nil || !there {
			return nil
		}
		// dropped read: names only; unread, the mention goes as kept
		if document, found, err := readPageText(app, pageID); err == nil && found {
			spans, _ := rowPageBlockTextAsItStands(document, block.ID, false)
			return blockWordsSpans(app, block, spans)
		}
	case "database":
		sourceID, _, _, source, err := mentionedDataSource(app, targetID)
		// dropped read: names only; unread, the mention goes as kept
		if err != nil {
			return nil
		}
		if !source {
			if spans, mentions := pageNameSpans(app, pageID); mentions && mcpPageAddressDatabaseContainer(app, pageID) == targetID {
				return spans
			}
			return databaseNameSpans(app, targetID)
		}
		encoded := ""
		// dropped read: names only; unread, the mention goes as kept
		_, _ = queryRow(app.DB().NewQuery(`SELECT [[title_spans]] FROM {{leafen_data_sources}} WHERE [[id]] = {:source}`).
			Bind(dbx.Params{"source": sourceID}), &encoded)
		if strings.Contains(encoded, `"mention"`) {
			return decodeStoredTextSpans(encoded)
		}
	}
	return nil
}

// blockWordsSpans is a block's words as a mention of it says them
// (pageMentionBlockWords), a page or database they mention by "@" and its name.
func blockWordsSpans(app core.App, block storedNotionBlock, spans []graphTextSpan) []graphTextSpan {
	if !querySpansHoldMention(spans) {
		return spans
	}
	say := pageMentionBlockSayer(app, "", block.WorkspaceID)
	words := make([]graphTextSpan, 0, len(spans)+1)
	for _, span := range spans {
		switch {
		case searchMentionHasNoWords(span.Mention):
			words = append(words, graphTextSpan{Text: "@"}, span)
		case span.Mention == "" && span.Equation != "":
			words = append(words, graphTextSpan{Text: "$" + span.Equation + "$"})
		default:
			words = append(words, graphTextSpan{Text: say(span)})
		}
	}
	return words
}

// databaseNameSpans is a database's name in spans, as databaseContainerTitle
// says it: its own, or its sources' as they are listed, one for all of them.
func databaseNameSpans(app core.App, containerID string) []graphTextSpan {
	names, err := databaseContainerAPINames(app, []string{containerID})
	name, found := names[containerID]
	if err == nil && (!found || name.Kind != databaseContainerKindSource || !name.Sourced) {
		names, err = deletedDatabaseAPINames(app, []string{containerID})
		name, found = names[containerID]
	}
	// dropped read: names only; unread, the mention goes as kept
	if err != nil || !found {
		return nil
	}
	if len(name.Sources) == 0 {
		if strings.TrimSpace(spelledName(name.Spans)) != strings.TrimSpace(name.Title) {
			return nil
		}
		return name.Spans
	}
	// Each source's place in the list, by a mark no name holds.
	marks, spans := make([]string, len(name.Sources)), []graphTextSpan{}
	for index := range name.Sources {
		marks[index] = fmt.Sprintf("\x00%d\x00", index)
	}
	for index, part := range strings.Split(notionListedSourceNames(marks), "\x00") {
		at, err := strconv.Atoi(part)
		if index%2 == 0 || err != nil {
			spans = append(spans, graphTextSpan{Text: part})
			continue
		}
		if source := name.Sources[at]; spelledName(source.Spans) == source.Title && source.Title != "" {
			spans = append(spans, source.Spans...)
		} else {
			spans = append(spans, graphTextSpan{Text: notionSourceShownName(source.Title, len(name.Sources))})
		}
	}
	return spans
}

// madeNameSpans is the name a linked database's page goes by with none of its
// own, its source's name in it a mention of that source: a reader the source
// is closed to reads the page without a name (madeNamesAsRead), and a mention
// of the page without the source's in it. One of a source gone is all that
// source's, as nothing tells its name apart; nil for a page with a name of its
// own, and for a source without one.
func (name linkedPageName) madeNameSpans(app core.App) []graphTextSpan {
	source := strings.TrimSpace(name.Source.String)
	if !name.goesByMadeName() || name.Source.Valid && source == "" {
		return nil
	}
	now := name.madeNameNow(madeNameLanguages(app))
	mention := graphTextSpan{Mention: "database", DatabaseID: notionMarkdownDataSourceAddress + name.SourceRecord, Text: source}
	before, after, spelled := strings.Cut(now, source)
	if !name.Source.Valid || !spelled {
		// None of a block's own answers to a mention, as none of what is gone does.
		mention.DatabaseID, mention.Text = cmp.Or(name.SourceID, name.BlockID), now
		return []graphTextSpan{mention}
	}
	return []graphTextSpan{{Text: before}, mention, {Text: after}}
}

// mentionedNameFor is the name of what a mention names that opens to who
// closer reads for — name, as it is kept — with what in it is closed to them
// "Untitled".
func mentionedNameFor(app core.App, closer func() searchMentionCloser, mention, targetID, pageID, name string) string {
	spans := mentionedNameSpans(app, mention, targetID, pageID)
	if !querySpansHoldMention(spans) {
		return name
	}
	return openMentionReach(closer(), spans).said(name, false)
}

// fittedMentionWords is the name of what a mention names as its reader reads it
// (words) in place of those the mention keeps, as long in UTF-16 units, as a
// page's document counts its places by them: its first mark, of what is closed
// to them in it, stands for as many units more, or the name is cut.
func fittedMentionWords(words, written string) string {
	units := func(text string) int { return len(utf16.Encode([]rune(text))) }
	fitted, left := strings.Builder{}, units(written)
	more := left - units(words)
	for _, character := range words {
		if more > 0 && (character == closedMentionMark || character == missingMentionMark) {
			fitted.WriteString(strings.Repeat(string(character), more))
			left, more = left-more, 0
		}
		length := utf16.RuneLen(character)
		if length > left {
			break
		}
		fitted.WriteRune(character)
		left -= length
	}
	return fitted.String() + strings.Repeat(" ", left)
}
