package app

import (
	"context"
	"encoding/json"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A simple table's column widths and the colors of its columns, rows and cells
// aren't in Notion's block API, and are in the Markdown its API gives of the
// page (seen 2026-12-30, a table sized and colored on Notion's screen: <col
// width="160">, <td color="orange_bg">). A move left them at their defaults
// and its report said Notion gives them to no connection. So a table's rows,
// as they are read, are looked for among the tables of their page's Markdown
// (notionImportPageMarkdown, which a move reads of every page for what else it
// tells), and the table and its rows take what it says.
//
// Markdown names no block, so a table is known by what it holds: as wide, with
// the same headings, and the same words in every cell. Two tables alike in all
// of it on one page may look otherwise, and which is which can't be told; nor
// can any on a page whose Markdown Notion cut short, past whose end one's twin
// may stand, or one it wrote otherwise than its block API does. No table may
// take another's look: such a one comes without, and is told of as a block that
// came without some of its settings, unless the whole Markdown shows no table
// of the page has a look.

// notionImportMarkdownTable is a table of a page's Markdown.
type notionImportMarkdownTable struct {
	Table graphTableBlockContent
	// Rows are its rows' looks, and Keys what each says, cell by cell.
	Rows []graphTableRowBlockContent
	Keys []string
}

// looks is whether anything of a table is not at its default.
func (table notionImportMarkdownTable) looks() bool {
	return len(table.Table.ColumnWidths) > 0 || len(table.Table.ColumnColors) > 0 || table.Table.FitPageWidth ||
		slices.ContainsFunc(table.Rows, func(row graphTableRowBlockContent) bool { return row.Color != "" || len(row.CellColors) > 0 })
}

// alike is whether two tables look the same.
func (table notionImportMarkdownTable) alike(other notionImportMarkdownTable) bool {
	return slices.Equal(table.Table.ColumnWidths, other.Table.ColumnWidths) && slices.Equal(table.Table.ColumnColors, other.Table.ColumnColors) &&
		table.Table.FitPageWidth == other.Table.FitPageWidth &&
		slices.EqualFunc(table.Rows, other.Rows, func(a, b graphTableRowBlockContent) bool {
			return a.Color == b.Color && slices.Equal(a.CellColors, b.CellColors)
		})
}

// notionImportTableRowKey is what a row says, cell by cell: its words, however
// they are spaced, without what it mentions, which the two write otherwise.
func notionImportTableRowKey(row graphTableRowBlockContent) string {
	cells := make([]string, len(row.Cells))
	for index, spans := range row.Cells {
		words, _ := notionImportMarkdownLineSources(spans)
		cells[index] = strings.Join(strings.Fields(words), " ")
	}
	return strings.Join(cells, "\x1f")
}

// readNotionImportMarkdownTables are the tables of a page's "v2" Markdown, in
// its order, and whether all of them could be read. Each is read by itself, so
// that nothing else of the page keeps one from it: one with a look, or without
// headings, as a <table>, any other as lines of | cells | (seen 2026-12-30).
func readNotionImportMarkdownTables(markdown string) ([]notionImportMarkdownTable, bool) {
	tables, all := []notionImportMarkdownTable{}, true
	held, piped, fence := []string(nil), false, ""
	end := func() {
		table, read := readNotionImportMarkdownTable(strings.Join(held, "\n"))
		if read {
			tables = append(tables, table)
		}
		all, held, piped = all && read, nil, false
	}
	for _, line := range strings.Split(markdown, "\n") {
		line = strings.TrimSpace(line)
		if piped && !strings.HasPrefix(line, "|") {
			end()
		}
		switch {
		case held != nil:
			if held = append(held, line); line == "</table>" {
				end()
			}
		// What a code block says is no table.
		case fence != "":
			if strings.HasPrefix(line, fence) && strings.Trim(line, "`") == "" {
				fence = ""
			}
		case strings.HasPrefix(line, "```"):
			fence = line[:len(line)-len(strings.TrimLeft(line, "`"))]
		case notionMarkdownTableOpenPattern.MatchString(line):
			held = []string{line}
		case strings.HasPrefix(line, "|"):
			held, piped = []string{line}, true
		}
	}
	if piped {
		end()
	}
	return tables, all && held == nil
}

func readNotionImportMarkdownTable(markdown string) (notionImportMarkdownTable, bool) {
	read, _, err := notionMarkdownVersion2Input(markdown)
	if err != nil {
		return notionImportMarkdownTable{}, false
	}
	items, err := parseNotionMarkdown(read, false, nil)
	if err != nil || len(items) == 0 || items[0].Type != graphBlockTypeTable {
		return notionImportMarkdownTable{}, false
	}
	table := notionImportMarkdownTable{}
	if table.Table, err = parseGraphTableBlockContent(items[0].Content); err != nil {
		return table, false
	}
	for _, item := range items[1:] {
		row, err := parseGraphTableRowBlockContent(item.Content)
		if item.Type != graphBlockTypeTableRow || err != nil {
			return table, false
		}
		table.Keys = append(table.Keys, notionImportTableRowKey(row))
		row.Cells = nil
		table.Rows = append(table.Rows, row)
	}
	return table, true
}

// tableLook is the table of a page's Markdown a listing of a table's rows is
// of, none where that has no look, and whether it is told: from is the place of
// the first of them, and whole says the listing ends the table. Where the page
// may hold a table that wasn't read, one that was may be its twin.
func (reading notionImportPageReading) tableLook(held graphTableBlockContent, keys []string, from int, whole bool) (notionImportMarkdownTable, bool) {
	if reading.TablesCut {
		return notionImportMarkdownTable{}, false
	}
	found, any := notionImportMarkdownTable{}, false
	for _, table := range reading.Tables {
		if table.Table.TableWidth != held.TableWidth || table.Table.HasColumnHeader != held.HasColumnHeader ||
			table.Table.HasRowHeader != held.HasRowHeader || len(table.Keys) < from+len(keys) || whole && len(table.Keys) != from+len(keys) ||
			!slices.Equal(table.Keys[from:from+len(keys)], keys) {
			continue
		}
		if any && !found.alike(table) {
			return notionImportMarkdownTable{}, false
		}
		found, any = table, true
	}
	return found, any || !slices.ContainsFunc(reading.Tables, notionImportMarkdownTable.looks)
}

// lookNotionImportTableRows gives the rows of a table one listing staged, and
// with the first of them the table, the look their page's Markdown shows. The
// table's own source, staged before, is given back to take its place.
func lookNotionImportTableRows(
	ctx context.Context, app core.App, client notionProviderClient, jobID string, discovery notionImportPageDiscovery,
	whole bool, staged []stagedNotionSource,
) ([]stagedNotionSource, *notionImportSourceTakeover, error) {
	rows := []int{}
	for index, source := range staged {
		if source.Kind == graphBlockTypeTableRow && source.ParentSourceID == discovery.SourceID {
			rows = append(rows, index)
		}
	}
	// A template button's are no blocks of a page, and a Leafen file tells its
	// own (notion_bundle_block_settings.go).
	if len(rows) == 0 || discovery.Blueprint || client.readsBundle() {
		return staged, nil, nil
	}
	stored := storedNotionSource{}
	if err := app.DB().NewQuery(`
		SELECT [[source_id]], [[kind]], [[parent_source_id]], [[parent_kind]], [[position]], [[title]], [[text]]
		FROM {{leafen_notion_import_sources}} WHERE [[job_id]] = {:jobId} AND [[source_id]] = {:sourceId}
	`).Bind(dbx.Params{"jobId": jobID, "sourceId": discovery.SourceID}).One(&stored); err != nil {
		return staged, nil, err
	}
	held, err := parseGraphTableBlockContent(json.RawMessage(stored.Text))
	if err != nil {
		return staged, nil, err
	}
	contents, keys := make([]graphTableRowBlockContent, len(rows)), make([]string, len(rows))
	for at, index := range rows {
		if contents[at], err = parseGraphTableRowBlockContent(json.RawMessage(staged[index].Text)); err != nil {
			return staged, nil, err
		}
		keys[at] = notionImportTableRowKey(contents[at])
	}
	reading, err := notionImportTablesOf(ctx, app, client, jobID, discovery.SourceID)
	if err != nil {
		return staged, nil, err
	}
	from := staged[rows[0]].Position
	look, told := reading.tableLook(held, keys, from, whole)
	if !told {
		for _, index := range rows {
			staged[index].unlooked()
		}
		if from > 0 {
			return staged, nil, nil
		}
		table, err := notionImportTableTakenOver(app, jobID, stored)
		if err != nil {
			return staged, nil, err
		}
		table.source.unlooked()
		return append(staged, stagedNotionSource{
			SourceID: discovery.SourceID + "#" + notionImportIssueSettingOmitted, Kind: "issue", ParentSourceID: stored.ParentSourceID,
			ParentKind: stored.ParentKind, Position: stored.Position, Title: graphBlockTypeTable, Text: notionImportIssueSettingOmitted,
		}), table, nil
	}
	if len(look.Rows) == 0 {
		return staged, nil, nil
	}
	for at, index := range rows {
		row, told := look.Rows[from+at], []string{}
		if contents[at].Color = row.Color; row.Color != "" {
			told = append(told, "color")
		}
		if contents[at].CellColors = row.CellColors; len(row.CellColors) > 0 {
			told = append(told, "cellColors")
		}
		if len(told) > 0 {
			if err := staged[index].tellMore(contents[at], told...); err != nil {
				return staged, nil, err
			}
		}
	}
	if from > 0 {
		return staged, nil, nil
	}
	keysTold := []string{}
	if held.ColumnWidths = look.Table.ColumnWidths; len(held.ColumnWidths) > 0 {
		keysTold = append(keysTold, "columnWidths")
	}
	if held.ColumnColors = look.Table.ColumnColors; len(held.ColumnColors) > 0 {
		keysTold = append(keysTold, "columnColors")
	}
	if held.FitPageWidth = look.Table.FitPageWidth; held.FitPageWidth {
		keysTold = append(keysTold, "fitPageWidth")
	}
	if len(keysTold) == 0 {
		return staged, nil, nil
	}
	table, err := notionImportTableTakenOver(app, jobID, stored)
	if err != nil {
		return staged, nil, err
	}
	return staged, table, table.source.tellMore(held, keysTold...)
}

// notionImportTableTakenOver is a table's staged source in its own place, its
// rows still being read.
func notionImportTableTakenOver(app core.App, jobID string, stored storedNotionSource) (*notionImportSourceTakeover, error) {
	history, err := notionImportStagedHistory(app, jobID, stored.SourceID)
	return &notionImportSourceTakeover{sourceID: stored.SourceID, source: stagedNotionSource{
		SourceID: stored.SourceID, Kind: stored.Kind, ParentSourceID: stored.ParentSourceID, ParentKind: stored.ParentKind,
		Position: stored.Position, Title: stored.Title, Text: stored.Text, DiscoveryStatus: notionImportPageDiscoveryPending, History: &history,
	}}, err
}

// unlooked marks a staged table or row as one whose look couldn't be read.
func (source *stagedNotionSource) unlooked() {
	if source.History != nil {
		history := *source.History
		history.Unlooked = true
		source.History = &history
	}
}

// lookedAsStored is a staged table's or row's content with the look its block
// has here where the source's couldn't be read: a run again that couldn't would
// take the look an earlier one brought for one the source took away.
func lookedAsStored(app core.App, jobID string, source storedNotionSource, stored string) (string, error) {
	if source.Kind != graphBlockTypeTable && source.Kind != graphBlockTypeTableRow {
		return source.Text, nil
	}
	history, err := notionImportStagedHistory(app, jobID, source.SourceID)
	if err != nil || !history.Unlooked {
		return source.Text, err
	}
	var encoded []byte
	if source.Kind == graphBlockTypeTable {
		now, err := parseGraphTableBlockContent(json.RawMessage(source.Text))
		if err != nil {
			return source.Text, err
		}
		if here, err := parseGraphTableBlockContent(json.RawMessage(stored)); err == nil && here.TableWidth == now.TableWidth {
			now.ColumnWidths, now.ColumnColors, now.FitPageWidth = here.ColumnWidths, here.ColumnColors, here.FitPageWidth
		}
		encoded, err = json.Marshal(now)
		return string(encoded), err
	}
	now, err := parseGraphTableRowBlockContent(json.RawMessage(source.Text))
	if err != nil {
		return source.Text, err
	}
	if here, err := parseGraphTableRowBlockContent(json.RawMessage(stored)); err == nil && len(here.Cells) == len(now.Cells) {
		now.Color, now.CellColors = here.Color, here.CellColors
	}
	encoded, err = json.Marshal(now)
	return string(encoded), err
}

// readsBundle is whether the client reads a staged bundle on this server.
func (client notionProviderClient) readsBundle() bool {
	if client.client == nil {
		return false
	}
	_, bundle := client.client.Transport.(notionBundleTransport)
	return bundle
}

// notionImportTablesOf reads the page a table is on for its tables: none where
// Notion gives no Markdown of it.
func notionImportTablesOf(
	ctx context.Context, app core.App, client notionProviderClient, jobID, tableID string,
) (notionImportPageReading, error) {
	unread := notionImportPageReading{TablesCut: true}
	pageID, err := notionImportBlockPage(app, jobID, tableID, "block")
	if err != nil || pageID == "" {
		return unread, err
	}
	reading, _, err := notionImportPageMarkdown(ctx, client, jobID, pageID)
	return reading, err
}
