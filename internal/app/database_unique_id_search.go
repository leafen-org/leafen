package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A database item is found by its unique ID, as Notion's search finds it
// (seen 2026-12-05 twice, in two tabs a few minutes apart: "W3UQZX-4", or
// "w3uqzx-4", listed the item holding that ID first, an ID no item held
// none of them): the ID as its table shows it, its prefix and number ("HQ-2"),
// or its number alone without a prefix, is a line of the item's search text
// (databaseRowSearchValueText). A new prefix renames every item's ID, so the
// write of the property marks the items holding one for search
// (writeDatabasePropertyRecordFound), as an option renamed does.
//
// An ID with a prefix is found only by the whole of it, as Notion's search
// finds it (seen 2026-12-05 twice, in tabs at different times: "KQZV" and
// "KQZV-" listed no item, "KQZV-2" and "kqzv-3" the item holding it, "KQZV 3"
// not that item). Its line is one word of the index, marked by private-use
// characters (searchUniqueIDMark, searchUniqueIDHyphen), which the index
// takes as a word's own letters and no keyword holds (workspaceSearchWords):
// no word a person types starts it, so the prefix alone, its number alone or
// the two apart reach nothing, and keywords written as an ID ask that word
// besides their own (searchUniqueIDQueryTerm). The line is shown as the
// table shows the ID (searchLineShown), and the index adds no grams for it
// (searchWithoutUniqueIDs).

const (
	searchUniqueIDMark   = '\uE001'
	searchUniqueIDHyphen = '\uE002'
)

// databaseUniqueIDSearchText is an ID value as its table shows it.
func databaseUniqueIDSearchText(value databaseRowSearchValue) string {
	var number float64
	if json.Unmarshal([]byte(value.Value), &number) != nil {
		return ""
	}
	text := strconv.FormatFloat(number, 'f', -1, 64)
	if prefix := uniqueIDConfigPrefix(json.RawMessage(value.Config)); prefix != "" {
		text = prefix + "-" + text
	}
	return text
}

// searchUniqueIDWord is an ID as an item's search text keeps it: with a
// prefix, one word of the index; a number alone as it is.
func searchUniqueIDWord(shown string) string {
	if !strings.Contains(shown, "-") {
		return shown
	}
	return string(searchUniqueIDMark) + strings.ReplaceAll(shown, "-", string(searchUniqueIDHyphen))
}

var searchUniqueIDShownReplacer = strings.NewReplacer(string(searchUniqueIDMark), "", string(searchUniqueIDHyphen), "-")

// searchUniqueIDShown is a line of search text with its IDs as their table
// shows them.
func searchUniqueIDShown(line string) string {
	if !strings.ContainsRune(line, searchUniqueIDMark) {
		return line
	}
	return searchUniqueIDShownReplacer.Replace(line)
}

// searchWithoutUniqueIDs is a line of folded search text without its IDs'
// words, a space for each, whose grams the index doesn't add.
func searchWithoutUniqueIDs(line string) string {
	at := strings.IndexRune(line, searchUniqueIDMark)
	if at < 0 {
		return line
	}
	kept := strings.Builder{}
	for at >= 0 {
		kept.WriteString(line[:at])
		kept.WriteByte(' ')
		line = line[at+utf8.RuneLen(searchUniqueIDMark):]
		end := strings.IndexFunc(line, func(r rune) bool {
			return r != searchUniqueIDHyphen && !unicode.IsLetter(r) && !unicode.IsDigit(r) && !unicode.IsMark(r)
		})
		if end < 0 {
			line = ""
			break
		}
		line = line[end:]
		at = strings.IndexRune(line, searchUniqueIDMark)
	}
	kept.WriteString(line)
	return kept.String()
}

// searchUniqueIDQueryPattern is keywords written as an ID with a prefix: a
// letter, letters, digits or hyphens, then a hyphen and the number.
var searchUniqueIDQueryPattern = regexp.MustCompile(`^\p{L}[\p{L}\p{N}-]*-[0-9]+$`)

// searchUniqueIDQueryTerm is the index's word for keywords written as an ID
// ("HQ-2", any case, marks at its ends aside), as a match asks it; "" for
// others.
func searchUniqueIDQueryTerm(field string) string {
	field = strings.TrimFunc(field, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	if !searchUniqueIDQueryPattern.MatchString(field) {
		return ""
	}
	return `"` + searchUniqueIDWord(foldSearchText(field)) + `"`
}

// readUniqueIDs keeps, for each word and joined run a part of the keywords
// gives, the index's word for the ID its field writes, or "": a run is the
// ID's when the part is the ID alone; beside other words it is their words
// side by side, which the ID's own word doesn't hold.
func (keywords *workspaceSearchKeywords) readUniqueIDs(text string) {
	fields := strings.Fields(text)
	for _, field := range fields {
		id := searchUniqueIDQueryTerm(field)
		words, _ := workspaceSearchKeywordWords(workspaceSearchWords(field))
		for range words {
			keywords.UniqueIDs = append(keywords.UniqueIDs, id)
		}
	}
	for range workspaceSearchJoinedRuns(text) {
		id := ""
		if len(fields) == 1 {
			id = searchUniqueIDQueryTerm(fields[0])
		}
		keywords.JoinedUniqueIDs = append(keywords.JoinedUniqueIDs, id)
	}
}

// uniqueID is the index's word for the ID the word at an index of Words
// writes with the others of its field, or "".
func (keywords workspaceSearchKeywords) uniqueID(index int) string {
	if index < len(keywords.UniqueIDs) {
		return keywords.UniqueIDs[index]
	}
	return ""
}

// joinedUniqueID is the index's word for the ID a joined run writes, or "".
func (keywords workspaceSearchKeywords) joinedUniqueID(index int) string {
	if index < len(keywords.JoinedUniqueIDs) {
		return keywords.JoinedUniqueIDs[index]
	}
	return ""
}

// databaseUniqueIDPrefixChanged is whether a write of an ID property gives it
// another prefix than the one it has.
func databaseUniqueIDPrefixChanged(app core.App, property graphProperty) (bool, error) {
	if property.Type != graphValueTypeUniqueID {
		return false, nil
	}
	stored := struct {
		Type   string `db:"type"`
		Config string `db:"config"`
	}{}
	err := app.DB().NewQuery(`SELECT [[type]], [[config]] FROM {{leafen_database_properties}} WHERE [[id]]={:id}`).
		Bind(dbx.Params{"id": property.ID}).One(&stored)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return stored.Type == graphValueTypeUniqueID &&
		uniqueIDConfigPrefix(json.RawMessage(stored.Config)) != uniqueIDConfigPrefix(property.Config), nil
}

// markDatabaseUniqueIDRowsSearchDirty marks for search the rows holding an ID
// of a property.
func markDatabaseUniqueIDRowsSearchDirty(app core.App, workspaceID, propertyID string) error {
	rows := []string{}
	if err := app.DB().NewQuery(`
		SELECT [[cell]].[[row_id]] FROM {{leafen_database_row_values}} AS [[cell]]
		JOIN {{leafen_pages}} AS [[page]] ON [[page]].[[id]] = [[cell]].[[row_id]] AND [[page]].[[notion_import_staging]] = 0
		WHERE [[cell]].[[property_id]] = {:propertyId}
	`).Bind(dbx.Params{"propertyId": propertyID}).Column(&rows); err != nil {
		return err
	}
	return markDatabaseRowsSearchDirty(context.Background(), app, workspaceID, rows)
}

// requeueSearchRowUniqueIDs is migration 915's content: the entry of a
// database item holding an ID is made again, with its ID, which entries made
// before left out.
func requeueSearchRowUniqueIDs(app core.App) error {
	_, err := app.DB().NewQuery(`
		INSERT INTO {{leafen_search_dirty}} ([[page_id]], [[workspace_id]], [[version]], [[enqueued_at]])
		SELECT [[entry]].[[page_id]], [[entry]].[[workspace_id]], 1, {:now} FROM {{leafen_search_pages}} [[entry]]
		WHERE EXISTS (SELECT 1 FROM {{leafen_database_row_values}} [[cell]]
			JOIN {{leafen_database_properties}} [[property]] ON [[property]].[[id]] = [[cell]].[[property_id]]
			WHERE [[cell]].[[row_id]] = [[entry]].[[page_id]] AND [[property]].[[type]] = {:uniqueID})
		ON CONFLICT ([[page_id]]) DO UPDATE SET
			[[workspace_id]] = excluded.[[workspace_id]],
			[[version]] = [[leafen_search_dirty]].[[version]] + 1,
			[[enqueued_at]] = excluded.[[enqueued_at]]
	`).Bind(dbx.Params{"now": time.Now().UnixMilli(), "uniqueID": graphValueTypeUniqueID}).Execute()
	return err
}

func validateSearchRowUniqueIDsRequeued(app core.App) error {
	for _, table := range []string{"leafen_search_pages", "leafen_search_dirty", "leafen_database_row_values", "leafen_database_properties"} {
		if !app.HasTable(table) {
			return fmt.Errorf("search row unique IDs: the table %s is missing", table)
		}
	}
	return nil
}
