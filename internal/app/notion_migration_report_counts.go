package app

import (
	"encoding/json"
	"strconv"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"leafen.org/leafen/internal/countwords"
)

// The report counts as the person knows their Notion (2026-11-16: a real
// report said 49 pages and 1,014 rows of 37 and 913 — it counted the page
// Leafen makes to hold each full-page database, and rows in Notion's trash —
// and "398 views with their filters and sorts" where the person knew 68:
// the rest were linked views in row pages made from templates, and some
// settings hadn't come). What the run read from Notion is counted as Notion
// has it, rows in Notion's trash apart; the views apart for row pages; and
// the views' line says where to see what differs.

// notionMigrationRunCounts is what a run read from Notion, as Notion counts
// it, and its views and linked databases in row pages.
type notionMigrationRunCounts struct {
	Pages       int `db:"pages"`
	Databases   int `db:"databases"`
	Rows        int `db:"rows"`
	TrashedRows int `db:"trashed_rows"`
	// The databases' templates, apart from their rows: those read, and those
	// an earlier run made that Notion still gives and left as they were, so a
	// run again didn't read them.
	Templates    int `db:"templates"`
	Blocks       int `db:"blocks"`
	ViewsInRows  int `db:"views_in_rows"`
	LinkedInRows int `db:"linked_in_rows"`
}

// loadNotionMigrationRunTally is what a migration's last run counted it made
// new, changed and left as it was, nil when it didn't count, and how many
// views and properties it corrected.
func loadNotionMigrationRunTally(app core.App, migrationID string) (*notionMigrationRunTally, int, error) {
	raw, corrected := "", 0
	if err := app.DB().NewQuery(`
		SELECT COALESCE(json_extract([[run_report_json]], '$.tally'), ''), COALESCE(json_extract([[run_report_json]], '$.corrected'), 0)
		FROM {{leafen_notion_migrations}} WHERE [[id]]={:id}
	`).Bind(dbx.Params{"id": migrationID}).Row(&raw, &corrected); err != nil || raw == "" {
		return nil, corrected, err
	}
	tally := notionMigrationRunTally{}
	if err := json.Unmarshal([]byte(raw), &tally); err != nil {
		return nil, corrected, err
	}
	return &tally, corrected, nil
}

// loadNotionMigrationRunCounts counts what a run read as its progress and a
// run again's tally do (notion_import_counted.go).
func loadNotionMigrationRunCounts(app core.App, jobID, migrationID string) (notionMigrationRunCounts, error) {
	counts := notionMigrationRunCounts{}
	err := app.DB().NewQuery(`
		SELECT
			COALESCE(SUM([[counted]] = 'page'), 0) + ` + notionImportKeptTemplateBodySQL("pages") + ` AS [[pages]],
			COALESCE(SUM([[counted]] = 'database'), 0) + ` + notionImportKeptTemplateBodySQL("databases") + ` AS [[databases]],
			COALESCE(SUM([[counted]] = 'row'), 0) + ` + notionImportKeptTemplateBodySQL("rows") + ` AS [[rows]],
			COALESCE(SUM([[counted]] = 'trashed_row'), 0) AS [[trashed_rows]],
			COALESCE(SUM([[counted]] = 'template'), 0) + ` + notionImportKeptTemplatesSQL + ` AS [[templates]],
			COALESCE(SUM([[counted]] = 'block'), 0) + ` + notionImportKeptTemplateBodySQL("blocks") + ` AS [[blocks]],
			(SELECT COUNT(*) FROM {{leafen_notion_import_mappings}} AS [[mapping]]
				JOIN {{leafen_database_views}} AS [[view]] ON [[view]].[[id]]=[[mapping]].[[native_id]]
				JOIN {{leafen_database_row_pages}} AS [[row]] ON [[row]].[[row_id]]=[[view]].[[page_id]]
				WHERE [[mapping]].[[job_id]]={:jobId} AND [[mapping]].[[kind]]='view') AS [[views_in_rows]],
			(SELECT COUNT(*) FROM {{leafen_notion_import_sources}} AS [[linked]]
				JOIN {{leafen_notion_import_mappings}} AS [[mapping]] ON [[mapping]].[[job_id]]=[[linked]].[[job_id]]
					AND [[mapping]].[[source_id]]=[[linked]].[[source_id]] AND [[mapping]].[[kind]]='block'
				JOIN {{leafen_blocks}} AS [[block]] ON [[block]].[[id]]=[[mapping]].[[native_id]]
				JOIN {{leafen_database_row_pages}} AS [[row]] ON [[row]].[[row_id]]=[[block]].[[page_id]]
				WHERE [[linked]].[[job_id]]={:jobId} AND [[linked]].[[kind]]='block'
					AND instr([[linked]].[[text]], '"linkedDatabase":true')>0) AS [[linked_in_rows]]
		FROM (SELECT ` + notionImportCountedKindSQL + ` AS [[counted]] FROM {{leafen_notion_import_sources}} WHERE [[job_id]]={:jobId})
	`).Bind(notionImportCountedParams(dbx.Params{"jobId": jobID, "migrationId": migrationID})).One(&counts)
	return counts, err
}

var notionMigrationReportCountText = map[string]map[string]string{
	accountLanguageKo: {
		"readLine":      "Notion에서 읽어 옮긴 것: 페이지 %d · 데이터베이스 %d · 행 %d · 블록 %d",
		"trashedLine":   "Notion 휴지통에 있던 행 %d개는 리펜에서도 휴지통에 있습니다.",
		"templatesLine": "데이터베이스 템플릿 %d개는 행으로 세지 않고 각 데이터베이스의 템플릿으로 옮겼습니다.",
		"madeLine":      "이번 실행에서 새로 만들거나 바꾼 것: 페이지 %d · 데이터베이스 %d · 행 %d · 블록 %d",
		"newLine":       "이번 실행에서 새로 만든 것: 페이지 %d · 데이터베이스 %d · 행 %d · 블록 %d",
		"changedLine":   "Notion에서 바뀌어 이번 실행이 바꾼 것: 페이지 %d · 데이터베이스 %d · 행 %d · 블록 %d",
		"keptLine":      "Notion에서 바뀌지 않아 그대로 둔 것(수정 시각과 편집한 사람도 그대로): 페이지 %d · 데이터베이스 %d · 행 %d · 블록 %d",
		"mendedLine":    "이전 버전의 리펜이 덜 옮긴 설정을 이번에 채운 보기와 속성: %d개. 그 뒤 리펜에서 편집하신 설정은 그대로 두었습니다.",
		"planLine":      "그중 이 계획이 옮기는 것: 페이지 %d · 데이터베이스 %d · 행 %d",
		"fewerNote":     "계획보다 적은 것은 실행 때 Notion이 주지 않은 것입니다 — 스캔 뒤 Notion에서 지우거나 옮겼거나, 이 연결에 공유되지 않은 원본입니다.",
		"moreNote":      "계획보다 많은 것은 실행이 행 본문 안의 페이지·데이터베이스까지 읽어 스캔이 찾지 못한 것을 더 찾았거나, 스캔 뒤 Notion에 생겼거나 이 연결에 추가된 것입니다.",
		"viewsLine":     "Notion 보기 %d개를 옮겼습니다: 데이터베이스와 페이지의 보기 %d개, 행 페이지 안의 보기 %d개. Notion과 다르게 온 설정은 위 대조 결과에 까닭과 함께 있습니다.",
		"linkedLine":    "연결된 데이터베이스 %d개를 원본에 이어 옮겼습니다(행 페이지 안의 %d개 포함).",
	},
	accountLanguageEn: {
		"readLine":            "Read from Notion and moved: pages %d · databases %d · rows %d · blocks %d",
		"trashedLine":         "%d rows in Notion’s trash are in Leafen’s trash too.",
		"templatesLine_one":   "1 database template came as its database’s template, not counted among the rows.",
		"templatesLine_other": "%d database templates came as their databases’ templates, not counted among the rows.",
		"madeLine":            "Made or changed by this run: pages %d · databases %d · rows %d · blocks %d",
		"newLine":             "Made new by this run: pages %d · databases %d · rows %d · blocks %d",
		"changedLine":         "Changed by this run, as Notion changed them: pages %d · databases %d · rows %d · blocks %d",
		"keptLine":            "Left as they were, unchanged in Notion (their times and editors too): pages %d · databases %d · rows %d · blocks %d",
		"mendedLine":          "Views and properties an earlier version of Leafen had moved without some of their settings, filled in by this run: %d. Settings changed in Leafen since were left alone.",
		"planLine":            "Of them, this plan brings: pages %d · databases %d · rows %d",
		"fewerNote":           "What is fewer than the plan Notion didn’t give the run: deleted or moved in Notion since the scan, or a source not shared with this connection.",
		"moreNote":            "What is more than the plan the run found beyond the scan: it reads into rows’ bodies, where it found pages and databases the scan didn’t, or they were made in Notion or added to this connection since the scan.",
		"viewsLine":           "%d Notion views came over: %d of databases and pages, %d inside row pages. Settings that came otherwise than in Notion are above with the check, each with why.",
		"linkedLine":          "%d linked databases came over, linked to their sources (%d of them inside row pages).",
	},
}

// notionMigrationReportCountLines are the report's lines of what moved: what
// it read from Notion as Notion counts it, what a run again made, the scan's
// count and why the two differ, the files, the views and linked databases.
// A line whose counts are all zero says nothing and is left out (2026-12-01:
// a vault of pages alone was told "Files: copied 0"), as the report leaves
// out such lines everywhere: the trashed rows, templates, files, views and
// linked databases here, the check's count (renderNotionMigrationVerify)
// and what didn't come whole (renderNotionImportNotWhole). Kept whatever
// they count are what the run read and moved and the scan's count, which the
// rest is held against, and a run again's three lines, which together say
// what it made new, changed and left.
func notionMigrationReportCountLines(
	language string, text map[string]string, summary notionMigrationSummary, job notionImportJob,
	details notionMigrationReportDetails, origin notionMigrationOrigin,
) []string {
	counted := notionMigrationReportCountText[language]
	if counted == nil {
		counted = notionMigrationReportCountText[accountLanguageEn]
	}
	if origin.Tool != "" {
		counted = notionMigrationReportForTool(counted, origin.Tool)
	}
	real := details.Counts
	lines := []string{countwords.Sprintf(counted["readLine"], real.Pages, real.Databases, real.Rows, real.Blocks)}
	if real.TrashedRows > 0 {
		lines = append(lines, countwords.Sprintf(counted["trashedLine"], real.TrashedRows))
	}
	if real.Templates > 0 {
		words, plain := counted["templatesLine"]
		if !plain {
			words = counted["templatesLine"+map[bool]string{true: "_one", false: "_other"}[real.Templates == 1]]
		}
		lines = append(lines, strings.Replace(words, "%d", strconv.Itoa(real.Templates), 1))
	}
	// A run again says what it made new, changed and left as it was
	// (notion_migration_run_again.go); one that ran before it counted so,
	// what it made.
	switch tally := details.Tally; {
	case origin.RunAgain && tally != nil:
		lines = append(lines,
			countwords.Sprintf(counted["newLine"], tally.Made.Pages, tally.Made.Databases, tally.Made.Rows, tally.Made.Blocks),
			countwords.Sprintf(counted["changedLine"], tally.Changed.Pages, tally.Changed.Databases, tally.Changed.Rows, tally.Changed.Blocks),
			countwords.Sprintf(counted["keptLine"], tally.Kept.Pages, tally.Kept.Databases, tally.Kept.Rows, tally.Kept.Blocks))
	case origin.RunAgain:
		lines = append(lines, countwords.Sprintf(counted["madeLine"], job.Report.Pages, job.Report.Databases, job.Report.Rows, job.Report.Blocks))
	}
	if origin.RunAgain && details.Corrected > 0 { // notion_import_corrections.go
		lines = append(lines, countwords.Sprintf(counted["mendedLine"], details.Corrected))
	}
	if !details.BeyondScan {
		lines = append(lines, notionMigrationReportPlannedLines(text, counted, summary, details)...)
	}
	switch left := job.Report.FilesOmitted; {
	case origin.Tool != "":
		if job.Report.FilesCopied > 0 {
			lines = append(lines, countwords.Sprintf(text["filesLineTool"], job.Report.FilesCopied))
		}
	default:
		// What stays in Notion is the files the list under what didn't move
		// counts (notion_migration_report_files.go).
		if details.FileCounts != nil {
			left = notionMigrationReportFilesLeft(details)
		}
		if job.Report.FilesCopied > 0 || left > 0 {
			lines = append(lines, countwords.Sprintf(text["filesLine"], job.Report.FilesCopied, left))
		}
	}
	if details.Views > 0 {
		inRows := min(real.ViewsInRows, details.Views)
		lines = append(lines, countwords.Sprintf(counted["viewsLine"], details.Views, details.Views-inRows, inRows))
	}
	if details.LinkedViews > 0 {
		lines = append(lines, countwords.Sprintf(counted["linkedLine"], details.LinkedViews, min(real.LinkedInRows, details.LinkedViews)))
	}
	return lines
}

// notionMigrationReportPlannedLines are the scan's count, what the plan brings
// of it, and why what moved differs from that, as Leafen's import window says
// it beside the same counts (runReport.moved).
func notionMigrationReportPlannedLines(
	text, counted map[string]string, summary notionMigrationSummary, details notionMigrationReportDetails,
) []string {
	scanned, expected := notionMigrationPlannedCounts(summary, details.Expected)
	lines := []string{countwords.Sprintf(text["scanLine"], scanned.Pages, scanned.Databases, scanned.Rows)}
	if expected != scanned {
		lines = append(lines, countwords.Sprintf(counted["planLine"], expected.Pages, expected.Databases, expected.Rows))
	}
	fewer, more := notionMigrationMovedDiffers(details.Counts, expected)
	if fewer {
		lines = append(lines, counted["fewerNote"])
	}
	if more {
		lines = append(lines, counted["moreNote"])
	}
	return lines
}

// notionMigrationPlannedCounts are what the scan counted and what the plan
// brings of it, which what the run read is held against: a plan that leaves
// things out says so, and only a difference beyond it has a note's reason
// (2026-12-01: a plan of 10 pages read out of 449 was said to differ because
// the run reads into rows' bodies).
func notionMigrationPlannedCounts(summary notionMigrationSummary, planned *notionMigrationPlanCounts) (notionMigrationPlanCounts, notionMigrationPlanCounts) {
	scanRows := 0
	for _, database := range summary.Databases {
		scanRows += database.Rows
	}
	scanned := notionMigrationPlanCounts{Pages: summary.Counts.Pages, Databases: len(summary.Databases), Rows: scanRows}
	if planned != nil {
		return scanned, *planned
	}
	return scanned, scanned
}

// notionMigrationMovedOf is what a run moved, as its report's line of what
// moved counts it (as Notion counts it, notion_import_counted.go): the counts
// Leafen's import window says at the end and an agent's status carries
// (runReport.moved), with what the plan brings when they differ from it
// (2026-12-09: the window said the plan's 75 pages and 35 databases as moved
// where the run made 69 and 32, and the agent's status said 69 and 81).
func notionMigrationMovedOf(real notionMigrationRunCounts, planned *notionMigrationPlanCounts, beyondScan bool) notionMigrationMovedCounts {
	moved := notionMigrationMovedCounts{Pages: real.Pages, Databases: real.Databases, Rows: real.Rows, Blocks: real.Blocks}
	if planned != nil && !beyondScan {
		if fewer, more := notionMigrationMovedDiffers(real, *planned); fewer || more {
			kept := *planned
			moved.Planned = &kept
		}
	}
	return moved
}

// notionMigrationMovedDiffers says whether a run moved fewer of any kind than
// its plan brings, and whether more.
func notionMigrationMovedDiffers(real notionMigrationRunCounts, planned notionMigrationPlanCounts) (fewer, more bool) {
	for _, pair := range [][2]int{{real.Pages, planned.Pages}, {real.Databases, planned.Databases}, {real.Rows, planned.Rows}} {
		fewer = fewer || pair[0] < pair[1]
		more = more || pair[0] > pair[1]
	}
	return fewer, more
}
