package app

import (
	"context"
	"encoding/json"
	"slices"
	"strconv"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Where a move finds the pages and databases Notion leaves out of a page's
// list of blocks because the connection isn't on them
// (notion_import_not_given.go): the page's "v2" Markdown keeps an <unknown/>
// line where each stands, by its ID, and names them all in unknown_block_ids
// (seen 2026-12-27). So when a page's list is read to its end its Markdown is
// read too — one read, and none for a page already read so for another
// reason (notionImportPageMarkdown) — and a page naming one the list didn't
// give is looked at again once every block is staged: each such ID is asked
// for, and one Notion won't give takes its place in the page's body as the
// Markdown has it. So does a page or database Notion gives only by now: the
// connection was added to it while the run read the rest, and it comes with
// the next. A block of a kind Notion doesn't give says its kind in the line
// (alt), and is reported as one (notion_import_block_not_given.go).
//
// A row with no blocks isn't read: most rows of a database hold none, and
// each would cost a read. So a row holding nothing but pages the connection
// isn't on says none of them.

const (
	// notionImportNotGivenCursor begins the cursor of a page waiting to be
	// looked at so, with how many of its IDs were.
	notionImportNotGivenCursor = "not-given:"
	// notionImportNotGivenAsks is how many IDs a turn asks Notion for.
	notionImportNotGivenAsks = 20
)

// notionImportNotGivenReading is what a page's Markdown tells of the blocks
// it has no words for: their IDs, the last on the page first, and the page's
// lines, among which those with a place stand.
type notionImportNotGivenReading struct {
	IDs   []string
	Lines []notionImportNotGivenMarkdownLine
}

// notionImportNotGivenMarkdownLine is one block of a page's Markdown: the
// line it sits under (-1 for the page), the ID it names — an unknown block's,
// a sub-page's or a database's — and its words without mentions. Unknown is
// an unknown block's line, and Said one saying of what kind it is.
type notionImportNotGivenMarkdownLine struct {
	Parent        int
	ID            string
	Key           string
	Unknown, Said bool
}

// readNotionImportNotGiven reads a page's Markdown for the blocks it names
// as unknown without saying of what kind; nil when it names none.
func readNotionImportNotGiven(markdown string, unknown []string) *notionImportNotGivenReading {
	if len(unknown) == 0 && !strings.Contains(markdown, "<"+notionMarkdownUnknownTag) {
		return nil
	}
	lines := notionImportNotGivenLines(markdown)
	named, said := []string{}, map[string]bool{}
	for _, line := range lines {
		if id, valid := normalizeNotionUUIDRequest(line.ID); valid && line.Unknown && line.Said {
			said[id] = true
		} else if valid && line.Unknown && !slices.Contains(named, id) {
			named = append(named, id)
		}
	}
	for _, id := range unknown {
		if id, valid := normalizeNotionUUIDRequest(strings.TrimSpace(id)); valid && !said[id] && !slices.Contains(named, id) {
			named = append(named, id)
		}
	}
	if len(named) == 0 {
		return nil
	}
	slices.Reverse(named)
	return &notionImportNotGivenReading{IDs: named, Lines: lines}
}

// notionImportNotGivenLines are a page's Markdown's blocks, as a "v2" write
// reads them; none when it can't be read as one.
func notionImportNotGivenLines(markdown string) []notionImportNotGivenMarkdownLine {
	read, _, err := notionMarkdownVersion2Input(markdown)
	if err != nil {
		return nil
	}
	items, err := parseNotionMarkdown(read, false, nil)
	if err != nil {
		return nil
	}
	index, lines := map[string]int{}, make([]notionImportNotGivenMarkdownLine, 0, len(items))
	for _, item := range items {
		index[item.ID] = len(lines)
		line := notionImportNotGivenMarkdownLine{Parent: -1}
		if parent, found := index[item.ParentID]; found && item.ParentID != "" {
			line.Parent = parent
		}
		tag := notionMarkdownTag{}
		switch {
		case item.Type == notionMarkdownReferenceBlock && json.Unmarshal(item.Content, &tag) == nil && tag.Tag == notionMarkdownUnknownTag:
			line.ID, line.Unknown = notionScopeID(notionMarkdownUnknownKey(tag.URL)), true
			if match := notionMarkdownUnknownPattern.FindStringSubmatch(tag.Line); match != nil {
				line.Said = notionMarkdownAttributes(match[1])["alt"] != ""
			}
		case item.Type == notionMarkdownReferenceBlock:
			line.ID = notionMarkdownKey(tag.URL)
		case len(item.Spans) > 0:
			line.Key, _ = notionImportMarkdownLineSources(item.Spans)
		default:
			line.Key = item.Text
		}
		lines = append(lines, line)
	}
	return lines
}

// notionImportNotGivenWaits is the cursor a page or row read to its end waits
// with to be looked at for what its list left out, "" when it left out none
// it can tell: one in a template, a wiki's Home, which has no Markdown, a row
// with no blocks, and what a bundle brings, which holds all there is, aren't
// looked at.
func notionImportNotGivenWaits(
	ctx context.Context, app core.App, client notionProviderClient, job storedJob, payload notionImportJobPayload,
	sourceID, kind string, blueprint, holds bool,
) (string, error) {
	if _, wikiHome := notionImportWikiHome(sourceID); wikiHome || blueprint || kind != "page" && (kind != "row" || !holds) {
		return "", nil
	}
	if payload.MigrationID != "" && moveSourceTool(app, payload.MigrationID) != "" {
		return "", nil
	}
	reading, _, err := notionImportPageMarkdown(ctx, client, job.ID, sourceID)
	if err != nil || reading.NotGiven == nil {
		return "", err
	}
	return notionImportNotGivenCursor + "0", nil
}

// waitNotionImportRootNotGiven has a root page, whose blocks its own turns
// read, wait so among the job's pages.
func waitNotionImportRootNotGiven(app core.App, jobID, rootID, cursor string) error {
	if cursor == "" {
		return nil
	}
	_, err := app.DB().NewQuery(`
		UPDATE {{leafen_notion_import_sources}} SET [[discovery_status]]='pending', [[discovery_cursor]]={:cursor}
		WHERE [[job_id]]={:jobId} AND [[source_id]]={:sourceId} AND [[kind]]='page' AND [[discovery_status]]='complete'
	`).Bind(dbx.Params{"jobId": jobID, "sourceId": rootID, "cursor": cursor}).Execute()
	return err
}

// searchNotionImportNotGiven asks Notion for a window of the IDs a page's
// list left out, and stages those it says aren't there where the page's
// Markdown has them.
func (r *durableJobRunner) searchNotionImportNotGiven(
	ctx context.Context, job storedJob, payload notionImportJobPayload, client notionProviderClient,
	discovery notionImportPageDiscovery,
) error {
	advance := &notionImportPageDiscoveryAdvance{
		SourceID: discovery.SourceID, Kind: discovery.Kind, ExpectedCursor: discovery.Cursor,
		ExpectedPosition: discovery.Position, NextPosition: discovery.Position, Complete: true,
	}
	reading, _, err := notionImportPageMarkdown(ctx, client, job.ID, discovery.SourceID)
	if err != nil {
		return err
	}
	// dropped read: a cursor of this job's own; one that isn't a number starts over
	from, _ := strconv.Atoi(strings.TrimPrefix(discovery.Cursor, notionImportNotGivenCursor))
	if reading.NotGiven == nil || from >= len(reading.NotGiven.IDs) {
		return r.commitNotionDiscoveryWithPage(job, payload, nil, advance)
	}
	staged, err := notionImportStagedIDs(r.app, job.ID, reading.NotGiven.IDs)
	if err != nil {
		return err
	}
	runPlan, err := loadNotionMigrationRunPlan(r.app, job.Owner, payload)
	if err != nil {
		return err
	}
	sources, places := []stagedNotionSource{}, newNotionImportNotGivenPlaces(r.app, job.ID, discovery, reading.NotGiven.Lines, staged)
	to := min(from+notionImportNotGivenAsks, len(reading.NotGiven.IDs))
	for _, id := range reading.NotGiven.IDs[from:to] {
		if staged[id] || runPlan.skips(id) {
			continue
		}
		block, err := client.block(ctx, id)
		if err != nil && !notionProviderRefused(err) {
			return err
		}
		if err == nil && block.Type != "child_page" && block.Type != "child_database" {
			continue
		}
		place, err := places.of(id)
		if err != nil {
			return err
		}
		mentioned, err := notionImportMentioningLine(r.app, job.ID, id)
		if err != nil {
			return err
		}
		found, err := notionImportNotGivenSources(r.app, payload.MigrationID, place.Blueprint,
			place.ParentSourceID, place.ParentKind, place.Position, id, mentioned, notionImportIssuePageNotGiven)
		if err != nil {
			return err
		}
		sources = append(sources, found...)
	}
	if to < len(reading.NotGiven.IDs) {
		advance.NextCursor, advance.Complete = notionImportNotGivenCursor+strconv.Itoa(to), false
	}
	return r.commitNotionDiscoveryWithPage(job, payload, sources, advance)
}

// notionImportStagedIDs are those of the IDs the job has staged, as blocks,
// pages or databases or as what it reports of them.
func notionImportStagedIDs(app core.App, jobID string, ids []string) (map[string]bool, error) {
	encoded, err := json.Marshal(ids)
	if err != nil {
		return nil, err
	}
	found := []string{}
	// "$" follows "#", which ends the ID of a reported one.
	if err := app.DB().NewQuery(`
		SELECT [[id]].[[value]] FROM json_each({:ids}) AS [[id]]
		WHERE EXISTS(SELECT 1 FROM {{leafen_notion_import_sources}} WHERE [[job_id]]={:jobId} AND [[source_id]]=[[id]].[[value]])
			OR EXISTS(SELECT 1 FROM {{leafen_notion_import_sources}} WHERE [[job_id]]={:jobId}
				AND [[source_id]]>=[[id]].[[value]] || '#' AND [[source_id]]<[[id]].[[value]] || '$')
	`).Bind(dbx.Params{"jobId": jobID, "ids": string(encoded)}).Column(&found); err != nil {
		return nil, err
	}
	staged := make(map[string]bool, len(found))
	for _, id := range found {
		staged[id] = true
	}
	return staged, nil
}

// notionImportMentioningLineRunes is how much of such a line is said.
const notionImportMentioningLineRunes = 80

// notionImportMentioningLine is the text the job staged that mentions a
// Notion page, the first of them, "…" where it does: what tells the person
// which page it is, as Notion names it to no connection. "" for none.
func notionImportMentioningLine(app core.App, jobID, notionID string) (string, error) {
	texts := []string{}
	if err := app.DB().NewQuery(`
		SELECT [[text]] FROM {{leafen_notion_import_sources}}
		WHERE [[job_id]]={:jobId} AND [[kind]] IN ('block', 'paragraph') AND instr([[text]], {:pending})>0
		ORDER BY [[sequence]] LIMIT 1
	`).Bind(dbx.Params{"jobId": jobID, "pending": notionImportPendingPagePrefix + notionID}).Column(&texts); err != nil || len(texts) == 0 {
		return "", err
	}
	plan, err := decodeNotionParagraphSourceText(texts[0])
	if err != nil {
		return "", nil
	}
	words := strings.Builder{}
	for _, span := range plan.Spans {
		// A mention of it, or the link to it in Notion one was kept as.
		if attributes, err := json.Marshal(span.Attributes); err == nil && (strings.Contains(string(attributes), notionID) ||
			strings.Contains(string(attributes), strings.ReplaceAll(notionID, "-", ""))) {
			words.WriteString("…")
			continue
		}
		words.WriteString(span.Text)
	}
	said := []rune(strings.Join(strings.Fields(words.String()), " "))
	if strings.Trim(string(said), "… ") == "" {
		return "", nil
	}
	if len(said) > notionImportMentioningLineRunes {
		said = append(said[:notionImportMentioningLineRunes], '…')
	}
	return string(said), nil
}
