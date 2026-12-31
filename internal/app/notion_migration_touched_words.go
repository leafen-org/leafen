package app

import (
	"encoding/json"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/reearth/ygo/crdt"
)

// What a run again's places say, for its report and its window's end. The
// report is read by whoever opens the page it is, so its lines say no more
// than each of them may read: a page or database a mention names is named
// where all who read the page the mention stands on open it too, and a cell
// of a property closed to some says its row alone (2026-12-30: a report named
// a page closed to a member who read it, and gave a salary only the
// database's managers see).
//
// Words are kept with each such name marked by the page it is of, and whether
// it is told is asked as the words are (notionMigrationHearing.words): what is
// closed after a report was written goes from it, and comes back
// (notion_migration_report_told_again.go).

const (
	// notionMigrationNameOpens and notionMigrationNameEnds are round a name in
	// kept words, the page it is of before it; no text a write sends holds them.
	notionMigrationNameOpens = '\U000FFFE0'
	notionMigrationNameEnds  = '\U000FFFE1'
	notionMigrationNameOf    = "\x1f"
)

// notionMigrationTouchSayer says a mention in a page's words, a page's or
// database's name marked.
func notionMigrationTouchSayer(app core.App, workspaceID string) func(graphTextSpan) string {
	say, holders := pageMentionBlockSayer(app, "", workspaceID), map[string]string{}
	return func(span graphTextSpan) string {
		if span.Mention != "page" && span.Mention != "database" {
			return say(span)
		}
		named := span.PageID
		if span.Mention == "database" {
			held, read := holders[span.DatabaseID]
			if !read {
				// dropped read: unread, it is said as one nobody opens
				_, _ = queryRow(app.DB().NewQuery(`SELECT [[page_id]] FROM {{leafen_database_containers}} WHERE [[id]]={:id}`).
					Bind(dbx.Params{"id": span.DatabaseID}), &held)
				holders[span.DatabaseID] = held
			}
			named = held
		}
		if named == "" {
			return "@" + notionUnreachableMentionTitle
		}
		name := strings.Map(func(letter rune) rune {
			if letter == notionMigrationNameOpens || letter == notionMigrationNameEnds {
				return -1
			}
			return letter
		}, strings.TrimPrefix(say(span), "@"))
		return "@" + string(notionMigrationNameOpens) + named + notionMigrationNameOf + name + string(notionMigrationNameEnds)
	}
}

// words are kept words of a page as they are told, each name in them where
// those who read the page open what it names.
func (hearing *notionMigrationHearing) words(pageID, kept string) string {
	if !strings.ContainsRune(kept, notionMigrationNameOpens) {
		return kept
	}
	var told strings.Builder
	for {
		before, marked, more := strings.Cut(kept, string(notionMigrationNameOpens))
		told.WriteString(before)
		if !more {
			return notionMigrationTouchCut(told.String())
		}
		mark, after, _ := strings.Cut(marked, string(notionMigrationNameEnds))
		named, name, _ := strings.Cut(mark, notionMigrationNameOf)
		if !hearing.named(pageID, named) {
			name = notionUnreachableMentionTitle
		}
		told.WriteString(name)
		kept = after
	}
}

// named is whether a page or database named on a page is told by its name.
func (hearing *notionMigrationHearing) named(pageID, named string) bool {
	if named == pageID {
		return true
	}
	key := [2]string{pageID, named}
	open, known := hearing.names[key]
	if !known {
		if open = hearing.away || hearing.opened(named); open {
			within, err := pageReadersWithin(hearing.app, pageID, named)
			open = !hearing.failed(err) && within
		}
		hearing.names[key] = open
	}
	return open
}

// notionMigrationTouchWords is what a block reads by, cut to a line's start:
// its text, else what its content holds — a file's name and its caption, a
// table row's cells, a bookmark's address.
func notionMigrationTouchWords(document *crdt.Doc, block storedNotionBlock, say func(graphTextSpan) string) string {
	words := ""
	if block.Type == graphBlockTypeEquation || document != nil {
		words = pageMentionBlockWordsIn(document, block, say)
	}
	if words == "" {
		content := struct {
			Name    string            `json:"name"`
			URL     string            `json:"url"`
			Caption []graphTextSpan   `json:"caption"`
			Cells   [][]graphTextSpan `json:"cells"`
		}{}
		_ = json.Unmarshal([]byte(block.Content), &content)
		cells := make([]string, len(content.Cells))
		for index, cell := range content.Cells {
			cells[index] = pageMentionSpansWords(cell, say)
		}
		held := []string{content.Name, pageMentionSpansWords(content.Caption, say)}
		if strings.TrimSpace(strings.Join(cells, "")) != "" {
			held = append(held, strings.Join(cells, " | "))
		}
		if block.Type == graphBlockTypeBookmark || block.Type == graphBlockTypeEmbed {
			held = append(held, content.URL)
		}
		for _, part := range held {
			if part = strings.TrimSpace(part); part != "" && words != "" {
				words += " · " + part
			} else {
				words += part
			}
		}
	}
	return notionMigrationTouchCut(words)
}

// notionMigrationTouchCut is words on one line, cut to a line's start; a name
// marked in them is cut whole or not at all, and counts as one letter.
func notionMigrationTouchCut(words string) string {
	words = strings.Join(strings.Fields(words), " ")
	letters, last, inName := 0, 0, false
	for at, letter := range words {
		if inName {
			inName = letter != notionMigrationNameEnds
			continue
		}
		if letters++; letters == notionMigrationTouchWordRunes {
			last = at
		} else if letters > notionMigrationTouchWordRunes {
			return words[:last] + "…"
		}
		inName = letter == notionMigrationNameOpens
	}
	return words
}

// notionMigrationTouchedCell is a cell as it stands: its column and what it
// says, the names in it marked.
type notionMigrationTouchedCell struct{ Column, Words string }

// notionMigrationTouchedCells reads the cells of a run's places.
type notionMigrationTouchedCells struct {
	app      core.App
	language string
	say      func(graphTextSpan) string
}

func newNotionMigrationTouchedCells(app core.App, readerID string, say func(graphTextSpan) string) *notionMigrationTouchedCells {
	language, _ := serverTextLanguage(app, readerID, nil) // dropped read: words only; unread, they take the default language
	return &notionMigrationTouchedCells{app: app, language: language, say: say}
}

// read is a row's cell; false for a column deleted since.
func (cells *notionMigrationTouchedCells) read(rowID, propertyID string) (notionMigrationTouchedCell, bool, error) {
	stood := struct {
		Name   string `db:"name"`
		Type   string `db:"type"`
		Config string `db:"config"`
		Value  string `db:"value"`
		Spans  string `db:"spans"`
	}{}
	found, err := queryOne(cells.app.DB().NewQuery(`
		SELECT [[property]].[[name]], [[property]].[[type]], [[property]].[[config]],
			COALESCE([[cell]].[[value]], '') AS [[value]], COALESCE([[cell]].[[spans]], '') AS [[spans]]
		FROM {{leafen_database_properties}} AS [[property]]
		JOIN {{leafen_database_rows}} AS [[row]] ON [[row]].[[id]]={:row} AND [[row]].[[data_source_id]]=[[property]].[[data_source_id]]
		LEFT JOIN {{leafen_database_row_values}} AS [[cell]] ON [[cell]].[[row_id]]=[[row]].[[id]] AND [[cell]].[[property_id]]=[[property]].[[id]]
		WHERE [[property]].[[id]]={:property}
			AND NOT EXISTS (SELECT 1 FROM {{leafen_database_property_trash}} AS [[gone]] WHERE [[gone]].[[property_id]]=[[property]].[[id]])
	`).Bind(dbx.Params{"row": rowID, "property": propertyID}), &stood)
	if err != nil || !found {
		return notionMigrationTouchedCell{}, false, err
	}
	return notionMigrationTouchedCell{Column: stood.Name, Words: notionMigrationTouchCut(notionMigrationTouchedCellWords(
		cells.language, stood.Type, stood.Config, graphRowValue{Value: json.RawMessage(stood.Value), Spans: databaseStoredSpans(stood.Spans)}, cells.say))}, true, nil
}

// notionMigrationTouchedCellWords is a cell's value as the report says it.
func notionMigrationTouchedCellWords(language, propertyType, config string, value graphRowValue, say func(graphTextSpan) string) string {
	if len(value.Value) == 0 || string(value.Value) == "null" {
		if propertyType != graphValueTypeCheckbox {
			return ""
		}
		value.Value = json.RawMessage("false")
	}
	if querySpansHoldMention(value.Spans) {
		return strings.TrimSpace(pageMentionSpansWords(value.Spans, say))
	}
	if propertyType == graphValueTypeRelation {
		return notionMigrationRelationWords(graphRelationRowIDs(value.Value), say)
	}
	words := strings.TrimSpace(notionMigrationCellWords(language, notionMigrationVerifyCell{Type: propertyType, Config: config, Value: string(value.Value)}, nil, ""))
	if propertyType == graphValueTypeCheckbox {
		return notionMigrationCheckedWords(language, words)
	}
	return words
}

func notionMigrationCheckedWords(language, checked string) string {
	switch {
	case language == accountLanguageKo && checked == "true":
		return "체크됨"
	case language == accountLanguageKo:
		return "체크 안 됨"
	case checked == "true":
		return "Checked"
	}
	return "Unchecked"
}
