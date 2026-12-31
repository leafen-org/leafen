package app

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"leafen.org/leafen/internal/countwords"
)

// How the report, the check, the agent's status and the notice say what
// Notion didn't give the connection (notion_import_not_given.go): a tally of
// its own beside the blocks, properties and views that didn't come whole
// (notion_import_not_whole.go), first of them all, as it is what the person
// looks at before closing Notion. Each says the page it was in, its name —
// Leafen makes none up: one Notion never named is a page or database, with
// the text that mentions it when the move has one — and its address in
// Notion.

// notionImportNotWholeNotGiven is the tally's kind for it.
const notionImportNotWholeNotGiven = "not_given"

// notionImportNotWholeKindSQL is what an issue counts among, by where it
// stands ([[issue_kind]]) and its why ([[reason]]), with :propertyParent and
// :viewParent bound. A move from another tool has no connection to give it
// more: what its bundle lacks counts among the blocks.
func notionImportNotWholeKindSQL(app core.App, migrationID string) string {
	template, notGiven := "", ""
	if moveSourceTool(app, migrationID) == "" {
		then := ` THEN '` + notionImportNotWholeNotGiven + `' `
		// A template and a row stand under their data source, as a property does.
		template = `WHEN [[reason]] IN ('` + notionImportIssueTemplateNotGiven + `', '` + notionImportIssueRowNotGiven + `', '` + notionImportIssueMovedNotGiven + `')` + then
		notGiven = `WHEN [[reason]] IN (` + notionImportNotGivenReasonsSQL() + `)` + then
	}
	return `CASE ` + template + `WHEN [[issue_kind]] = {:propertyParent} THEN 'property' WHEN [[issue_kind]] = {:viewParent} THEN 'view' ` + notGiven + ` ELSE 'block' END`
}

func notionImportNotGivenReasonsSQL() string {
	reasons := []string{}
	for _, reason := range slices.Sorted(maps.Keys(notionImportNotGivenReasons)) {
		reasons = append(reasons, "'"+reason+"'")
	}
	return strings.Join(reasons, ", ")
}

// notionImportNotGivenUnitOf is what an item of a reason counts, "" for a
// reason of another kind.
func notionImportNotGivenUnitOf(item notionImportNotWhole) string {
	if item.Kind != notionImportNotWholeNotGiven {
		return ""
	}
	switch item.Reason {
	case notionImportIssueContentNotGiven:
		return "page"
	case notionImportIssueDatabaseUnavailable:
		return "database"
	case notionImportIssueLinkedSourceUnavailable:
		return "linked_database"
	case notionImportIssueSyncedNotGiven:
		return "synced_block"
	case notionImportIssueLinkNotGiven:
		return "page_link"
	case notionImportIssueTemplateNotGiven:
		return "template"
	case notionImportIssueRowNotGiven:
		return "row"
	case notionImportIssueMovedNotGiven:
		return "moved"
	}
	return "page_or_database"
}

// notionImportNotGivenAsked is what the import asked Notion for that it
// didn't give, by the reason the problem was staged under: one an earlier run
// moved is told by it still (notionImportIssueMovedNotGiven).
func (issue storedNotionImportBlockIssue) notionImportNotGivenAsked() string {
	_, asked, _ := strings.Cut(issue.Object, "#")
	return cmpOr(asked, issue.Reason)
}

// notionImportNotGivenAddress is where in Notion a place's problem is, "" for
// one of another kind.
func (issue storedNotionImportBlockIssue) notionImportNotGivenAddress() string {
	if issue.Kind != notionImportNotWholeNotGiven || issue.Object == "" {
		return ""
	}
	page := ""
	if notionImportNotGivenBlocks[issue.notionImportNotGivenAsked()] {
		page = issue.PageSourceID
	}
	return notionImportNotionAddress(notionImportIssueNotionID(issue.Object), page)
}

// notionImportNotGivenNamed is it by the page it was in and its name.
func notionImportNotGivenNamed(
	language string, text map[string]string, item notionImportNotWhole, where string, place storedNotionImportBlockIssue,
) string {
	if place.Shut || place.OnItself || place.BlockType == "" && place.notionImportNotGivenAsked() == notionImportIssueContentNotGiven {
		return where
	}
	return where + " › " + notionMigrationReportWords(notionImportIssueWhat(language, text, item, place.BlockType))
}

// notionImportNotGivenPlaceSaid is a place of such an item in the report:
// the page, what was there and its address.
func notionImportNotGivenPlaceSaid(
	language string, text map[string]string, item notionImportNotWhole, where string, place storedNotionImportBlockIssue,
) string {
	said := notionImportNotGivenNamed(language, text, item, where, place)
	if address := place.notionImportNotGivenAddress(); address != "" {
		said += " — [" + text["openInNotion"] + "](" + address + ")"
	}
	return said
}

// splitNotionImportNotGiven are a tally's items of what Notion didn't give,
// how many things they are, and the rest.
func splitNotionImportNotGiven(tally []notionImportNotWhole) (notGiven, rest []notionImportNotWhole, count int) {
	for _, item := range tally {
		if item.Kind == notionImportNotWholeNotGiven {
			notGiven, count = append(notGiven, item), count+item.Count
			continue
		}
		rest = append(rest, item)
	}
	return notGiven, rest, count
}

// splitNotionImportNotGivenPlaces are the places of what Notion didn't give,
// and the rest.
func splitNotionImportNotGivenPlaces(issues []storedNotionImportBlockIssue) (notGiven, rest []storedNotionImportBlockIssue) {
	for _, issue := range issues {
		if issue.Kind == notionImportNotWholeNotGiven {
			notGiven = append(notGiven, issue)
			continue
		}
		rest = append(rest, issue)
	}
	return notGiven, rest
}

// renderNotionImportNotGiven writes the report's first line of what didn't
// move: how much Notion didn't give the connection, to look at before Notion
// is closed, and each why with its places under it.
func renderNotionImportNotGiven(
	line func(string, ...any), language string, text map[string]string, report notionImportReport,
	issues []storedNotionImportBlockIssue,
) {
	tally, _, count := splitNotionImportNotGiven(report.NotWhole)
	if count == 0 {
		return
	}
	places, _ := splitNotionImportNotGivenPlaces(issues)
	line("- %s", countwords.Sprintf(text["notGivenFirst"], count))
	writeNotionMigrationReportGroups(line, language, 1, notionImportNotWholeGroups(language, text, tally, places))
}

// The report's words for it, beside its words for what the import met.
func init() {
	maps.Copy(notionMigrationReportText[accountLanguageKo], map[string]string{
		"notGivenFirst": "Notion이 이 연결에 주지 않은 것 %d개 — Notion을 닫기 전에 이것부터 확인하세요. " +
			"Notion에서 그 페이지(동기화 블록은 원본이 있는 페이지)의 “연결”에 이 연결을 추가하고 다시 가져오면 원래 자리에 들어옵니다.",
		"openInNotion": "Notion에서 열기",
		"mentionedIn":  "“%s”에서 멘션한 것",
		"reason:" + notionImportIssuePageNotGiven:     "Notion이 이 연결에 주지 않아 빠졌습니다",
		"reason:" + notionImportIssueContentNotGiven:  "Notion이 이 연결에 내용을 주지 않아 빈 페이지로 두었습니다",
		"reason:" + notionImportIssueMovedNotGiven:    "이번에는 Notion이 이 연결에 주지 않아, 전에 옮긴 그대로 두었습니다",
		"reason:" + notionImportIssueSyncedNotGiven:   "Notion이 이 연결에 원본을 주지 않아 빠졌습니다",
		"reason:" + notionImportIssueLinkNotGiven:     "Notion이 이 연결에 가리키는 페이지를 주지 않아 빠졌습니다",
		"reason:" + notionImportIssueTemplateNotGiven: "Notion이 이 연결에 주지 않아 빠졌습니다",
		"reason:" + notionImportIssueRowNotGiven:      "다른 행이 관계로 가리키는데 Notion이 이 연결에 주지 않아 빠졌습니다",
	})
	maps.Copy(notionMigrationReportText[accountLanguageEn], map[string]string{
		"notGivenFirst": "Not given to this connection by Notion: %d — look at these before you close Notion. " +
			"Add this connection under Connections on that page in Notion (a synced block’s original page) and import again, and they come where they stood.",
		"openInNotion": "Open in Notion",
		"mentionedIn":  "mentioned in “%s”",
		"reason:" + notionImportIssuePageNotGiven:     "left out, as Notion didn’t give them to this connection",
		"reason:" + notionImportIssueContentNotGiven:  "left empty, as Notion didn’t give this connection what they hold",
		"reason:" + notionImportIssueMovedNotGiven:    "not given to this connection by Notion this time; left as they were moved",
		"reason:" + notionImportIssueSyncedNotGiven:   "left out, as Notion didn’t give this connection their original",
		"reason:" + notionImportIssueLinkNotGiven:     "left out, as Notion didn’t give this connection the page they point to",
		"reason:" + notionImportIssueTemplateNotGiven: "left out, as Notion didn’t give them to this connection",
		"reason:" + notionImportIssueRowNotGiven:      "other rows relate to them, but they were left out, as Notion didn’t give them to this connection",
	})
	ko := map[string][2]string{
		"page": {"페이지 %d개", "페이지 %d개"}, "page_or_database": {"페이지나 데이터베이스 %d개", "페이지나 데이터베이스 %d개"},
		"moved":        {"전에 옮긴 것 %d개", "전에 옮긴 것 %d개"},
		"synced_block": {"동기화 블록 %d개", "동기화 블록 %d개"}, "page_link": {"페이지 링크 %d개", "페이지 링크 %d개"},
		"template": {"데이터베이스 템플릿 %d개", "데이터베이스 템플릿 %d개"}, "row": {"행 %d개", "행 %d개"},
	}
	en := map[string][2]string{
		"page": {"%d page", "%d pages"}, "page_or_database": {"%d page or database", "%d pages or databases"},
		"moved":        {"%d moved before", "%d moved before"},
		"synced_block": {"%d synced block", "%d synced blocks"}, "page_link": {"%d page link", "%d page links"},
		"template": {"%d database template", "%d database templates"}, "row": {"%d row", "%d rows"},
	}
	maps.Copy(notionImportNotWholeUnits[accountLanguageKo], ko)
	maps.Copy(notionImportNotWholeUnits[accountLanguageEn], en)
	maps.Copy(notionImportIssueWhatWords[accountLanguageKo], map[string]string{
		"page": "페이지", "page_or_database": "페이지나 데이터베이스", "moved": "페이지나 데이터베이스", "synced_block": "동기화 블록", "page_link": "페이지 링크",
		"template": "데이터베이스 템플릿", "row": "행",
	})
	maps.Copy(notionImportIssueWhatWords[accountLanguageEn], map[string]string{
		"page": "Page", "page_or_database": "Page or database", "moved": "Page or database", "synced_block": "Synced block", "page_link": "Page link",
		"template": "Database template", "row": "Row",
	})
}

// notionMigrationVerifyNotGivenNamed is how many the check names of what it
// couldn't check; the report's first line has them all.
const notionMigrationVerifyNotGivenNamed = 5

// notionMigrationVerifyNotGivenNames names what the check had nothing of to
// compare, each with the page it was in.
func notionMigrationVerifyNotGivenNames(issues []storedNotionImportBlockIssue, language, tool string) string {
	text := notionImportNotWholeText(language, tool)
	places, _ := splitNotionImportNotGivenPlaces(issues)
	names := []string{}
	for _, place := range places[:min(len(places), notionMigrationVerifyNotGivenNamed)] {
		item := notionImportNotWhole{Kind: place.Kind, Reason: place.Reason}
		where := notionMigrationReportPlace(place.PageID, notionMigrationReportWords(place.PageTitle), text["untitledPage"])
		names = append(names, notionImportNotGivenNamed(language, text, item, where, place))
	}
	said := strings.Join(names, ", ")
	if more := len(places) - len(names); more > 0 {
		said += ", " + fmt.Sprintf(cmpOr(notionMigrationReportMore[language], notionMigrationReportMore[accountLanguageEn]), more)
	}
	return said
}

// notionImportNotGivenMentioned names something Notion gave no name by the
// text that mentions it.
func notionImportNotGivenMentioned(text map[string]string, line string) string {
	return fmt.Sprintf(text["mentionedIn"], line)
}
