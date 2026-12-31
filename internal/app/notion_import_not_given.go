package app

import (
	"database/sql"
	"errors"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// What Notion doesn't give the connection, said where it stood. A page or
// database the connection isn't on is left out of its page's list of blocks
// with no word of it, and asking for it, for what it holds or for its rows
// answers that there is none (seen 2026-12-27). A move took what it was
// given for all there is: a page of eleven parts moved as seven, and its
// report said nothing differed. So the move looks for what is missing
// (notion_import_not_given_search.go), and each it finds:
//
//	what Notion doesn't give            where it stood       reason
//	a page or database of a page's      a line in its place  page_not_given
//	what a page or row it lists holds   a line inside it     content_not_given
//	a database it lists                 a line in its place  database_unavailable
//	the source of a linked database     a line in its place  linked_source_unavailable
//	the original of a synced block      a line in its place  synced_block_not_given
//	the target of a link to a page      a line in its place  link_target_not_given
//	a template its database lists       nothing              template_not_given
//	a row a relation names              nothing              row_not_given
//	any of them an earlier run moved    nothing new          moved_not_given
//
// is in the report by the page it was in, its address in Notion and its name
// where Notion gives one, and never counts as moved. The line says why it
// stands there and links to what it stands for. It is a block of its own,
// named after that with notionImportNotGivenSuffix: a run again leaves the
// line a person changed or deleted as they left it, and once Notion gives
// what it stood for, that comes in its place and the line goes
// (notion_migration_removed.go).

// notionImportNotGivenSuffix ends the source ID of such a line.
const notionImportNotGivenSuffix = "#not-given"

// notionImportNotGivenLine reports whether a staged source is one.
func notionImportNotGivenLine(sourceID string) bool {
	return strings.HasSuffix(sourceID, notionImportNotGivenSuffix)
}

// notionImportNotGivenReasons are the reasons the report gives for what
// Notion didn't give the connection, by the address each is found at.
var notionImportNotGivenReasons = map[string]bool{
	notionImportIssuePageNotGiven: true, notionImportIssueContentNotGiven: true, notionImportIssueMovedNotGiven: true,
	notionImportIssueDatabaseUnavailable: true, notionImportIssueLinkedSourceUnavailable: true,
	notionImportIssueSyncedNotGiven: true, notionImportIssueLinkNotGiven: true, notionImportIssueTemplateNotGiven: true,
	notionImportIssueRowNotGiven: true,
}

// notionImportNotGivenBlocks are those whose address is the block's on its
// page rather than a page's own.
var notionImportNotGivenBlocks = map[string]bool{
	notionImportIssueSyncedNotGiven: true, notionImportIssueSyncedUnresolved: true, notionImportIssueLinkNotGiven: true,
}

// notionImportNotGivenText is what the line in the place of each says, and
// the words of its link to Notion.
var notionImportNotGivenText = map[string]map[string]string{
	accountLanguageKo: {
		notionImportIssuePageNotGiven:            "Notion이 이 연결에 주지 않은 페이지나 데이터베이스가 있던 자리입니다.",
		notionImportIssueContentNotGiven:         "Notion이 이 연결에 내용을 주지 않아 비어 있습니다.",
		notionImportIssueDatabaseUnavailable:     "Notion이 이 연결에 주지 않은 데이터베이스가 있던 자리입니다.",
		notionImportIssueLinkedSourceUnavailable: "Notion이 이 연결에 원본을 주지 않은 링크된 데이터베이스가 있던 자리입니다.",
		notionImportIssueSyncedNotGiven:          "Notion이 이 연결에 원본을 주지 않은 동기화 블록이 있던 자리입니다.",
		notionImportIssueSyncedUnresolved:        "원본이 이번에 오지 않은 동기화 블록이 있던 자리입니다.",
		notionImportIssueLinkNotGiven:            "Notion이 이 연결에 주지 않은 페이지로 가는 링크가 있던 자리입니다.",
		"open":                                   "Notion에서 열기",
	},
	accountLanguageEn: {
		notionImportIssuePageNotGiven:            "A page or database Notion didn’t give this connection was here.",
		notionImportIssueContentNotGiven:         "Empty, as Notion didn’t give this connection what it holds.",
		notionImportIssueDatabaseUnavailable:     "A database Notion didn’t give this connection was here.",
		notionImportIssueLinkedSourceUnavailable: "A linked database whose source Notion didn’t give this connection was here.",
		notionImportIssueSyncedNotGiven:          "A synced block whose original Notion didn’t give this connection was here.",
		notionImportIssueSyncedUnresolved:        "A synced block whose original didn’t come this time was here.",
		notionImportIssueLinkNotGiven:            "A link to a page Notion didn’t give this connection was here.",
		"open":                                   "Open in Notion",
	},
}

// notionImportNotGivenPlace is the line that stands for a Notion object, its
// words left for its staging to write (sayNotionImportNotGiven): the reason
// stands for them until then.
func notionImportNotGivenPlace(parentSourceID, parentKind string, position int, notionID, reason string) stagedNotionSource {
	return stagedNotionSource{
		SourceID: notionID + notionImportNotGivenSuffix, Kind: graphBlockTypeParagraph,
		ParentSourceID: parentSourceID, ParentKind: parentKind, Position: position, Text: reason,
		DiscoveryStatus: notionImportPageDiscoveryComplete,
	}
}

// sayNotionImportNotGiven writes the lines among the sources a turn stages,
// in the language of the person importing, each with its address in Notion.
func sayNotionImportNotGiven(app core.App, jobID string, sources []stagedNotionSource) error {
	text := map[string]string(nil)
	for index := range sources {
		source := &sources[index]
		if !notionImportNotGivenLine(source.SourceID) || strings.HasPrefix(source.Text, notionParagraphSourcePrefix) {
			continue
		}
		if text == nil {
			language, err := notionImportNotGivenLanguage(app, jobID)
			if err != nil {
				return err
			}
			text = notionImportNotGivenText[language]
		}
		notionID, page := strings.TrimSuffix(source.SourceID, notionImportNotGivenSuffix), ""
		if notionImportNotGivenBlocks[source.Text] {
			var err error
			if page, err = notionImportBlockPage(app, jobID, source.ParentSourceID, source.ParentKind); err != nil {
				return err
			}
		}
		words := text[source.Text] + " "
		encoded, err := encodeNotionParagraphSourcePlan(notionParagraphSourcePlan{
			Text: words + text["open"],
			Spans: []notionParagraphSpan{{Text: words}, {
				Text: text["open"], Attributes: map[string]any{"link": notionImportNotionAddress(notionID, page)},
			}},
		})
		if err != nil {
			return err
		}
		source.Text = encoded
	}
	return nil
}

// notionImportNotGivenLanguage is the language such a line is in: the one of
// the person whose import it is, of those it has words in.
func notionImportNotGivenLanguage(app core.App, jobID string) (string, error) {
	owner := ""
	if err := app.DB().NewQuery(`SELECT [[owner]] FROM {{leafen_jobs}} WHERE [[id]]={:id}`).
		Bind(dbx.Params{"id": jobID}).Row(&owner); err != nil {
		return "", err
	}
	language, err := serverTextLanguage(app, owner, nil)
	if _, has := notionImportNotGivenText[language]; !has {
		language = accountLanguageEn
	}
	return language, err
}

// keepNotionImportMovedLinks gives a link to a page the connection lost since
// an earlier run moved it no line of its own: the link stands as it was moved
// and is reported so, unless a person took it out of Leafen.
func keepNotionImportMovedLinks(app core.App, jobID, migrationID string, sources []stagedNotionSource) ([]stagedNotionSource, error) {
	kept := sources[:0:0]
	moved := map[string]bool{}
	for _, source := range sources {
		if migrationID != "" && source.Kind == "issue" && source.Text == notionImportIssueLinkNotGiven {
			notionID := notionImportIssueNotionID(source.SourceID)
			held, err := loadNotionImportHeldBefore(app, migrationID, notionID)
			if err != nil {
				return nil, err
			}
			if !held.place() {
				moved[notionID+notionImportNotGivenSuffix] = true
				if !held.Standing {
					continue
				}
				language, err := notionImportNotGivenLanguage(app, jobID)
				if err != nil {
					return nil, err
				}
				source.Title, source.Text = notionImportIssueWhatWords[language]["page_link"], notionImportIssueMovedNotGiven
			}
		}
		if !moved[source.SourceID] {
			kept = append(kept, source)
		}
	}
	return kept, nil
}

// notionImportNotionAddress is a page's or database's address in Notion, or
// a block's on the page it is on.
func notionImportNotionAddress(notionID, page string) string {
	id := strings.ReplaceAll(notionID, "-", "")
	if home, wiki := notionImportWikiHome(page); wiki {
		page = home
	}
	if page == "" {
		return notionImportNotionPageAddress + id
	}
	return notionImportNotionPageAddress + strings.ReplaceAll(page, "-", "") + "#" + id
}

// notionImportNotGivenCame reports whether a job staged what such a line
// stands for, for a source that is one.
func notionImportNotGivenCame(app core.App, jobID, sourceID string) (bool, error) {
	if !notionImportNotGivenLine(sourceID) {
		return false, nil
	}
	source, found, err := notionImportStagedSource(app, jobID, strings.TrimSuffix(sourceID, notionImportNotGivenSuffix))
	return found && source.Kind != "issue", err
}

// notionImportHeldBefore is what a migration's earlier runs made of a Notion
// object: itself, moved, or the line in its place.
type notionImportHeldBefore struct {
	// Moved is whether a run moved it, and Name its name in Leafen, unless
	// it left there since (Standing): a page or database for the trash, a
	// block for good.
	Moved, Standing bool
	Name            string
	// Said is whether a run left a line in its place, there still or not.
	Said bool
}

// place reports whether a line is to stand in the object's place: not of one
// an earlier run moved, which stands there itself, unless the line does.
func (held notionImportHeldBefore) place() bool {
	return !held.Moved || held.Said
}

// loadNotionImportHeldBefore reads what a migration's ledger holds of a
// Notion page, database or block.
func loadNotionImportHeldBefore(app core.App, migrationID, notionID string) (notionImportHeldBefore, error) {
	held := notionImportHeldBefore{}
	if migrationID == "" {
		return held, nil
	}
	rows := []struct {
		SourceID string         `db:"source_id"`
		Kind     string         `db:"kind"`
		Page     sql.NullString `db:"page"`
		Database sql.NullString `db:"database"`
		Block    bool           `db:"block"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT [[ledger]].[[source_id]], [[ledger]].[[kind]], [[page]].[[title]] AS [[page]], [[source]].[[title]] AS [[database]],
			[[ledger]].[[kind]]='block' AND EXISTS(SELECT 1 FROM {{leafen_blocks}} WHERE [[id]]=[[ledger]].[[native_id]]) AS [[block]]
		FROM {{leafen_notion_migration_ledger}} AS [[ledger]]
		LEFT JOIN {{leafen_pages}} AS [[page]] ON [[page]].[[id]]=[[ledger]].[[native_id]] AND [[page]].[[in_trash]]=0
			AND [[ledger]].[[kind]] IN ('page','row')
		LEFT JOIN {{leafen_data_sources}} AS [[source]] ON [[source]].[[id]]=[[ledger]].[[native_id]] AND [[ledger]].[[kind]]='data_source'
			AND EXISTS(SELECT 1 FROM {{leafen_pages}} AS [[holder]] WHERE [[holder]].[[id]]=[[source]].[[page_id]] AND [[holder]].[[in_trash]]=0)
		WHERE [[ledger]].[[migration_id]]={:migrationId}
			AND ([[ledger]].[[source_id]]={:id} AND [[ledger]].[[kind]] IN ('page','row','data_source','block')
				OR [[ledger]].[[source_id]]={:line} AND [[ledger]].[[kind]]='block')
	`).Bind(dbx.Params{
		"migrationId": migrationID, "id": notionID, "line": notionID + notionImportNotGivenSuffix,
	}).All(&rows); err != nil {
		return held, err
	}
	for _, row := range rows {
		if notionImportNotGivenLine(row.SourceID) {
			held.Said = true
			continue
		}
		held.Moved = true
		if row.Page.Valid || row.Database.Valid || row.Block {
			held.Standing, held.Name = true, row.Page.String+row.Database.String
		}
	}
	return held, nil
}

// notionImportNotGivenSources are the line and the report of a page or
// database Notion didn't give, at its place: one an earlier run moved is
// reported as standing as it moved it, unless a person put it in the trash.
// None stands in a template, whose rows would each hold it.
func notionImportNotGivenSources(
	app core.App, migrationID string, blueprint bool,
	parentSourceID, parentKind string, position int, notionID, subject, reason string,
) ([]stagedNotionSource, error) {
	held, err := loadNotionImportHeldBefore(app, migrationID, notionID)
	if err != nil {
		return nil, err
	}
	sources := []stagedNotionSource{}
	// Another tool's bundle has no address to open.
	if held.place() && !blueprint && moveSourceTool(app, migrationID) == "" {
		sources = append(sources, notionImportNotGivenPlace(parentSourceID, parentKind, position, notionID, reason))
	}
	if held.Moved {
		if !held.Standing {
			return sources, nil
		}
		subject, reason = held.Name, notionImportIssueMovedNotGiven
	}
	return append(sources, stagedNotionSource{
		SourceID: notionID + "#" + reason, Kind: "issue", ParentSourceID: parentSourceID, ParentKind: parentKind,
		Position: position, Title: subject, Text: reason,
	}), nil
}

// notionImportContentNotGiven is what a page or row whose blocks Notion
// refused to list leaves: a line inside it saying so, unless an earlier run
// moved what it held, and its report — a page's where the page stands, by
// its name; a row's by its own.
func notionImportContentNotGiven(
	app core.App, jobID, migrationID, sourceID string, blueprint bool,
) ([]stagedNotionSource, error) {
	stored, found, err := notionImportStagedSource(app, jobID, sourceID)
	if err != nil || !found {
		return nil, err
	}
	held, err := loadNotionImportHeldBefore(app, migrationID, sourceID)
	if err != nil {
		return nil, err
	}
	issue := stagedNotionSource{
		SourceID: sourceID + "#" + notionImportIssueContentNotGiven, Kind: "issue", ParentSourceID: stored.ParentSourceID,
		ParentKind: stored.ParentKind, Position: stored.Position, Title: stored.Title, Text: notionImportIssueContentNotGiven,
	}
	if stored.Kind == "row" {
		issue.ParentSourceID, issue.ParentKind, issue.Position, issue.Title = sourceID, "row", 0, ""
	}
	if !held.place() {
		issue.Text = notionImportIssueMovedNotGiven
	}
	sources := []stagedNotionSource{issue}
	if held.place() && !blueprint {
		sources = append(sources, notionImportNotGivenPlace(sourceID, stored.Kind, 0, sourceID, notionImportIssueContentNotGiven))
	}
	return sources, nil
}

// notionImportNotGivenDatabase is what a listed database Notion refused
// leaves in its place.
func notionImportNotGivenDatabase(app core.App, jobID, migrationID, databaseID, reason string) ([]stagedNotionSource, error) {
	stored := struct {
		ParentSourceID string `db:"parent_source_id"`
		ParentKind     string `db:"parent_kind"`
		Position       int    `db:"position"`
		Blueprint      bool   `db:"blueprint"`
	}{}
	err := app.DB().NewQuery(`
		SELECT [[parent_source_id]], [[parent_kind]], [[position]], [[blueprint]] FROM {{leafen_notion_import_sources}}
		WHERE [[job_id]]={:jobId} AND [[source_id]]={:sourceId}
	`).Bind(dbx.Params{"jobId": jobID, "sourceId": databaseID}).One(&stored)
	if errors.Is(err, sql.ErrNoRows) || err == nil && stored.ParentSourceID == "" {
		return nil, nil
	}
	if err != nil || stored.Blueprint {
		return nil, err
	}
	held, err := loadNotionImportHeldBefore(app, migrationID, databaseID)
	if err != nil || !held.place() {
		return nil, err
	}
	return []stagedNotionSource{
		notionImportNotGivenPlace(stored.ParentSourceID, stored.ParentKind, stored.Position, databaseID, reason),
	}, nil
}

// notionImportNotGivenLinkTarget reports a block Notion gives as one it has
// no type for that is a link to a page the connection isn't on (its
// block_type alias, seen 2026-12-27).
func notionImportNotGivenLinkTarget(block notionProviderObject) bool {
	return block.Type == "unsupported" && notionImportIssueBlockType(block) == "alias"
}

// markNotionImportPageNotGiven is a page's staged text noting that Notion
// didn't give what it holds, so it doesn't count as moved
// (notionImportCountedKind).
func markNotionImportPageNotGiven(text string) string {
	stored := decodeNotionImportStoredPresentation(text)
	stored.NotGiven = true
	return encodeNotionImportPresentation(stored)
}

// noteNotionImportPageNotGiven marks a staged page so.
func noteNotionImportPageNotGiven(app core.App, jobID, pageID string) error {
	stored, found, err := notionImportStagedSource(app, jobID, pageID)
	if err != nil || !found {
		return err
	}
	_, err = app.DB().NewQuery(`
		UPDATE {{leafen_notion_import_sources}} SET [[text]]={:text}
		WHERE [[job_id]]={:jobId} AND [[source_id]]={:sourceId} AND [[kind]]='page'
	`).Bind(dbx.Params{"text": markNotionImportPageNotGiven(stored.Text), "jobId": jobID, "sourceId": pageID}).Execute()
	return err
}

// notionImportNotGivenPageMark begins the text of a page so marked.
const notionImportNotGivenPageMark = notionPresentationSourcePrefix + `{"notGiven":true`

// notionImportIssueNotionID is the Notion object a reported issue is about.
func notionImportIssueNotionID(issueID string) string {
	id, _, _ := strings.Cut(issueID, "#")
	return id
}
