package app

import (
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/reearth/ygo/crdt"
)

// What a reader reads names only the pages it may open: a person, the pages
// they read; an agent, those its person may open that its token reaches
// (mcp_token_tools.go), as its Markdown names the trash
// (mention_agent_trash_closer.go). A page's words keep each mention with its target's
// title as written, so every answer that carries words leaves a mention of a
// page or database its reader can't open unnamed. One it can't open is
// either closed — there, not the reader's to open — or missing: nothing
// answers to its ID (a page deleted for good, an ID an import or an API
// wrote). How an unnamed mention reads is decided here (unnamedMentionWords):
//   - on a person's screen, in one mark the app draws for such a mention: a
//     closed one an eye crossed out and
//     "사용 권한 없음", a missing one a page and "찾을 수 없음", each in its
//     own formatting — in the page's document alone in as many as its name
//     has characters (unnamedMentionPlace);
//   - through the Public API or MCP, "Untitled", as Notion's API gives an
//     integration a mention of a page it can't reach and of one that isn't
//     there alike (seen 2026-11-09) — an agent's Markdown, comment or cell, a
//     search result's database page title — and, in Notion's rich text, a
//     page mention by its ID with no formatting (notion_block_rich_text.go);
//     or not at all: search keeps no mention's words
//     (person_mention_names.go). A page's Markdown names its mentions by
//     its own rule (notion_page_markdown_mentions.go).

// mentionReach is how what a page or database mention names stands to its
// reader. One that isn't mentionOpens doesn't read by the words it keeps.
type mentionReach struct {
	standing mentionStanding
	// name is, for one that opens, its name as the reader reads it, a mention
	// in it closed to them in marks; "" where it holds none
	// (mention_names_inside.go).
	name string
}

type mentionStanding uint8

const (
	mentionStandsOpen mentionStanding = iota
	mentionStandsClosed
	mentionStandsMissing
)

var (
	// mentionOpens: the reader may open it.
	mentionOpens = mentionReach{}
	// mentionClosed: it is there, not the reader's to open.
	mentionClosed = mentionReach{standing: mentionStandsClosed}
	// mentionMissing: nothing answers to its ID.
	mentionMissing = mentionReach{standing: mentionStandsMissing}
)

// unnamedMentionWords is the words of a mention its reader can't open, for
// their screen (one mark, whatever the name) or for an API or MCP
// ("Untitled"); of one that opens, its name as they read it, what in it they
// can't open so. It is given no name of one closed, so no answer tells how
// long one is: two pages closed to a reader read the same, to the byte.
func unnamedMentionWords(reach mentionReach, screen bool) string {
	if reach.name != "" {
		return reach.said("", screen)
	}
	if !screen {
		return notionUnresolvedMentionTitle
	}
	return string(unnamedMentionMark(reach))
}

// unnamedMentionMark is the mark such a mention stands in on a screen.
func unnamedMentionMark(reach mentionReach) rune {
	if reach == mentionMissing {
		return missingMentionMark
	}
	return closedMentionMark
}

// unnamedMentionPlace is the marks of such a mention in a page's document
// alone (collaboration_reader_mentions.go): one for each UTF-16 unit of its
// words as written, as the document counts its places by them. One that opens
// is by its name as they read it, as long (fittedMentionWords).
func unnamedMentionPlace(reach mentionReach, written string) string {
	if reach.name != "" {
		return fittedMentionWords(reach.name, written)
	}
	return mentionMarks(unnamedMentionMark(reach), written)
}

// wordsReader is who reads: a person, or an agent through its token.
type wordsReader struct {
	principalID string
	// token is an agent's, nil for a person reading for themselves.
	token *mcpAuthority
	// opening is a person reading a page they opened, to whom a page opens
	// as it does from a link: in the trash too, and through a share search
	// keeps out of its results.
	opening bool
}

// personReader is a person reading for themselves.
func personReader(principalID string) wordsReader {
	return wordsReader{principalID: principalID}
}

// pageReader is a person reading a page they opened
// (collaboration_reader_mentions.go).
func pageReader(principalID string) wordsReader {
	return wordsReader{principalID: principalID, opening: true}
}

// mcpReader is an agent reading through its token.
func mcpReader(authority mcpAuthority) wordsReader {
	return wordsReader{principalID: authority.PrincipalID, token: &authority}
}

// opens is, of the pages, those the reader may open. To a person reading a
// page they opened, a page of a copy they are still making opens too, as it
// will once made: their copy's body read while it is made named its sub-pages
// closed, and they stayed hidden after it was done (2026-11-11).
func (reader wordsReader) opens(app core.App, pageIDs []string) (map[string]bool, error) {
	if reader.opening {
		open, err := openablePageIDs(app, reader.principalID, pageIDs)
		if err != nil {
			return open, err
		}
		closed := make([]string, 0, len(pageIDs))
		for _, pageID := range pageIDs {
			if !open[pageID] {
				closed = append(closed, pageID)
			}
		}
		toCome, err := pagesOfOwnCopyToCome(app, reader.principalID, closed)
		for pageID := range toCome {
			open[pageID] = true
		}
		return open, err
	}
	readable, err := readablePageIDs(app, reader.principalID, pageIDs)
	if err != nil || reader.token == nil {
		return readable, err
	}
	return mcpAuthorityKeepReached(app, *reader.token, readable)
}

// closes is how the mentions the reader reads stand to it: a page or
// database (through the page holding it) it may not open is unnamed. It
// keeps what it learned for the one answer it serves. To a person reading a
// page they opened, a page of their copy still being made is missing in a
// mention and opens as a sub-page (ownCopyToComeCloser).
func (reader wordsReader) closes(app core.App) searchMentionCloser {
	if reader.opening && reader.token == nil {
		return ownCopyToComeCloser(app, reader.principalID)
	}
	// An agent's words name a mention as its page Markdown does
	// (mention_agent_trash_closer.go).
	if reader.token != nil {
		authority := *reader.token
		closes := agentTrashClosed(app, memoMentionCloser(func(pageID string) bool {
			open, err := mcpAgentOpens(app, authority, []string{pageID})
			return err != nil || !open[pageID]
		}, app))
		if authority.PagesNarrowed {
			return closes
		}
		return linkedSourcesSharedAlone(app, authority.PrincipalID, closes)
	}
	// A database in the trash itself reads closed, as a page there does.
	return linkedSourcesSharedAlone(app, reader.principalID, trashedDatabasesClosed(app, memoMentionCloser(func(pageID string) bool {
		open, err := reader.opens(app, []string{pageID})
		return err != nil || !open[pageID]
	}, app)))
}

// mcpAuthorityOpensPageID says whether an agent's reading may name a page:
// its person reads it and its token reaches it.
func mcpAuthorityOpensPageID(app core.App, authority mcpAuthority, pageID string) bool {
	if pageID == "" {
		return false
	}
	open, err := mcpReader(authority).opens(app, []string{pageID})
	return err == nil && open[pageID]
}

// mcpReaderCloses is how the mentions an agent reads stand to it.
func mcpReaderCloses(app core.App, authority mcpAuthority) searchMentionCloser {
	return mcpReader(authority).closes(app)
}

// mcpReaderCloser is an agent's closer, made once it is first asked.
func mcpReaderCloser(app core.App, authority mcpAuthority) func() searchMentionCloser {
	var closes searchMentionCloser
	return func() searchMentionCloser {
		if closes == nil {
			closes = mcpReaderCloses(app, authority)
		}
		return closes
	}
}

// memoMentionCloser makes a reader's closer from whether a page is closed
// to it, a database standing as the page holding it does, keeping what it
// learned for the one answer it serves. A page nothing answers to — or a
// database with no page holding it — is missing to every reader.
func memoMentionCloser(pageClosed func(pageID string) bool, app core.App) searchMentionCloser {
	known := map[string]mentionReach{}
	var closes searchMentionCloser
	closes = func(mention, targetID string) mentionReach {
		key := mention + ":" + targetID
		if reach, seen := known[key]; seen {
			return reach
		}
		if mention == nameNowMention {
			known[key] = openMentionNamed(app, closes, targetID)
			return known[key]
		}
		pageID := mentionHolderPageID(app, mention, targetID)
		reach := mentionOpens
		switch {
		case pageID == "":
			reach = mentionMissing
		case pageClosed(pageID):
			reach = mentionClosed
			if !pageRecordExists(app, pageID) {
				reach = mentionMissing
			}
		default:
			// Named so while its name is read, which may name it in turn.
			known[key] = mentionOpens
			reach = openMentionReach(closes, mentionedNameSpans(app, mention, targetID, pageID))
		}
		known[key] = reach
		return reach
	}
	return closes
}

// pageRecordExists reports a page, a database page among them, by its ID;
// one it fails to look for counts as there. A page deleted for good is gone
// for every reader at once (page_deletion_hold.go) — in its 30 days, and
// while its deletion job takes it away after them or purged at once — so a
// mention of it, or of a page or database page under it, is "찾을 수 없음"
// too, by the fence a list leaves it out by (pageNotHeldForDeletionSQL): a
// page purged at once read closed, "사용 권한 없음", for the seconds its job
// ran (2026-11-30).
func pageRecordExists(app core.App, pageID string) bool {
	workspace := ""
	if err := app.DB().NewQuery(`SELECT [[workspace]] FROM {{leafen_pages}} WHERE [[id]] = {:id}`).
		Bind(dbx.Params{"id": pageID}).Row(&workspace); err != nil {
		return !errors.Is(err, sql.ErrNoRows)
	}
	shown := 0
	err := app.DB().NewQuery(`SELECT COUNT(*) FROM {{leafen_pages}} [[page]] WHERE [[page]].[[id]] = {:id} AND ` +
		pageNotHeldForDeletionSQL("[[page]]", "{:workspace}")).
		Bind(dbx.Params{"id": pageID, "workspace": workspace}).Row(&shown)
	return err != nil || shown > 0
}

// mcpDatabaseHolderPageID is the page holding a database, "" for none — one
// deleted for good from the trash, in its 30 days, too, missing as one
// purged is (database_mention_held.go); one deleted from its page, in the
// trash, stands by the page it left, as one whose block is in the trash
// does, the page its preview and its address open it alone on
// (deleted_database_opened_alone.go); a data source's mention, named by the
// source's address, stands as the page holding the source's database does
// (data_source_mentions.go).
func mcpDatabaseHolderPageID(app core.App, databaseID string) string {
	// dropped read: a reader's mention, unread, reads as one of no page —
	// closed to them, never opened wider; a write reads it apart
	// (mcpDatabaseHolderPageIDRead).
	pageID, _ := mcpDatabaseHolderPageIDRead(app, databaseID)
	return pageID
}

// mcpDatabaseHolderPageIDRead is mcpDatabaseHolderPageID with the read that
// failed.
func mcpDatabaseHolderPageIDRead(app core.App, databaseID string) (string, error) {
	if pageID, found := mentionedDataSourceHolderPage(app, databaseID); found {
		return pageID, nil
	}
	pageID := ""
	_, err := queryRow(app.DB().NewQuery(`
		SELECT [[container]].[[page_id]] FROM {{leafen_database_containers}} AS [[container]]
		WHERE [[container]].[[id]] = {:id} AND [[container]].[[kind]] = 'source'
			AND NOT `+databaseHeldSQL("[[container]].[[id]]")+` LIMIT 1
	`).Bind(dbx.Params{"id": databaseID}), &pageID)
	if err != nil || pageID != "" {
		return pageID, err
	}
	deleted, err := deletedDatabaseAddressRecord(app, databaseID)
	return deleted.PageID, err
}

// mcpCellAsRead is a title or text cell as an agent reads it: its words
// again from its spans when one of its mentions is closed to the agent.
func mcpCellAsRead(closed searchMentionCloser, property storedNotionDatabaseRowPageProperty) storedNotionDatabaseRowPageProperty {
	if !property.Spans.Valid || !strings.Contains(property.Spans.String, `"mention"`) {
		return property
	}
	if words, hid := spansAsRead(closed, databaseStoredSpans(property.Spans.String)); hid {
		if encoded, err := json.Marshal(words); err == nil {
			property.Value.String, property.Value.Valid = string(encoded), true
		}
	}
	return property
}

// mcpBlockWords is a block's words as an agent reads them, in plain text: a
// mention closed to it reads as in a title (mcpRowTitleAsRead), where the
// page's Markdown leaves it unnamed.
func mcpBlockWords(closed searchMentionCloser, document *crdt.Doc, blockID string) string {
	spans, _ := rowPageBlockTextAsItStands(document, blockID, false)
	words, _ := spansAsRead(closed, spans)
	return words
}

// mcpRowsAsRead puts queried rows' cells as an agent reads them, before any
// answer is made of them: a mention closed to it reads "Untitled", in a
// title or text cell's words and spans alike, and a relation names only the
// rows it may open (mcpRelationsAsRead).
func mcpRowsAsRead(app core.App, authority mcpAuthority, workspaceID string, rows []databaseQueryRow) {
	closed := mcpReaderCloses(app, authority)
	// The related rows its relation cells name, judged below, read at once
	// (database_relation_row_prime.go).
	related := []string{}
	for _, row := range rows {
		for _, value := range row.Values {
			if value.Type == graphValueTypeRelation {
				related = append(related, graphRelationRowIDs(value.Value)...)
			}
		}
	}
	primeMCPRelationRows(app, authority, related)
	relations := mcpRelationsAsRead(app, authority, workspaceID)
	for _, row := range rows {
		for propertyID, value := range row.Values {
			if value.Type == graphValueTypeRelation {
				if read, changed := relations(propertyID, value.Value); changed {
					value.Value = read
					row.Values[propertyID] = value
				}
				continue
			}
			words, hid := spansAsRead(closed, value.Spans)
			if !hid {
				continue
			}
			if encoded, err := json.Marshal(words); err == nil {
				spans := slices.Clone(value.Spans)
				for index := range spans {
					spans[index].Text = searchMentionWords(closed, spans[index])
				}
				value.Value, value.Spans = encoded, spans
				row.Values[propertyID] = value
			}
		}
	}
}

// mcpRelationsAsRead is a relation cell as an agent reads it: the rows it
// may open (notionRelationRowOpen), one in the trash among them, as Notion's
// MCP fetch gives a trashed related page (seen 2026-11-10), which its update
// leaving it out takes out (keepTrashedRelationTargets); a row it can't
// open stays in the cell when it writes it
// (database_relation_closed_targets.go). A row moved to another database
// than the relation propertyID's is left out while it is there
// (database_relation_moved_targets.go); a version's relation, read with no
// property, keeps it. It keeps what it learned for the one answer it serves.
func mcpRelationsAsRead(app core.App, authority mcpAuthority, workspaceID string) func(string, json.RawMessage) (json.RawMessage, bool) {
	shown, elsewhere := mcpRelationRowOpener(app, authority, workspaceID), newRelationRowsElsewhere(app)
	return func(propertyID string, value json.RawMessage) (json.RawMessage, bool) {
		ids := graphRelationRowIDs(value)
		primeMCPRelationRows(app, authority, ids)
		// dropped read: the rows' places read at once; unread, each row is left out below
		placed := elsewhere.prime([]string{propertyID}, ids) == nil
		kept := make([]string, 0, len(ids))
		for _, id := range ids {
			if open, err := shown(id); err != nil || !open {
				continue
			}
			// dropped read: a row whose place can't be read is left out, as one the agent can't open is
			if away, err := elsewhere.away(propertyID, id); placed && err == nil && !away {
				kept = append(kept, id)
			}
		}
		if len(kept) == len(ids) {
			return value, false
		}
		encoded, err := json.Marshal(kept)
		if err != nil {
			return value, false
		}
		return encoded, true
	}
}

// mcpRowTitleAsRead is a database page's title as an agent reads it: its
// title cell's words, or a full-page database's name's (page_name_mentions.go),
// a mention closed to the agent "Untitled".
func mcpRowTitleAsRead(app core.App, closed searchMentionCloser, rowID, title string) string {
	spans, mentions := pageNameSpans(app, rowID)
	if !mentions {
		if read, made := pageMadeNameAsRead(app, func() searchMentionCloser { return closed }, rowID, title, false); made {
			return read
		}
		return title
	}
	if words, hid := spansAsRead(closed, spans); hid {
		return words
	}
	return title
}

// rowTitleSpans is a database page's title cell's spans, and whether they
// hold a mention.
func rowTitleSpans(app core.App, rowID string) ([]graphTextSpan, bool) {
	spans := ""
	// dropped read: names only; unread, the row's title is read without its mentions
	if err := app.DB().NewQuery(`
		SELECT [[value]].[[spans]] FROM {{leafen_database_row_values}} [[value]]
		JOIN {{leafen_database_properties}} [[property]] ON [[property]].[[id]] = [[value]].[[property_id]]
		WHERE [[value]].[[row_id]] = {:rowId} AND [[property]].[[type]] = 'title' LIMIT 1
	`).Bind(dbx.Params{"rowId": rowID}).Row(&spans); err != nil || !strings.Contains(spans, `"mention"`) {
		return nil, false
	}
	return databaseStoredSpans(spans), true
}

// mcpMentionReaches narrows the pages an agent's writing may mention to
// those its token reaches; nil, for a token not narrowed, leaves every page
// its person reads.
func mcpMentionReaches(authority mcpAuthority) func(core.App, pageAuthorization) bool {
	if !authority.PagesNarrowed {
		return nil
	}
	return func(app core.App, target pageAuthorization) bool {
		return mcpAuthorityReachesPage(app, authority, target.Page)
	}
}

// mcpTextHoldsClosed reports a block's text — its live text, or the spans
// its row keeps — holding a mention closed to the agent; a missing one names
// nothing it may not read.
func mcpTextHoldsClosed(deltas []crdt.Delta, content string, closed searchMentionCloser) bool {
	if closed == nil {
		return false
	}
	for _, delta := range deltas {
		if attributesMentionReach(closed, delta.Attributes).holdsClosed() {
			return true
		}
	}
	if !strings.Contains(content, `"mention"`) {
		return false
	}
	stored := struct {
		Rich []graphTextSpan `json:"rich"`
	}{}
	_ = json.Unmarshal([]byte(content), &stored)
	for _, span := range stored.Rich {
		if spanMentionReach(closed, span).holdsClosed() {
			return true
		}
	}
	return false
}
