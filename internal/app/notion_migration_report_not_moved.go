package app

import (
	"sort"
)

// What didn't move is the report's first section, after a stop's callout
// and its lead, and its first lines are what didn't come at all (2026-11-20,
// the person: what matters — values that didn't move, failures — at the
// top): what Notion didn't give the connection, what the tool said it couldn't carry, the files not copied, the
// comments Notion didn't give, a people mapping that didn't finish, the people
// not invited, what changed meanwhile and the problems the scan found. Then what didn't come
// whole, each why with the pages it was on folded under it; who made what;
// what no move brings; what stays at Leafen's defaults; the forms; and how
// the comments and people went. The check against Notion follows it, then
// what moved.

// notionMigrationReportGeneralCodes are the agenda's words on what no move
// brings, the looks not read in the person's Notion and the people no member
// stands for, which the report says after what the scan found.
var notionMigrationReportGeneralCodes = map[string]bool{
	notionMigrationAgendaFormatsNotRead: true, notionMigrationAgendaPersonNotMember: true,
	notionMigrationAgendaSharingNotMoved: true, notionMigrationAgendaHistoryNotMoved: true,
	notionMigrationAgendaAutomationsNotMoved: true, notionMigrationAgendaTemplateComments: true,
}

// notionMigrationPeopleErrorWords says why matching people didn't finish.
func notionMigrationPeopleErrorWords(text map[string]string, code string) string {
	if code == errorCodePermissionDenied {
		return text["peopleDenied"]
	}
	return text["peopleFailed"]
}

// renderNotionMigrationReportNotMoved writes the section and counts the things
// of the source it says couldn't move as they were, as it writes each: what
// the run's end says is this count (import_ending.go). The people, what no
// move brings and what it says of the comments that came aren't things that
// were there to move. What a tool said it couldn't carry is its words, the
// files it names ("Projects/Later.md") names (notionMigrationReportWords).
// Its heading comes with the first thing it says: a Leafen file that came
// whole has none, and the heading stood over nothing.
func renderNotionMigrationReportNotMoved(
	line func(string, ...any), language string, text map[string]string, plan notionMigrationPlan,
	summary notionMigrationSummary, report notionMigrationRunReport, job notionImportJob, origin notionMigrationOrigin,
	importerAuthored int, details notionMigrationReportDetails,
) int {
	under, headed := line, false
	line = func(format string, args ...any) {
		if !headed {
			headed = true
			under("")
			under("## %s", text["notMoved"])
		}
		under(format, args...)
	}
	// What Notion didn't give the connection first, while Notion is still
	// there (notion_import_not_given_words.go).
	renderNotionImportNotGiven(line, language, text, job.Report, details.Issues)
	losses := notionMigrationToolLossGroups(text, origin.Losses)
	writeNotionMigrationReportGroups(line, language, 0, losses)
	files := notionMigrationReportFileGroupsWith(details, text, notionMigrationReportWords)
	writeNotionMigrationReportGroups(line, language, 0, files)
	left := job.Report.NotGivenIssues + notionMigrationReportGroupsCount(losses) + notionMigrationReportGroupsCount(files) + report.CommentsUnreadable
	missedComments, saidComments := notionMigrationReportCommentLines(language, text, report, origin.Tool, details.Resolved, details.PageThreads)
	for _, comment := range missedComments {
		line("- %s", comment)
	}
	if report.PeopleError != "" {
		line("- "+text["people"], notionMigrationPeopleErrorWords(text, report.PeopleError))
	}
	for _, people := range notionMigrationNotInvitedLines(language, origin.Tool, details.NotInvited) {
		line("- %s", people)
	}
	if report.ChangedMeanwhile > 0 {
		line("- "+text["changedMeanwhile"], report.ChangedMeanwhile)
	}
	if after := details.AfterScan; len(after) > 0 {
		line("- "+text["afterScan"], len(after), notionMigrationAfterScanNames(after, text))
		left += len(after)
	}
	// What the list by page names, or a property the plan kept as text, is
	// said there, once (2026-11-07); unreadable comments the run says itself.
	// The scan's problems lead; what no move brings, the looks not read and
	// the people no member stands for come with the looks and the people.
	codes, answered := map[string]int{}, notionMigrationPlanAnswered(plan)
	for _, issue := range summary.Issues {
		// A formula or rollup kept beside its target's moved: the structure's changes say it.
		// What Notion didn't give the run counted itself, first above.
		if origin.Tool == "" && notionMigrationNotGivenCodes[issue.Code] {
			continue
		}
		// How numbers show the looks left say, by property
		// (notion_migration_formats_left_numbers.go).
		if !details.Listed[issue.Code] && !answered(issue) && issue.Code != notionMigrationIssueCommentsUnreadable &&
			issue.Code != notionMigrationAgendaComputedBeside && issue.Code != notionMigrationAgendaNumberDisplay {
			codes[issue.Code]++
		}
	}
	keys := make([]string, 0, len(codes))
	for code := range codes {
		keys = append(keys, code)
	}
	sort.Strings(keys)
	agenda := func(general bool) {
		for _, code := range keys {
			if notionMigrationReportGeneralCodes[code] != general {
				continue
			}
			// The people no member stands for are said once, by the people
			// line that names each with what became of them (2026-11-20).
			if code == notionMigrationAgendaPersonNotMember && len(summary.People) > 0 {
				continue
			}
			if !general {
				left += codes[code]
			}
			if label, ok := text["issue:"+code]; ok {
				line("- %s", notionMigrationIssueLine(label, codes[code]))
			} else {
				line("- "+text["issue:other"], codes[code], notionMigrationReasonLabel(text, code))
			}
		}
	}
	agenda(false)
	renderNotionImportNotWhole(line, language, text, job.Report, details.Issues)
	left += job.Report.BlockIssues + job.Report.PropertyIssues + job.Report.ViewIssues
	notionMigrationPeopleReport(language, origin.Tool, text["importerAuthored"], importerAuthored, plan, summary, details.NotInvited, line)
	for _, mail := range details.InviteMail.lines(language, details.Place) {
		line("- %s", mail)
	}
	agenda(true)
	// Notion's API has no page layouts (its help "Layouts"; read 2026-10-12),
	// page formats, or a
	// board's columns as set by hand; the run matches them from the person's
	// Notion and lists, kind by kind, what it couldn't
	// (notion_migration_formats_report.go). A database view's column widths,
	// set on Notion's screen too, its views API gives (seen 2026-11-12), and
	// they come with the view (viewProperties). Nor a form's questions
	// (notion_migration_report_forms.go).
	if origin.Tool == "" {
		left += renderNotionMigrationFormatsLeft(line, language, details)
		left += renderNotionMigrationReportForms(line, language, details.Forms)
	}
	if origin.Tool == "" && origin.RunAgain {
		line("- %s", text["viewsStay"])
	}
	for _, comment := range saidComments {
		line("- %s", comment)
	}
	if report.PeopleError == "" && report.PeopleMapped > 0 {
		line("- "+text["peopleDone"], report.PeopleMapped)
	}
	if report.PeopleSkippedPages > 0 {
		line("- "+text["peopleSkipped"], report.PeopleSkippedPages)
	}
	return left
}
