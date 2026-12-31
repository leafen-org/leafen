package app

import (
	"context"
	"slices"
	"strings"
	"sync"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/reearth/ygo/crdt"
)

// The report page is the run's, written again by a run again, a check
// again and a reading of the person's Notion after the run; what the person
// changed on it since the run last wrote it stays, as a run again keeps
// what a person changed in Leafen (2026-11-04, a run again's titles: a
// person's change stays). Line by line against the run's own report as it
// last wrote it (leafen_notion_migrations.report_markdown: its lines on the
// page and those the person took away, theirs left out), each line by what
// it says, as written or as the page reads it back
// (notion_migration_report_line_key.go), a toggle whole as one thing
// (notion_migration_report_units.go): a line the person added, changed
// or took away stays so, and the run's own lines become the new report's.
// A page the run never wrote this way, or that the person left as it was,
// is the new report whole. Lines are matched by the lines that differ
// (line_matches.go); where more differ than a match follows, the lines
// between those the reports begin and end with alike are merged as one
// stretch, so the person's lines stay there too, only placed less closely.

// notionMigrationReportLine is a line of the merged report: the run's, the
// person's, or the run's that the person took away, which the page leaves
// out and the run keeps as its own.
type notionMigrationReportLine struct {
	text string
	// own is the run's own of a toggle the page holds with a person's lines in
	// it (notion_migration_report_toggle_changes.go).
	own    string
	person bool
	away   bool
}

// notionMigrationReportPageWrite is a report to write on its page: by the run
// for the person whose move it is, or by Leafen itself as it is told again
// (Upkeep, notion_migration_report_told_again.go).
type notionMigrationReportPageWrite struct {
	JobID, MigrationID, PageID string
	// Writer is who writes it, and Reader who the page and the pages the report
	// names are read as.
	Writer, Reader string
	// Made is a page this write made.
	Made      bool
	Upkeep    bool
	Markdown  string
	Authorize func(core.App) (pageAuthorization, error)
}

// notionMigrationReportWrites keeps one report at a time being written: a
// report is written from what the one before it left.
var notionMigrationReportWrites sync.Mutex

// writeNotionMigrationReportPage writes the report's Markdown on its page,
// keeping what the person changed there. A report more than one change takes
// goes in steps (notion_migration_report_steps.go).
func (r *durableJobRunner) writeNotionMigrationReportPage(ctx context.Context, write notionMigrationReportPageWrite) error {
	written := ""
	if !write.Made {
		if err := r.app.DB().NewQuery(`SELECT [[report_markdown]] FROM {{leafen_notion_migrations}} WHERE [[id]]={:id}`).
			Bind(dbx.Params{"id": write.MigrationID}).Row(&written); err != nil {
			return err
		}
	}
	key := notionMigrationReportLineKeys(r.app)
	for _, step := range notionMigrationReportSteps(written, write.Markdown, key) {
		var err error
		if written, err = r.writeNotionMigrationReportStep(ctx, write, written, step, key); err != nil {
			return err
		}
	}
	return nil
}

// writeNotionMigrationReportStep writes a report on its page in one change,
// merged with what the person changed there since the run wrote written,
// and gives the run's report as it now stands. The run keeps it in the same
// change: kept after it, a server stopped between the two took the run's lines
// for the person's from then on.
func (r *durableJobRunner) writeNotionMigrationReportStep(
	ctx context.Context, write notionMigrationReportPageWrite, written, markdown string, key func(string) string,
) (string, error) {
	lines, kept := []notionMigrationReportLine{}, false
	keep := func(app core.App) error {
		_, err := app.DB().NewQuery(`UPDATE {{leafen_notion_migrations}} SET [[report_markdown]]={:markdown} WHERE [[id]]={:id}`).
			Bind(dbx.Params{"markdown": notionMigrationReportRuns(lines), "id": write.MigrationID}).Execute()
		kept = err == nil
		return err
	}
	_, err := r.ygo.replacePageMarkdown(ctx, r.app, pageMarkdownReplacement{
		PrincipalID: write.Writer, PublicPageID: write.PageID, MutationID: "notion-migration-report:" + write.JobID + ":" + newDiagnosticReference(),
		Reader: principalMarkdownReader(write.Reader), PrepareInput: notionMigrationReportInput(write.Reader),
		// The page isn't read back after each step: the run keeps its report
		// from the lines it merged.
		AfterUnread: true, SkipUnchanged: true, Upkeep: write.Upkeep, Authorize: write.Authorize, Within: keep,
		Next: func(current string) (string, bool, error) {
			lines, kept = mergeNotionMigrationReport(written, current, markdown, key), false
			page := []string{}
			for _, line := range lines {
				if !line.away {
					page = append(page, line.text)
				}
			}
			return strings.Join(page, "\n"), true, nil
		},
	})
	if err == nil && !kept {
		// The page says so already.
		err = keep(r.app)
	}
	if err != nil {
		return written, err
	}
	return notionMigrationReportRuns(lines), nil
}

// notionMigrationReportInput prepares the report's Markdown as any a person
// writes, but leaves its links to Notion as they are: each opens what Notion
// holds, for the person to share or look at there, where another writer's
// points at the page a move made of it (notion_address_links_here.go).
func notionMigrationReportInput(ownerID string) func(core.App, pageAuthorization, *crdt.Doc, graphMutationInput) (graphMutationInput, error) {
	prepare := principalMarkdownMentionInput(ownerID)
	return func(app core.App, current pageAuthorization, doc *crdt.Doc, input graphMutationInput) (graphMutationInput, error) {
		written := map[*graphTextSpan]string{}
		for _, update := range input.TextUpdates {
			for index := range update.Spans {
				if span := &update.Spans[index]; span.Mention == "" && notionMarkdownNotionWebAddress(span.Link) != "" {
					written[span] = span.Link
				}
			}
		}
		input, err := prepare(app, current, doc, input)
		for span, link := range written {
			span.Link = link
		}
		return input, err
	}
}

// notionMigrationReportRuns is the run's own report after a write: its
// lines on the page, as written or as the page holds them, and those the
// person took away. (Matching the page's lines as read back by place took
// a person's line for one of the run's once the page read back as many
// lines as were written, its blank lines after the headings among them.)
func notionMigrationReportRuns(lines []notionMigrationReportLine) string {
	runs := []string{}
	for _, line := range lines {
		if !line.person {
			runs = append(runs, cmpOr(line.own, line.text))
		}
	}
	return strings.Join(runs, "\n")
}

// notionMigrationReportSpan is lines of a report with what each says, a
// toggle whole as one (notion_migration_report_units.go).
type notionMigrationReportSpan struct {
	texts, keys []string
}

func newNotionMigrationReportSpan(markdown string, key func(string) string) notionMigrationReportSpan {
	span := notionMigrationReportSpan{}
	span.texts, span.keys = notionMigrationReportUnits(markdown, key)
	return span
}

func (span notionMigrationReportSpan) slice(from, to int) notionMigrationReportSpan {
	return notionMigrationReportSpan{texts: span.texts[from:to], keys: span.keys[from:to]}
}

// where is the span's lines whose key keep holds.
func (span notionMigrationReportSpan) where(keep func(string) bool) notionMigrationReportSpan {
	kept := notionMigrationReportSpan{}
	for index, key := range span.keys {
		if keep(key) {
			kept.texts, kept.keys = append(kept.texts, span.texts[index]), append(kept.keys, key)
		}
	}
	return kept
}

// mergeNotionMigrationReport is the next report on a page that holds
// current, where the run last wrote written: three ways, line by line, each
// line by what key says it says. A line the page holds that says what the
// new report's says stays as the page holds it (notionMigrationReportAsHeld).
func mergeNotionMigrationReport(written, current, next string, key func(string) string) []notionMigrationReportLine {
	after, now := newNotionMigrationReportSpan(next, key), newNotionMigrationReportSpan(current, key)
	whole := func() []notionMigrationReportLine {
		lines := []notionMigrationReportLine{}
		for _, text := range notionMigrationReportAsHeld(after, now).texts {
			lines = append(lines, notionMigrationReportLine{text: text})
		}
		return lines
	}
	if written == "" {
		return whole()
	}
	base := newNotionMigrationReportSpan(written, key)
	if slices.Equal(now.keys, base.keys) || slices.ContainsFunc(now.keys, notionMigrationReportTitleAsWords) {
		return whole()
	}
	own := notionMigrationReportToggleChanges(&base, now, after, key)
	toNow, _ := lineMatches(base.keys, now.keys)
	toAfter, _ := lineMatches(base.keys, after.keys)
	merged := []notionMigrationReportLine{}
	lastBase, lastNow, lastAfter := -1, -1, -1
	// The lines all three hold alike hold the rest in place, as the page
	// holds them.
	for index := 0; index <= len(base.keys); index++ {
		atNow, atAfter := len(now.keys), len(after.keys)
		if index < len(base.keys) {
			if atNow, atAfter = toNow[index], toAfter[index]; atNow < 0 || atAfter < 0 {
				continue
			}
		}
		merged = append(merged, notionMigrationReportBetween(
			base.slice(lastBase+1, index), now.slice(lastNow+1, atNow), after.slice(lastAfter+1, atAfter))...)
		if index < len(base.keys) {
			merged = append(merged, notionMigrationReportLine{text: now.texts[atNow]})
		}
		lastBase, lastNow, lastAfter = index, atNow, atAfter
	}
	for index := range merged {
		merged[index].own = own[merged[index].text]
	}
	return merged
}

// notionMigrationReportAsHeld is the new report's lines with each that the
// page holds alike as the page holds it. The run writes a mention as
// <mention-page url="ID"/> and a toggle as <details>, the page reads them
// back as <mention url="/p/ID">title</mention> and <toggle>: written in the
// run's form, every such line the report kept was a change of its block
// again, on each write, and on a large report those alone came past what
// one change takes. As the page holds them, they change nothing. A line that
// holds a link the page made of a name written bare, before the report wrote
// the source's words as words (notionMigrationReportLinkWords), is written
// again, its name words.
func notionMigrationReportAsHeld(next, current notionMigrationReportSpan) notionMigrationReportSpan {
	if len(current.keys) == 0 || len(next.keys) == 0 {
		return next
	}
	held := notionMigrationReportSpan{texts: slices.Clone(next.texts), keys: next.keys}
	toNext, _ := lineMatches(current.keys, next.keys)
	for index, at := range toNext {
		if text := current.texts[index]; at >= 0 && (!strings.Contains(text, "](") || notionMigrationReportLinkWords(text) == text) {
			held.texts[at] = text
		}
	}
	return held
}

// notionMigrationReportBetween is what goes between two lines all three
// hold: the new report's where the person left the run's lines, the
// person's where the report didn't change; where both did, the person's
// own lines stay in their places and the new report's take the place of
// the run's, but for those the person took away — all of them, when the
// person left none of the run's lines there.
func notionMigrationReportBetween(written, current, next notionMigrationReportSpan) []notionMigrationReportLine {
	runs, kept := map[string]bool{}, map[string]bool{}
	for _, key := range written.keys {
		runs[key] = true
	}
	for _, key := range current.keys {
		kept[key] = true
	}
	lines := func(span notionMigrationReportSpan, person, away func(string) bool) []notionMigrationReportLine {
		out := make([]notionMigrationReportLine, 0, len(span.texts))
		for index, text := range span.texts {
			out = append(out, notionMigrationReportLine{text: text, person: person(span.keys[index]), away: away(span.keys[index])})
		}
		return out
	}
	never := func(string) bool { return false }
	always := func(string) bool { return true }
	persons := func(key string) bool { return !runs[key] }
	takenAway := func(key string) bool { return runs[key] && !kept[key] }
	personsOnly := !slices.ContainsFunc(current.keys, func(key string) bool { return runs[key] })
	switch {
	case slices.Equal(current.keys, written.keys):
		return lines(notionMigrationReportAsHeld(next, current), never, never)
	case slices.Equal(current.keys, next.keys):
		return lines(current, never, never)
	case len(written.keys) == 0:
		return append(lines(current, always, never), lines(next, never, never)...)
	case slices.Equal(next.keys, written.keys):
		return append(lines(current, persons, never), lines(next.where(takenAway), never, always)...)
	case personsOnly:
		return append(lines(current, always, never), lines(next, never, always)...)
	}
	merged, placed := []notionMigrationReportLine{}, false
	for index, key := range current.keys {
		if !runs[key] {
			merged = append(merged, notionMigrationReportLine{text: current.texts[index], person: true})
		} else if !placed {
			merged, placed = append(merged, lines(notionMigrationReportAsHeld(next, current), never, takenAway)...), true
		}
	}
	return merged
}
