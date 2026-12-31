package app

import (
	"fmt"
	"slices"
	"strings"

	"leafen.org/leafen/internal/countwords"
)

// What the report says of a computed property it reported: its values are
// computed, so none were kept to count.
var notionMigrationReportComputedText = map[string]map[string]string{
	accountLanguageKo: {
		"closed":       "일부 사람에게 닫힌 속성 %d개는 이름과 값을 적지 않았습니다. 그 데이터베이스에 그대로 있습니다.",
		"keptDeleted":  "계산 속성이라 값은 따로 남기지 않았습니다. 정의는 데이터베이스의 \"삭제된 속성\"에 남아 있어, 복원하면 다시 계산됩니다.",
		"keptProperty": "보기가 이 속성으로 묶거나 날짜를 정해 그대로 두었습니다(계산 속성이라 값은 계속 계산됩니다).",
	},
	accountLanguageEn: {
		"closed":       "Closed to some people, so without their names and values here: %d. They stay in their databases.",
		"keptDeleted":  "A computed property: its values aren’t kept. Its definition stays in the database’s Deleted properties and computes again on restore.",
		"keptProperty": "A view groups or dates by it, so it stays where it was (a computed property, its values go on being computed).",
	},
}

// renderNotionMigrationReportReported writes the report's properties the
// plan reported: for each, how many values there are and where they all
// stay, and the first of them, as many as the report's lists take
// (notion_migration_report_budget.go). Names, titles and values are the
// source's words (notionMigrationReportWords); name gives a database's.
func renderNotionMigrationReportReported(
	line func(string, ...any), language string, text map[string]string, report notionMigrationRunReport,
	databases map[string]notionMigrationDatabase, name func(string) string,
) {
	computedText := notionMigrationReportComputedText[language]
	if computedText == nil {
		computedText = notionMigrationReportComputedText[accountLanguageEn]
	}
	// Those closed to some who read the report are counted alone.
	open := slices.DeleteFunc(slices.Clone(report.Reported), func(reported notionMigrationReportedProperty) bool { return reported.Closed })
	if len(report.Reported) == 0 {
		return
	}
	properties := open[:min(len(open), notionMigrationReportListShown)]
	lines := make([][]string, len(properties))
	for index, reported := range properties {
		for _, value := range reported.Values[:min(len(reported.Values), notionMigrationReportValues)] {
			if value.RowID == "" && strings.Trim(strings.TrimSpace(value.Value), `"`) == "" {
				lines[index] = append(lines[index], "- "+text["computedEmpty"])
			} else if value.RowID == "" {
				lines[index] = append(lines[index], "- "+countwords.Sprintf(text["computed"], notionMigrationReportWords(value.Value)))
			} else {
				row := text["untitledPage"]
				if title := strings.TrimSpace(value.RowTitle); title != "" {
					row = notionMigrationReportWords(title)
				}
				lines[index] = append(lines[index], fmt.Sprintf("- %s: %s", row, notionMigrationReportWords(value.Value)))
			}
		}
	}
	shown := notionMigrationReportValuesFor(lines)
	line("")
	line("## %s", text["reported"])
	for index, reported := range properties {
		line("")
		line("### %s · %s", name(databases[notionMigrationSourceKey(reported.DatabaseID)].Title), notionMigrationReportWords(reported.Name))
		// How many values there are and where they all stay; the first
		// of them follow.
		total := max(reported.Total, len(reported.Values))
		// A rollup's values, as a formula's, are computed: none are
		// kept to count (2026-11-16: a reported rollup read "All 0
		// values stay in Deleted properties").
		computed := reported.Type == graphValueTypeRollup || reported.Type == graphValueTypeFormula
		switch {
		case reported.Kept == "property" && computed:
			line("%s", computedText["keptProperty"])
		case reported.Kept == "property":
			line("%s", countwords.Sprintf(text["keptProperty"], total))
		case reported.Kept == "formula":
			line("%s", text["keptFormula"])
		case computed:
			line("%s", computedText["keptDeleted"])
		default:
			line("%s", countwords.Sprintf(text["keptDeleted"], total))
		}
		for _, value := range lines[index][:shown[index]] {
			line("%s", value)
		}
		if rest := total - shown[index]; rest > 0 && reported.Kept != "formula" && !computed {
			line("- "+text["more"], rest)
		}
	}
	if rest := len(open) - len(properties); rest > 0 {
		line("")
		line("- "+text["more"], rest)
	}
	if closed := len(report.Reported) - len(open); closed > 0 {
		line("")
		line(computedText["closed"], closed)
	}
}
